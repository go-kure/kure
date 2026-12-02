package layout_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"runtime"
	"testing"
	"time"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/go-kure/kure/pkg/stack"
	"github.com/go-kure/kure/pkg/stack/layout"
)

type walkCtxKey struct{}

// probeConfig is an ApplicationConfig that writes one ConfigMap named after
// its application. after runs at the end of a call; ctxSeen is set by the
// context method of ctxProbeConfig.
type probeConfig struct {
	calls   int
	after   func()
	ctxSeen context.Context
}

func (p *probeConfig) objects(app *stack.Application) []*client.Object {
	obj := &unstructured.Unstructured{}
	obj.SetAPIVersion("v1")
	obj.SetKind("ConfigMap")
	obj.SetName(app.Name)
	obj.SetNamespace("default")
	var o client.Object = obj
	return []*client.Object{&o}
}

func (p *probeConfig) Generate(app *stack.Application) ([]*client.Object, error) {
	p.calls++
	if p.after != nil {
		p.after()
	}
	return p.objects(app), nil
}

// ctxProbeConfig is a probeConfig that also takes the context.
type ctxProbeConfig struct{ probeConfig }

func (p *ctxProbeConfig) GenerateContext(ctx context.Context, app *stack.Application) ([]*client.Object, error) {
	p.ctxSeen = ctx
	p.calls++
	return p.objects(app), nil
}

// severalBundles returns a cluster whose root has one child node per config,
// each node holding one bundle with one application.
func severalBundles(cfgs ...stack.ApplicationConfig) *stack.Cluster {
	root := &stack.Node{Name: "root"}
	for i, cfg := range cfgs {
		app := stack.NewApplication(fmt.Sprintf("app%d", i), "ns", cfg)
		bundle := &stack.Bundle{Name: fmt.Sprintf("bundle%d", i), Applications: []*stack.Application{app}}
		node := &stack.Node{Name: fmt.Sprintf("node%d", i), Bundle: bundle}
		node.SetParent(root)
		root.Children = append(root.Children, node)
	}
	return &stack.Cluster{Name: "demo", Node: root}
}

func walkRules() layout.LayoutRules {
	return layout.LayoutRules{BundleGrouping: layout.GroupByName, ApplicationGrouping: layout.GroupByName}
}

func cancelledCtx() context.Context {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	return ctx
}

func settleWalkGoroutines(t *testing.T, before int) {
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

func TestWalkClusterContext_CancelledBefore(t *testing.T) {
	cfgs := []*probeConfig{{}, {}, {}}
	cluster := severalBundles(cfgs[0], cfgs[1], cfgs[2])

	ml, err := layout.WalkClusterContext(cancelledCtx(), cluster, walkRules())
	if !errors.Is(err, context.Canceled) {
		t.Errorf("WalkClusterContext error = %v, want one matching context.Canceled", err)
	}
	if ml != nil {
		t.Errorf("WalkClusterContext returned a layout for a cancelled context")
	}
	byPkg, err := layout.WalkClusterByPackageContext(cancelledCtx(), cluster, walkRules())
	if !errors.Is(err, context.Canceled) {
		t.Errorf("WalkClusterByPackageContext error = %v, want one matching context.Canceled", err)
	}
	if byPkg != nil {
		t.Errorf("WalkClusterByPackageContext returned layouts for a cancelled context")
	}
	for i, c := range cfgs {
		if c.calls != 0 {
			t.Errorf("application %d was generated %d time(s) under a cancelled context", i, c.calls)
		}
	}
}

// TestWalkClusterContext_StopsDuringWalk: a context cancelled while the second
// application generates stops the walk before the third, with the error the
// context gave.
func TestWalkClusterContext_StopsDuringWalk(t *testing.T) {
	before := runtime.NumGoroutine()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cfgs := []*probeConfig{{}, {after: cancel}, {}, {}, {}}
	cluster := severalBundles(cfgs[0], cfgs[1], cfgs[2], cfgs[3], cfgs[4])

	start := time.Now()
	ml, err := layout.WalkClusterContext(ctx, cluster, walkRules())
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want one matching context.Canceled", err)
	}
	if ml != nil {
		t.Errorf("a stopped walk returned a layout")
	}
	if d := time.Since(start); d > time.Second {
		t.Errorf("stopping took %s", d)
	}
	for i, want := range []int{1, 1, 0, 0, 0} {
		if cfgs[i].calls != want {
			t.Errorf("application %d generated %d time(s), want %d", i, cfgs[i].calls, want)
		}
	}
	settleWalkGoroutines(t, before)
}

func TestWalkClusterByPackageContext_StopsDuringWalk(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cfgs := []*probeConfig{{after: cancel}, {}, {}}
	cluster := severalBundles(cfgs[0], cfgs[1], cfgs[2])

	if _, err := layout.WalkClusterByPackageContext(ctx, cluster, walkRules()); !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want one matching context.Canceled", err)
	}
	if cfgs[1].calls != 0 || cfgs[2].calls != 0 {
		t.Errorf("applications after the cancel were generated: %d, %d", cfgs[1].calls, cfgs[2].calls)
	}
}

// cancellingAugmenter is a config whose layout augmenter cancels the context
// and returns nil: the last uninterruptible step of a walk.
type cancellingAugmenter struct {
	probeConfig
	cancel func()
}

func (a *cancellingAugmenter) AugmentLayout(*layout.ManifestLayout) error {
	a.cancel()
	return nil
}

// A context that went done during the last step of a walk, a layout
// augmenter, is reported when the walk ends: no layout and the context's error.
func TestWalkClusterContext_CancelDuringFinalAugmenter(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cluster := severalBundles(&cancellingAugmenter{cancel: cancel})

	ml, err := layout.WalkClusterContext(ctx, cluster, walkRules())
	if !errors.Is(err, context.Canceled) || ml != nil {
		t.Errorf("WalkClusterContext: layout %v, error %v; want none and one matching context.Canceled", ml, err)
	}

	ctx2, cancel2 := context.WithCancel(context.Background())
	defer cancel2()
	byPkg, err := layout.WalkClusterByPackageContext(ctx2, severalBundles(&cancellingAugmenter{cancel: cancel2}), walkRules())
	if !errors.Is(err, context.Canceled) || byPkg != nil {
		t.Errorf("WalkClusterByPackageContext: %d layouts, error %v; want none and one matching context.Canceled", len(byPkg), err)
	}
}

func TestWalkClusterContext_Deadline(t *testing.T) {
	ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer cancel()
	if _, err := layout.WalkClusterContext(ctx, severalBundles(&probeConfig{}), walkRules()); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("error = %v, want one matching context.DeadlineExceeded", err)
	}
}

// TestWalkClusterContext_BackgroundEqualsWalkCluster: with no context the walk
// is the one WalkCluster does.
func TestWalkClusterContext_BackgroundEqualsWalkCluster(t *testing.T) {
	cluster := severalBundles(&probeConfig{}, &probeConfig{}, &probeConfig{})
	want, err := layout.WalkCluster(cluster, walkRules())
	if err != nil {
		t.Fatalf("WalkCluster: %v", err)
	}
	got, err := layout.WalkClusterContext(context.Background(), cluster, walkRules())
	if err != nil {
		t.Fatalf("WalkClusterContext: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("WalkClusterContext(Background) differs from WalkCluster")
	}
	wantPkg, err := layout.WalkClusterByPackage(cluster, walkRules())
	if err != nil {
		t.Fatalf("WalkClusterByPackage: %v", err)
	}
	gotPkg, err := layout.WalkClusterByPackageContext(context.Background(), cluster, walkRules())
	if err != nil {
		t.Fatalf("WalkClusterByPackageContext: %v", err)
	}
	if !reflect.DeepEqual(gotPkg, wantPkg) {
		t.Errorf("WalkClusterByPackageContext(Background) differs from WalkClusterByPackage")
	}
}

// TestWalkClusterContext_ConfigReceivesContext: an application whose config
// takes a context is handed the walker's caller's, not a fresh one.
func TestWalkClusterContext_ConfigReceivesContext(t *testing.T) {
	cfg := &ctxProbeConfig{}
	ctx := context.WithValue(context.Background(), walkCtxKey{}, "caller")
	if _, err := layout.WalkClusterContext(ctx, severalBundles(cfg), walkRules()); err != nil {
		t.Fatalf("WalkClusterContext: %v", err)
	}
	if cfg.calls != 1 || cfg.ctxSeen == nil || cfg.ctxSeen.Value(walkCtxKey{}) != "caller" {
		t.Errorf("the config did not receive the caller's context (calls=%d)", cfg.calls)
	}
}
