package stack

import (
	"context"
	"errors"
	"reflect"
	"runtime"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/go-kure/kure/pkg/kubernetes"
)

type ctxKey struct{}

// countingConfig is an ApplicationConfig with no context method. It counts
// its calls and returns a fresh pod each time, so two generations of the same
// stack can be compared object by object.
type countingConfig struct {
	calls int
	after func() // runs at the end of each call, when set
}

func (c *countingConfig) Generate(app *Application) ([]*client.Object, error) {
	c.calls++
	if c.after != nil {
		c.after()
	}
	return []*client.Object{kubernetes.ToClientObject(&corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: app.Name, Namespace: app.Namespace},
	})}, nil
}

// contextConfig also implements ContextApplicationConfig. It records the
// context it was given and whether the plain Generate ran instead.
type contextConfig struct {
	plainCalls int
	ctxCalls   int
	seen       context.Context
	run        func(ctx context.Context) error // runs inside GenerateContext, when set
}

func (c *contextConfig) Generate(*Application) ([]*client.Object, error) {
	c.plainCalls++
	return nil, nil
}

func (c *contextConfig) GenerateContext(ctx context.Context, _ *Application) ([]*client.Object, error) {
	c.ctxCalls++
	c.seen = ctx
	if c.run != nil {
		if err := c.run(ctx); err != nil {
			return nil, err
		}
	}
	return nil, nil
}

func cancelled() context.Context {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	return ctx
}

// settleGoroutines fails the test when the number of goroutines does not come
// back to before within two seconds: a generation that stopped on its context
// leaves nothing of its own running.
func settleGoroutines(t *testing.T, before int) {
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

func TestApplicationGenerateContextCancelledBefore(t *testing.T) {
	plain := &countingConfig{}
	aware := &contextConfig{}
	for name, cfg := range map[string]ApplicationConfig{"plain": plain, "context": aware} {
		app := NewApplication("app", "ns", cfg)
		objs, err := app.GenerateContext(cancelled())
		if !errors.Is(err, context.Canceled) {
			t.Errorf("%s: error = %v, want one matching context.Canceled", name, err)
		}
		if objs != nil {
			t.Errorf("%s: got %d objects from a cancelled generation", name, len(objs))
		}
	}
	if plain.calls != 0 || aware.plainCalls != 0 || aware.ctxCalls != 0 {
		t.Errorf("a cancelled context still reached a config: plain=%d, aware plain=%d, aware ctx=%d",
			plain.calls, aware.plainCalls, aware.ctxCalls)
	}
}

func TestApplicationGenerateContextDeadline(t *testing.T) {
	ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer cancel()
	_, err := NewApplication("app", "ns", &countingConfig{}).GenerateContext(ctx)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("error = %v, want one matching context.DeadlineExceeded", err)
	}
}

// TestApplicationGenerateContextConfigReceivesContext: a config that
// implements ContextApplicationConfig is called with the caller's own context,
// and its plain Generate is not called.
func TestApplicationGenerateContextConfigReceivesContext(t *testing.T) {
	cfg := &contextConfig{}
	ctx := context.WithValue(context.Background(), ctxKey{}, "caller")
	if _, err := NewApplication("app", "ns", cfg).GenerateContext(ctx); err != nil {
		t.Fatalf("GenerateContext: %v", err)
	}
	if cfg.ctxCalls != 1 || cfg.plainCalls != 0 {
		t.Fatalf("calls: GenerateContext %d, Generate %d, want 1 and 0", cfg.ctxCalls, cfg.plainCalls)
	}
	if cfg.seen.Value(ctxKey{}) != "caller" {
		t.Errorf("config did not receive the caller's context")
	}
}

// TestApplicationGenerateContextPlainConfig: a config with no context method
// keeps working, and Application.Generate is the same call with no context.
func TestApplicationGenerateContextPlainConfig(t *testing.T) {
	cfg := &countingConfig{}
	app := NewApplication("app", "ns", cfg)
	got, err := app.GenerateContext(context.Background())
	if err != nil {
		t.Fatalf("GenerateContext: %v", err)
	}
	want, err := app.Generate()
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if cfg.calls != 2 || !reflect.DeepEqual(got, want) {
		t.Errorf("calls=%d, equal=%v: GenerateContext(Background) must equal Generate", cfg.calls, reflect.DeepEqual(got, want))
	}
}

// TestApplicationGenerateContextValidatorStillRuns: the optional Validator is
// still called before generation.
func TestApplicationGenerateContextValidatorStillRuns(t *testing.T) {
	want := errors.New("invalid")
	cfg := &validatingConfig{validateErr: want}
	_, err := NewApplication("app", "ns", cfg).GenerateContext(context.Background())
	if !errors.Is(err, want) {
		t.Errorf("error = %v, want the validator's", err)
	}
}

// A config that takes no context runs to its end. A context that went done
// while it ran is reported when it returns, with none of its objects, for an
// application, a bundle of one and the last application of a bundle.
func TestGenerateContextReportsACancelDuringALegacyConfig(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cfg := &countingConfig{after: cancel}

	objs, err := NewApplication("app", "ns", cfg).GenerateContext(ctx)
	if !errors.Is(err, context.Canceled) || objs != nil {
		t.Errorf("Application: %d objects, error %v; want none and one matching context.Canceled", len(objs), err)
	}

	ctx2, cancel2 := context.WithCancel(context.Background())
	defer cancel2()
	b := &Bundle{Name: "b", Applications: []*Application{NewApplication("a", "ns", &countingConfig{after: cancel2})}}
	if objs, err := b.GenerateContext(ctx2); !errors.Is(err, context.Canceled) || objs != nil {
		t.Errorf("Bundle of one: %d objects, error %v; want none and one matching context.Canceled", len(objs), err)
	}
}

// A config's own error is returned as it is, with the objects beside it, as
// Generate always returned them, also when the context went done meanwhile.
func TestGenerateContextKeepsAConfigsOwnError(t *testing.T) {
	boom := errors.New("boom")
	pod := kubernetes.ToClientObject(&corev1.Pod{})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	for name, run := range map[string]func(*Application) ([]*client.Object, error){
		"Generate":                   func(a *Application) ([]*client.Object, error) { return a.Generate() },
		"GenerateContext Background": func(a *Application) ([]*client.Object, error) { return a.GenerateContext(context.Background()) },
		"GenerateContext cancelled during": func(a *Application) ([]*client.Object, error) {
			return a.GenerateContext(ctx)
		},
	} {
		cfg := &fakeConfig{objs: []*client.Object{pod}, err: boom}
		app := NewApplication("app", "ns", cfg)
		if name == "GenerateContext cancelled during" {
			app.Config = &erroringCanceller{fakeConfig: cfg, cancel: cancel}
		}
		objs, err := run(app)
		if !errors.Is(err, boom) || len(objs) != 1 || objs[0] != pod {
			t.Errorf("%s: objects %v, error %v; want the config's objects and its own error", name, objs, err)
		}
	}
}

// erroringCanceller cancels the context in its Generate and returns its
// fakeConfig's objects and error.
type erroringCanceller struct {
	*fakeConfig
	cancel func()
}

func (e *erroringCanceller) Generate(app *Application) ([]*client.Object, error) {
	e.cancel()
	return e.fakeConfig.Generate(app)
}

// An empty bundle checks the context too: there is no application to do it.
func TestBundleGenerateContextEmptyBundleCancelled(t *testing.T) {
	if _, err := (&Bundle{Name: "empty"}).GenerateContext(cancelled()); !errors.Is(err, context.Canceled) {
		t.Errorf("error = %v, want one matching context.Canceled", err)
	}
}

func TestBundleGenerateContextCancelledBefore(t *testing.T) {
	cfg := &countingConfig{}
	b := &Bundle{Name: "b", Applications: []*Application{NewApplication("a", "ns", cfg)}}
	if _, err := b.GenerateContext(cancelled()); !errors.Is(err, context.Canceled) {
		t.Errorf("error = %v, want one matching context.Canceled", err)
	}
	if cfg.calls != 0 {
		t.Errorf("a cancelled context still generated %d application(s)", cfg.calls)
	}
}

// TestBundleGenerateContextStopsBetweenApplications: a context cancelled while
// the second application generates stops the bundle before the third.
func TestBundleGenerateContextStopsBetweenApplications(t *testing.T) {
	before := runtime.NumGoroutine()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cfgs := []*countingConfig{{}, {after: cancel}, {}, {}, {}}
	b := &Bundle{Name: "b"}
	for i, c := range cfgs {
		b.Applications = append(b.Applications, NewApplication(string(rune('a'+i)), "ns", c))
	}
	start := time.Now()
	objs, err := b.GenerateContext(ctx)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want one matching context.Canceled", err)
	}
	if objs != nil {
		t.Errorf("got %d objects from a stopped generation", len(objs))
	}
	if d := time.Since(start); d > time.Second {
		t.Errorf("stopping took %s", d)
	}
	for i, want := range []int{1, 1, 0, 0, 0} {
		if cfgs[i].calls != want {
			t.Errorf("application %d generated %d time(s), want %d", i, cfgs[i].calls, want)
		}
	}
	settleGoroutines(t, before)
}

// TestBundleGenerateContextStopsABlockedConfig: a config that waits on the
// context it is given is released by the caller's cancel, and nothing keeps
// running afterwards.
func TestBundleGenerateContextStopsABlockedConfig(t *testing.T) {
	before := runtime.NumGoroutine()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	blocked := &contextConfig{run: func(ctx context.Context) error {
		<-ctx.Done()
		return ctx.Err()
	}}
	after := &countingConfig{}
	b := &Bundle{Name: "b", Applications: []*Application{
		NewApplication("a", "ns", blocked),
		NewApplication("b", "ns", after),
	}}
	time.AfterFunc(20*time.Millisecond, cancel)
	start := time.Now()
	if _, err := b.GenerateContext(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want one matching context.Canceled", err)
	}
	if d := time.Since(start); d > time.Second {
		t.Errorf("stopping took %s", d)
	}
	if after.calls != 0 {
		t.Errorf("the application after the blocked one was generated")
	}
	settleGoroutines(t, before)
}

// TestBundleGenerateContextBackgroundEqualsGenerate: with no context the
// output is the one Generate gives, labels and annotations included.
func TestBundleGenerateContextBackgroundEqualsGenerate(t *testing.T) {
	mk := func() *Bundle {
		return &Bundle{
			Name:        "b",
			Labels:      map[string]string{"l": "v"},
			Annotations: map[string]string{"a": "v"},
			Applications: []*Application{
				NewApplication("one", "ns", &countingConfig{}),
				NewApplication("two", "ns", &countingConfig{}),
			},
		}
	}
	want, err := mk().Generate()
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	got, err := mk().GenerateContext(context.Background())
	if err != nil {
		t.Fatalf("GenerateContext: %v", err)
	}
	if len(got) != len(want) || len(got) != 2 {
		t.Fatalf("got %d objects, want %d (2)", len(got), len(want))
	}
	for i := range want {
		if !reflect.DeepEqual(*got[i], *want[i]) {
			t.Errorf("object %d differs:\n got %#v\nwant %#v", i, *got[i], *want[i])
		}
	}
}
