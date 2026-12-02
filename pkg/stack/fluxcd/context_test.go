package fluxcd_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math"
	"reflect"
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/go-kure/kure/pkg/stack"
	fluxstack "github.com/go-kure/kure/pkg/stack/fluxcd"
	"github.com/go-kure/kure/pkg/stack/layout"
)

// Cancellation of Flux generation (go-kure/kure#1336): every entry point has a
// Context variant that stops on a done context and, with
// context.Background(), gives what the entry point without one gives.

var (
	_ stack.ContextWorkflow = (*fluxstack.WorkflowEngine)(nil)
	_ stack.ContextWorkflow = fluxstack.NewWorkflowEngine()
)

type ctxKey struct{}

// probeApp is an ApplicationConfig that writes one ConfigMap named after its
// application. after runs at the end of each call.
type probeApp struct {
	calls int
	after func()
}

func (p *probeApp) Generate(app *stack.Application) ([]*client.Object, error) {
	p.calls++
	if p.after != nil {
		p.after()
	}
	return []*client.Object{cmObj(app.Name + "-cm")}, nil
}

// probeCtxApp also takes the context and records it.
type probeCtxApp struct {
	probeApp
	seen context.Context
}

func (p *probeCtxApp) GenerateContext(ctx context.Context, app *stack.Application) ([]*client.Object, error) {
	p.seen = ctx
	return p.Generate(app)
}

// probeCluster is a root node with one child node per config, each holding a
// bundle with one application. A fresh cluster per call: a walk mutates it.
func probeCluster(cfgs ...stack.ApplicationConfig) *stack.Cluster {
	root := &stack.Node{Name: "platform", Bundle: srBundle("platform", cmApp("platform-app"))}
	for i, cfg := range cfgs {
		app := stack.NewApplication(fmt.Sprintf("app%d", i), "default", cfg)
		root.Children = append(root.Children, &stack.Node{Name: fmt.Sprintf("node%d", i), Bundle: srBundle(fmt.Sprintf("bundle%d", i), app)})
	}
	return &stack.Cluster{Name: "demo", Node: root}
}

func probes(n int) []*probeApp {
	out := make([]*probeApp, n)
	for i := range out {
		out[i] = &probeApp{}
	}
	return out
}

func clusterOf(ps []*probeApp) *stack.Cluster {
	cfgs := make([]stack.ApplicationConfig, len(ps))
	for i, p := range ps {
		cfgs[i] = p
	}
	return probeCluster(cfgs...)
}

func cancelledContext() context.Context {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	return ctx
}

func settleFluxGoroutines(t *testing.T, before int) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for runtime.NumGoroutine() > before {
		if time.Now().After(deadline) {
			buf := make([]byte, 1<<20)
			t.Fatalf("goroutines left running: %d now, %d before\n%s", runtime.NumGoroutine(), before, buf[:runtime.Stack(buf, true)])
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func notGenerated(t *testing.T, ps []*probeApp, from int) {
	t.Helper()
	for i := from; i < len(ps); i++ {
		if ps[i].calls != 0 {
			t.Errorf("application %d was generated %d time(s) after the context was done", i, ps[i].calls)
		}
	}
}

func TestResourceGeneratorGenerateFromClusterContext(t *testing.T) {
	gen := fluxstack.NewResourceGenerator()
	rules := layout.DefaultLayoutRules()

	t.Run("cancelled before", func(t *testing.T) {
		ps := probes(3)
		objs, err := gen.GenerateFromClusterContext(cancelledContext(), clusterOf(ps), rules)
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("error = %v, want one matching context.Canceled", err)
		}
		if objs != nil {
			t.Errorf("got %d objects from a cancelled generation", len(objs))
		}
		notGenerated(t, ps, 0)
	})

	t.Run("cancelled during", func(t *testing.T) {
		before := runtime.NumGoroutine()
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		ps := probes(5)
		ps[1].after = cancel
		start := time.Now()
		if _, err := gen.GenerateFromClusterContext(ctx, clusterOf(ps), rules); !errors.Is(err, context.Canceled) {
			t.Fatalf("error = %v, want one matching context.Canceled", err)
		}
		if d := time.Since(start); d > time.Second {
			t.Errorf("stopping took %s", d)
		}
		notGenerated(t, ps, 2)
		settleFluxGoroutines(t, before)
	})

	t.Run("deadline", func(t *testing.T) {
		ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
		defer cancel()
		if _, err := gen.GenerateFromClusterContext(ctx, clusterOf(probes(1)), rules); !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("error = %v, want one matching context.DeadlineExceeded", err)
		}
	})

	t.Run("background equals GenerateFromCluster", func(t *testing.T) {
		want, err := gen.GenerateFromCluster(clusterOf(probes(3)), rules)
		if err != nil {
			t.Fatalf("GenerateFromCluster: %v", err)
		}
		got, err := gen.GenerateFromClusterContext(context.Background(), clusterOf(probes(3)), rules)
		if err != nil {
			t.Fatalf("GenerateFromClusterContext: %v", err)
		}
		if len(want) == 0 || !reflect.DeepEqual(got, want) {
			t.Errorf("GenerateFromClusterContext(Background) returned %d objects, GenerateFromCluster %d; they must be equal", len(got), len(want))
		}
	})

	t.Run("config receives the context", func(t *testing.T) {
		cfg := &probeCtxApp{}
		ctx := context.WithValue(context.Background(), ctxKey{}, "caller")
		if _, err := gen.GenerateFromClusterContext(ctx, probeCluster(cfg), rules); err != nil {
			t.Fatalf("GenerateFromClusterContext: %v", err)
		}
		if cfg.seen == nil || cfg.seen.Value(ctxKey{}) != "caller" {
			t.Errorf("the config did not receive the caller's context")
		}
	})
}

func TestLayoutIntegratorContext(t *testing.T) {
	li := fluxstack.NewLayoutIntegrator(fluxstack.NewResourceGenerator())
	rules := layout.DefaultLayoutRules()

	t.Run("cancelled before", func(t *testing.T) {
		ps := probes(3)
		ml, err := li.CreateLayoutWithResourcesContext(cancelledContext(), clusterOf(ps), rules)
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("error = %v, want one matching context.Canceled", err)
		}
		if ml != nil {
			t.Errorf("got a layout from a cancelled generation")
		}
		notGenerated(t, ps, 0)
	})

	t.Run("cancelled during", func(t *testing.T) {
		before := runtime.NumGoroutine()
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		ps := probes(5)
		ps[1].after = cancel
		if _, err := li.CreateLayoutWithResourcesContext(ctx, clusterOf(ps), rules); !errors.Is(err, context.Canceled) {
			t.Fatalf("error = %v, want one matching context.Canceled", err)
		}
		notGenerated(t, ps, 2)
		settleFluxGoroutines(t, before)
	})

	// Cancelled once every application has generated: only the integration
	// after the walk is left to see it.
	t.Run("cancelled after the last application", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		ps := probes(3)
		ps[2].after = cancel
		if _, err := li.CreateLayoutWithResourcesContext(ctx, clusterOf(ps), rules); !errors.Is(err, context.Canceled) {
			t.Fatalf("error = %v, want one matching context.Canceled", err)
		}
	})

	t.Run("IntegrateWithLayoutContext cancelled before", func(t *testing.T) {
		c := clusterOf(probes(2))
		ml, err := layout.WalkCluster(c, rules)
		if err != nil {
			t.Fatalf("WalkCluster: %v", err)
		}
		if err := li.IntegrateWithLayoutContext(cancelledContext(), ml, c, rules); !errors.Is(err, context.Canceled) {
			t.Fatalf("error = %v, want one matching context.Canceled", err)
		}
	})

	for name, placement := range map[string]layout.FluxPlacement{
		"separate":   layout.FluxSeparate,
		"per bundle": layout.FluxIntegratedPerBundle,
		"per layout": layout.FluxIntegratedPerLayout,
	} {
		t.Run("background equals CreateLayoutWithResources, "+name, func(t *testing.T) {
			r := layout.DefaultLayoutRules()
			r.FluxPlacement = placement
			want, err := li.CreateLayoutWithResources(clusterOf(probes(3)), r)
			if err != nil {
				t.Fatalf("CreateLayoutWithResources: %v", err)
			}
			got, err := li.CreateLayoutWithResourcesContext(context.Background(), clusterOf(probes(3)), r)
			if err != nil {
				t.Fatalf("CreateLayoutWithResourcesContext: %v", err)
			}
			var wantTar, gotTar bytes.Buffer
			if err := want.WriteToTar(&wantTar); err != nil {
				t.Fatalf("WriteToTar: %v", err)
			}
			if err := got.WriteToTar(&gotTar); err != nil {
				t.Fatalf("WriteToTar: %v", err)
			}
			if wantTar.Len() == 0 || !bytes.Equal(gotTar.Bytes(), wantTar.Bytes()) {
				t.Errorf("CreateLayoutWithResourcesContext(Background) wrote %d bytes, CreateLayoutWithResources %d; they must be equal", gotTar.Len(), wantTar.Len())
			}
		})
	}
}

func TestWorkflowEngineContext(t *testing.T) {
	we := fluxstack.NewWorkflowEngine()
	rules := layout.DefaultLayoutRules()

	t.Run("GenerateFromClusterContext", func(t *testing.T) {
		ps := probes(2)
		if _, err := we.GenerateFromClusterContext(cancelledContext(), clusterOf(ps), rules); !errors.Is(err, context.Canceled) {
			t.Fatalf("error = %v, want one matching context.Canceled", err)
		}
		notGenerated(t, ps, 0)
	})
	t.Run("CreateLayoutWithResourcesContext", func(t *testing.T) {
		ps := probes(2)
		if _, err := we.CreateLayoutWithResourcesContext(cancelledContext(), clusterOf(ps), rules); !errors.Is(err, context.Canceled) {
			t.Fatalf("error = %v, want one matching context.Canceled", err)
		}
		notGenerated(t, ps, 0)
	})
	t.Run("a done context wins over a rules error", func(t *testing.T) {
		if _, err := we.GenerateFromClusterContext(cancelledContext(), clusterOf(probes(1)), nil); !errors.Is(err, context.Canceled) {
			t.Errorf("GenerateFromClusterContext: error = %v, want one matching context.Canceled", err)
		}
		if _, err := we.CreateLayoutWithResourcesContext(cancelledContext(), clusterOf(probes(1)), nil); !errors.Is(err, context.Canceled) {
			t.Errorf("CreateLayoutWithResourcesContext: error = %v, want one matching context.Canceled", err)
		}
		if _, err := we.GenerateBootstrapContext(cancelledContext(), nil, nil, nil); !errors.Is(err, context.Canceled) {
			t.Errorf("GenerateBootstrapContext: error = %v, want one matching context.Canceled", err)
		}
	})
	t.Run("rules still checked", func(t *testing.T) {
		if _, err := we.GenerateFromClusterContext(context.Background(), clusterOf(probes(1)), nil); err == nil {
			t.Errorf("a nil rules value was accepted")
		}
	})
	t.Run("found by NewWorkflow", func(t *testing.T) {
		wf, err := stack.NewWorkflow("flux")
		if err != nil {
			t.Fatalf("NewWorkflow: %v", err)
		}
		if _, ok := wf.(stack.ContextWorkflow); !ok {
			t.Errorf("the flux workflow does not implement stack.ContextWorkflow")
		}
	})
}

// stepContext reports context.Canceled from its (after+1)th Err call on, and
// counts the calls. Running one call under after = 0, 1, 2, ... makes each
// check of the call fire in turn.
type stepContext struct {
	context.Context
	after int64
	calls atomic.Int64
}

func newStepContext(after int64) *stepContext {
	return &stepContext{Context: context.Background(), after: after}
}

func (c *stepContext) Err() error {
	if c.calls.Add(1) > c.after {
		return context.Canceled
	}
	return nil
}

// sweepEveryCheck runs run once under a context that never fires, counts the
// checks the call makes, then runs it again with each of them firing in turn.
// Every one of those runs must fail with an error that matches
// context.Canceled: a check whose answer is not honoured, or a step that ends
// in success after the context is done, shows as a run that returns nil. A
// sweep cannot see a check that is missing, so min names how many the call
// makes: a step that cannot be interrupted is checked before it and after it.
func sweepEveryCheck(t *testing.T, min int64, run func(ctx context.Context) error) {
	t.Helper()
	probe := newStepContext(math.MaxInt64)
	if err := run(probe); err != nil {
		t.Fatalf("the call fails without a done context: %v", err)
	}
	total := probe.calls.Load()
	t.Logf("the call checks its context %d time(s)", total)
	if total < min {
		t.Fatalf("the call checked its context %d time(s), want at least %d", total, min)
	}
	for after := int64(0); after < total; after++ {
		if err := run(newStepContext(after)); !errors.Is(err, context.Canceled) {
			t.Errorf("with the check after %d of %d firing, error = %v, want one matching context.Canceled", after, total, err)
		}
	}
}

func layoutTar(t *testing.T, ml *layout.ManifestLayout) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := ml.WriteToTar(&buf); err != nil {
		t.Fatalf("WriteToTar: %v", err)
	}
	return buf.Bytes()
}

// A call stopped at any of its checks fails with the context's error, and an
// integration stopped at any of them leaves the layout and its objects as it
// was given, in every placement.
func TestContextEveryCheckIsHonoured(t *testing.T) {
	rulesFor := func(p layout.FluxPlacement) layout.LayoutRules {
		r := layout.DefaultLayoutRules()
		r.FluxPlacement = p
		return r
	}
	placements := map[string]layout.FluxPlacement{
		"separate":   layout.FluxSeparate,
		"per bundle": layout.FluxIntegratedPerBundle,
		"per layout": layout.FluxIntegratedPerLayout,
	}

	t.Run("GenerateFromClusterContext", func(t *testing.T) {
		gen := fluxstack.NewResourceGenerator()
		sweepEveryCheck(t, 32, func(ctx context.Context) error {
			_, err := gen.GenerateFromClusterContext(ctx, clusterOf(probes(3)), layout.DefaultLayoutRules())
			return err
		})
	})

	t.Run("GenerateFromLayoutContext", func(t *testing.T) {
		gen := fluxstack.NewResourceGenerator()
		sweepEveryCheck(t, 6, func(ctx context.Context) error {
			c := clusterOf(probes(3))
			ml, err := layout.WalkCluster(c, layout.DefaultLayoutRules())
			if err != nil {
				t.Fatalf("WalkCluster: %v", err)
			}
			_, err = gen.GenerateFromLayoutContext(ctx, ml, c)
			return err
		})
	})

	for name, placement := range placements {
		t.Run("CreateLayoutWithResourcesContext, "+name, func(t *testing.T) {
			li := fluxstack.NewLayoutIntegrator(fluxstack.NewResourceGenerator())
			sweepEveryCheck(t, 40, func(ctx context.Context) error {
				_, err := li.CreateLayoutWithResourcesContext(ctx, clusterOf(probes(3)), rulesFor(placement))
				return err
			})
		})

		t.Run("IntegrateWithLayoutContext leaves the layout as given, "+name, func(t *testing.T) {
			li := fluxstack.NewLayoutIntegrator(fluxstack.NewResourceGenerator())
			sweepEveryCheck(t, 14, func(ctx context.Context) error {
				c := clusterOf(probes(3))
				ml, err := layout.WalkCluster(c, rulesFor(placement))
				if err != nil {
					t.Fatalf("WalkCluster: %v", err)
				}
				before := layoutTar(t, ml)
				err = li.IntegrateWithLayoutContext(ctx, ml, c, rulesFor(placement))
				if err != nil && !bytes.Equal(layoutTar(t, ml), before) {
					t.Errorf("a stopped integration changed the layout it was given: %v", err)
				}
				return err
			})
		})
	}

	t.Run("GenerateBootstrapContext, flux-operator", func(t *testing.T) {
		bg := fluxstack.NewBootstrapGenerator()
		config := &stack.BootstrapConfig{Enabled: true, FluxVersion: "2.7.0", Registry: "ghcr.io/fluxcd", SourceURL: "oci://registry.example.com/fleet"}
		sweepEveryCheck(t, 3, func(ctx context.Context) error {
			_, err := bg.GenerateBootstrapContext(ctx, config, &stack.Node{Name: "prod"}, layout.LayoutRules{})
			return err
		})
	})

	t.Run("GenerateBootstrapContext, gotk", func(t *testing.T) {
		bg := fluxstack.NewBootstrapGenerator()
		config := &stack.BootstrapConfig{Enabled: true, FluxMode: fluxstack.ModeGotk, FluxVersion: fluxstack.GotkVersion, SourceURL: "oci://registry.example.com/fleet"}
		sweepEveryCheck(t, 3, func(ctx context.Context) error {
			_, err := bg.GenerateBootstrapContext(ctx, config, &stack.Node{Name: "prod"}, layout.LayoutRules{})
			return err
		})
	})
}

func TestBootstrapContext(t *testing.T) {
	config := &stack.BootstrapConfig{
		Enabled:     true,
		FluxVersion: "2.7.0",
		Registry:    "ghcr.io/fluxcd",
		SourceURL:   "oci://registry.example.com/fleet",
	}
	root := &stack.Node{Name: "prod"}
	rules := layout.LayoutRules{}

	bg := fluxstack.NewBootstrapGenerator()
	if objs, err := bg.GenerateBootstrapContext(cancelledContext(), config, root, rules); !errors.Is(err, context.Canceled) || objs != nil {
		t.Errorf("BootstrapGenerator: got %d objects, error %v; want none and one matching context.Canceled", len(objs), err)
	}
	if objs, err := fluxstack.NewWorkflowEngine().GenerateBootstrapContext(cancelledContext(), config, root, rules); !errors.Is(err, context.Canceled) || objs != nil {
		t.Errorf("WorkflowEngine: got %d objects, error %v; want none and one matching context.Canceled", len(objs), err)
	}
	if fi, err := bg.GenerateFluxInstanceContext(cancelledContext(), config, root, rules); !errors.Is(err, context.Canceled) || fi != nil {
		t.Errorf("GenerateFluxInstanceContext: got %v, error %v; want nil and one matching context.Canceled", fi, err)
	}

	want, err := bg.GenerateBootstrap(config, root, rules)
	if err != nil {
		t.Fatalf("GenerateBootstrap: %v", err)
	}
	got, err := bg.GenerateBootstrapContext(context.Background(), config, root, rules)
	if err != nil {
		t.Fatalf("GenerateBootstrapContext: %v", err)
	}
	if len(want) == 0 || !reflect.DeepEqual(got, want) {
		t.Errorf("GenerateBootstrapContext(Background) returned %d objects, GenerateBootstrap %d; they must be equal", len(got), len(want))
	}
}
