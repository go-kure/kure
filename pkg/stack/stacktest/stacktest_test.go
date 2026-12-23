package stacktest_test

import (
	"context"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"math"
	"reflect"
	"regexp"
	goruntime "runtime"
	"slices"
	"strings"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/go-kure/kure/pkg/errors"
	"github.com/go-kure/kure/pkg/stack"
	"github.com/go-kure/kure/pkg/stack/layout"
	"github.com/go-kure/kure/pkg/stack/stacktest"
)

// genFunc is a config whose Generate is the function itself.
type genFunc func() ([]*client.Object, error)

func (f genFunc) Generate(*stack.Application) ([]*client.Object, error) { return f() }

// calls counts the calls of a genFunc, so a case can return something
// different from its second call.
func calls(f func(call int) []*client.Object) genFunc {
	n := 0
	return func() ([]*client.Object, error) {
		n++
		return f(n), nil
	}
}

func objs(os ...client.Object) []*client.Object {
	out := make([]*client.Object, len(os))
	for i, o := range os {
		out[i] = &o
	}
	return out
}

func app(cfg stack.ApplicationConfig) *stack.Application {
	return stack.NewApplication("web", "default", cfg)
}

// customSpec is a pointer target that is not an object.
type customSpec struct {
	Count  int32
	Labels map[string]string
}

// custom is a typed object outside any scheme, with fields a scheme type
// would not have: a zero-size pointee, an unexported map and a func.
type custom struct {
	metav1.TypeMeta
	metav1.ObjectMeta
	Spec    *customSpec
	Count   *int32
	Marker  *struct{}
	Weights map[float64]*int32
	notes   map[string]string
	hook    func()
}

func (c *custom) DeepCopyObject() runtime.Object {
	out := *c
	return &out
}

func freshDeployment() *appsv1.Deployment {
	dep := &appsv1.Deployment{
		TypeMeta:   metav1.TypeMeta{APIVersion: "apps/v1", Kind: "Deployment"},
		ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default", Labels: map[string]string{"app": "web"}, CreationTimestamp: metav1.Now()},
	}
	dep.Spec.Replicas = new(int32)
	dep.Spec.Selector = &metav1.LabelSelector{MatchLabels: map[string]string{"app": "web"}}
	dep.Spec.Template.Labels = map[string]string{"app": "web"}
	dep.Spec.Template.Spec.Containers = []corev1.Container{{
		Name:  "web",
		Image: "nginx",
		Resources: corev1.ResourceRequirements{
			Requests: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("100m")},
		},
	}}
	return dep
}

func freshConfigMap() *corev1.ConfigMap {
	return &corev1.ConfigMap{
		TypeMeta:   metav1.TypeMeta{APIVersion: "v1", Kind: "ConfigMap"},
		ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default"},
		Data:       map[string]string{"key": "value"},
	}
}

func freshUnstructured() *unstructured.Unstructured {
	return &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "example.com/v1",
		"kind":       "Widget",
		"metadata":   map[string]any{"name": "web", "labels": map[string]any{"app": "web"}},
		"spec":       map[string]any{"sizes": []any{int64(1), int64(2)}},
	}}
}

func TestCheckGeneration_FreshConfigPasses(t *testing.T) {
	cfg := genFunc(func() ([]*client.Object, error) {
		svc := &corev1.Service{
			TypeMeta:   metav1.TypeMeta{APIVersion: "v1", Kind: "Service"},
			ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default"},
			Spec: corev1.ServiceSpec{
				Selector: map[string]string{"app": "web"},
				Ports:    []corev1.ServicePort{{Port: 80}},
			},
		}
		c := &custom{Spec: &customSpec{Labels: map[string]string{"a": "b"}}, Marker: &struct{}{}, notes: map[string]string{}}
		return objs(freshDeployment(), svc, freshConfigMap(), freshUnstructured(), c), nil
	})
	report := stacktest.AssertGeneration(t, app(cfg))
	if report == nil {
		t.Fatal("no report")
	}
	if len(report.Shared) != 0 || len(report.Internal) != 0 {
		t.Errorf("report = %+v, want nothing shared", report)
	}
}

func TestCheckGeneration_SharingConfigFails(t *testing.T) {
	cases := []struct {
		name         string
		cfg          func() genFunc
		wantShared   []stacktest.Sharing
		wantInternal []stacktest.Sharing
	}{
		{
			name: "cached object",
			cfg: func() genFunc {
				dep := freshDeployment()
				return calls(func(int) []*client.Object { return objs(dep) })
			},
			wantShared: []stacktest.Sharing{{Kind: "object", First: "[0].(*v1.Deployment)", Second: "[0].(*v1.Deployment)"}},
		},
		{
			name: "fresh object around a cached labels map",
			cfg: func() genFunc {
				labels := map[string]string{"app": "web"}
				return calls(func(int) []*client.Object {
					cm := freshConfigMap()
					cm.Labels = labels
					return objs(cm)
				})
			},
			wantShared: []stacktest.Sharing{{Kind: "map", First: "[0].(*v1.ConfigMap).ObjectMeta.Labels", Second: "[0].(*v1.ConfigMap).ObjectMeta.Labels"}},
		},
		{
			name: "cached slice re-sliced",
			cfg: func() genFunc {
				ports := []corev1.ServicePort{{Port: 80}, {Port: 443}}
				return calls(func(call int) []*client.Object {
					svc := &corev1.Service{}
					// Disjoint views, one backing array: an append to
					// the first would overwrite the second.
					if call == 1 {
						svc.Spec.Ports = ports[:1]
					} else {
						svc.Spec.Ports = ports[1:]
					}
					return objs(svc)
				})
			},
			wantShared: []stacktest.Sharing{{Kind: "slice", First: "[0].(*v1.Service).Spec.Ports", Second: "[0].(*v1.Service).Spec.Ports"}},
		},
		{
			name: "pointer to a config field",
			cfg: func() genFunc {
				replicas := struct{ Replicas int32 }{Replicas: 2}
				return calls(func(int) []*client.Object {
					dep := freshDeployment()
					dep.Spec.Replicas = &replicas.Replicas
					return objs(dep)
				})
			},
			wantShared: []stacktest.Sharing{{Kind: "pointer", First: "[0].(*v1.Deployment).Spec.Replicas", Second: "[0].(*v1.Deployment).Spec.Replicas"}},
		},
		{
			name: "the same result slice",
			cfg: func() genFunc {
				out := objs(freshConfigMap())
				return calls(func(int) []*client.Object { return out })
			},
			wantShared: []stacktest.Sharing{{Kind: "slice", First: "", Second: ""}},
		},
		{
			name: "map inside an unstructured object",
			cfg: func() genFunc {
				spec := map[string]any{"replicas": int64(1)}
				return calls(func(int) []*client.Object {
					u := freshUnstructured()
					u.Object["spec"] = spec
					return objs(u)
				})
			},
			wantShared: []stacktest.Sharing{{
				Kind:   "map",
				First:  "[0].(*unstructured.Unstructured).Object[spec].(map[string]interface {})",
				Second: "[0].(*unstructured.Unstructured).Object[spec].(map[string]interface {})",
			}},
		},
		{
			name: "pointer into the other result's slice storage",
			cfg: func() genFunc {
				groups := []int64{1000, 2000}
				return calls(func(call int) []*client.Object {
					pod := &corev1.Pod{Spec: corev1.PodSpec{SecurityContext: &corev1.PodSecurityContext{}}}
					if call == 1 {
						pod.Spec.SecurityContext.SupplementalGroups = groups
					} else {
						pod.Spec.SecurityContext.RunAsUser = &groups[1]
					}
					return objs(pod)
				})
			},
			wantShared: []stacktest.Sharing{{
				Kind:   "slice",
				First:  "[0].(*v1.Pod).Spec.SecurityContext.SupplementalGroups",
				Second: "[0].(*v1.Pod).Spec.SecurityContext.RunAsUser",
			}},
		},
		{
			name: "longer view of storage already walked",
			cfg: func() genFunc {
				cached := map[string]any{"cached": "yes"}
				return calls(func(int) []*client.Object {
					items := []any{map[string]any{"fresh": "yes"}, cached}
					// The short view is walked first; the longer one
					// still has to be walked to reach the cached map.
					return objs(&unstructured.Unstructured{Object: map[string]any{"a": items[:1], "b": items[:2]}})
				})
			},
			wantShared: []stacktest.Sharing{{
				Kind:   "map",
				First:  "[0].(*unstructured.Unstructured).Object[b].([]interface {})[1].(map[string]interface {})",
				Second: "[0].(*unstructured.Unstructured).Object[b].([]interface {})[1].(map[string]interface {})",
			}},
			wantInternal: []stacktest.Sharing{{
				Kind:   "slice",
				First:  "[0].(*unstructured.Unstructured).Object[a].([]interface {})",
				Second: "[0].(*unstructured.Unstructured).Object[b].([]interface {})",
			}},
		},
		{
			name: "pointer into a struct beside its cached map",
			cfg: func() genFunc {
				spec := &customSpec{Count: 1, Labels: map[string]string{"app": "web"}}
				return calls(func(call int) []*client.Object {
					if call == 1 {
						return objs(&custom{Spec: spec})
					}
					return objs(&custom{Spec: &customSpec{Labels: spec.Labels}, Count: &spec.Count})
				})
			},
			wantShared: []stacktest.Sharing{
				{Kind: "pointer", First: "[0].(*stacktest_test.custom).Spec", Second: "[0].(*stacktest_test.custom).Count"},
				{Kind: "map", First: "[0].(*stacktest_test.custom).Spec.Labels", Second: "[0].(*stacktest_test.custom).Spec.Labels"},
			},
		},
		{
			name: "wider view of storage already recorded",
			cfg: func() genFunc {
				groups := []int64{1000, 2000}
				return calls(func(call int) []*client.Object {
					if call == 1 {
						// Same start and length; only the second view's
						// capacity reaches groups[1].
						narrow := &corev1.Pod{Spec: corev1.PodSpec{SecurityContext: &corev1.PodSecurityContext{SupplementalGroups: groups[:1:1]}}}
						wide := &corev1.Pod{Spec: corev1.PodSpec{SecurityContext: &corev1.PodSecurityContext{SupplementalGroups: groups[:1:2]}}}
						return objs(narrow, wide)
					}
					return objs(&corev1.Pod{Spec: corev1.PodSpec{SecurityContext: &corev1.PodSecurityContext{RunAsUser: &groups[1]}}})
				})
			},
			wantShared: []stacktest.Sharing{{
				Kind:   "slice",
				First:  "[1].(*v1.Pod).Spec.SecurityContext.SupplementalGroups",
				Second: "[0].(*v1.Pod).Spec.SecurityContext.RunAsUser",
			}},
			wantInternal: []stacktest.Sharing{{
				Kind:   "slice",
				First:  "[0].(*v1.Pod).Spec.SecurityContext.SupplementalGroups",
				Second: "[1].(*v1.Pod).Spec.SecurityContext.SupplementalGroups",
			}},
		},
		{
			name: "two pointers into one shared slice",
			cfg: func() genFunc {
				ids := []int64{1000, 2000}
				return calls(func(call int) []*client.Object {
					sc := &corev1.PodSecurityContext{}
					if call == 1 {
						sc.SupplementalGroups = ids
					} else {
						sc.RunAsUser, sc.RunAsGroup = &ids[0], &ids[1]
					}
					return objs(&corev1.Pod{Spec: corev1.PodSpec{SecurityContext: sc}})
				})
			},
			wantShared: []stacktest.Sharing{
				{Kind: "slice", First: "[0].(*v1.Pod).Spec.SecurityContext.SupplementalGroups", Second: "[0].(*v1.Pod).Spec.SecurityContext.RunAsGroup"},
				{Kind: "slice", First: "[0].(*v1.Pod).Spec.SecurityContext.SupplementalGroups", Second: "[0].(*v1.Pod).Spec.SecurityContext.RunAsUser"},
			},
		},
		{
			name: "map key that reads like a path",
			cfg: func() genFunc {
				a, b := map[string]any{"a": "1"}, map[string]any{"b": "2"}
				return calls(func(int) []*client.Object {
					// The second key renders as a path inside the first
					// value; the two values are unrelated.
					return objs(&unstructured.Unstructured{Object: map[string]any{"a": a, "a].(map[string]interface {})[b": b}})
				})
			},
			wantShared: []stacktest.Sharing{
				{Kind: "map", First: "[0].(*unstructured.Unstructured).Object[a].(map[string]interface {})", Second: "[0].(*unstructured.Unstructured).Object[a].(map[string]interface {})"},
				{Kind: "map", First: "[0].(*unstructured.Unstructured).Object[a].(map[string]interface {})[b].(map[string]interface {})", Second: "[0].(*unstructured.Unstructured).Object[a].(map[string]interface {})[b].(map[string]interface {})"},
			},
		},
		{
			name: "value under a NaN map key",
			cfg: func() genFunc {
				weight := int32(1)
				return calls(func(int) []*client.Object {
					return objs(&custom{Weights: map[float64]*int32{math.NaN(): &weight}})
				})
			},
			wantShared: []stacktest.Sharing{{Kind: "pointer", First: "[0].(*stacktest_test.custom).Weights[NaN]", Second: "[0].(*stacktest_test.custom).Weights[NaN]"}},
		},
		{
			name: "two values whose paths print alike",
			cfg: func() genFunc {
				return calls(func(int) []*client.Object {
					// The second pair's keys spell the first pair's paths:
					// two values reached twice, printing as one Sharing.
					m, n := map[string]any{}, map[string]any{}
					spec := map[string]any{
						"a":                              map[string]any{"x": m, "y": m},
						"a].(map[string]interface {})[x": n,
						"a].(map[string]interface {})[y": n,
					}
					return objs(&unstructured.Unstructured{Object: map[string]any{"spec": spec}})
				})
			},
			wantInternal: []stacktest.Sharing{
				{Kind: "map", First: "[0].(*unstructured.Unstructured).Object[spec].(map[string]interface {})[a].(map[string]interface {})[x].(map[string]interface {})", Second: "[0].(*unstructured.Unstructured).Object[spec].(map[string]interface {})[a].(map[string]interface {})[y].(map[string]interface {})"},
				{Kind: "map", First: "[0].(*unstructured.Unstructured).Object[spec].(map[string]interface {})[a].(map[string]interface {})[x].(map[string]interface {})", Second: "[0].(*unstructured.Unstructured).Object[spec].(map[string]interface {})[a].(map[string]interface {})[y].(map[string]interface {})"},
			},
		},
		{
			name: "later path covered by its earliest overlap",
			cfg: func() genFunc {
				return calls(func(int) []*client.Object {
					m := map[string]any{}
					items := []any{m, nil}
					// c[0] first overlaps a[0], inside the reported a and c
					// slices, so it is not reported again against b.
					return objs(&unstructured.Unstructured{Object: map[string]any{"a": items[:1:1], "b": m, "c": items[:1:2]}})
				})
			},
			wantInternal: []stacktest.Sharing{
				{Kind: "slice", First: "[0].(*unstructured.Unstructured).Object[a].([]interface {})", Second: "[0].(*unstructured.Unstructured).Object[c].([]interface {})"},
				{Kind: "map", First: "[0].(*unstructured.Unstructured).Object[a].([]interface {})[0].(map[string]interface {})", Second: "[0].(*unstructured.Unstructured).Object[b].(map[string]interface {})"},
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			report, err := stacktest.CheckGeneration(app(tc.cfg()))
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(report.Shared, tc.wantShared) {
				t.Errorf("Shared:\n got %+v\nwant %+v", report.Shared, tc.wantShared)
			}
			if !reflect.DeepEqual(report.Internal, tc.wantInternal) {
				t.Errorf("Internal:\n got %+v\nwant %+v", report.Internal, tc.wantInternal)
			}
		})
	}
}

// fakeTB records what AssertGeneration reports.
type fakeTB struct {
	testing.TB
	errors []string
}

func (f *fakeTB) Helper() {}

func (f *fakeTB) Errorf(format string, args ...any) {
	f.errors = append(f.errors, fmt.Sprintf(format, args...))
}

func TestAssertGeneration_FailsOnSharing(t *testing.T) {
	dep := freshDeployment()
	cached := calls(func(int) []*client.Object { return objs(dep) })
	tb := &fakeTB{}
	if stacktest.AssertGeneration(tb, app(cached)) == nil {
		t.Fatal("no report")
	}
	if len(tb.errors) != 1 || !strings.Contains(tb.errors[0], `"[0].(*v1.Deployment)"`) {
		t.Errorf("errors = %q, want one naming the shared Deployment", tb.errors)
	}

	tb = &fakeTB{}
	if stacktest.AssertGeneration(tb, app(nil)) != nil {
		t.Error("a report after an error")
	}
	if len(tb.errors) != 1 || !strings.Contains(tb.errors[0], "call 1") {
		t.Errorf("errors = %q, want one naming the failed call", tb.errors)
	}
}

func TestCheckGeneration_Cycles(t *testing.T) {
	cfg := genFunc(func() ([]*client.Object, error) {
		m := map[string]any{"kind": "Loop"}
		m["self"] = m
		s := make([]any, 1)
		s[0] = s
		m["list"] = s
		return objs(&unstructured.Unstructured{Object: m}), nil
	})
	report, err := stacktest.CheckGeneration(app(cfg))
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Shared) != 0 || len(report.Internal) != 0 {
		t.Errorf("report = %+v, want nothing shared: a value that contains itself is not reported", report)
	}
}

func TestCheckGeneration_DeepCopyCachePasses(t *testing.T) {
	cached := freshDeployment()
	cfg := genFunc(func() ([]*client.Object, error) {
		return objs(cached.DeepCopy()), nil
	})
	stacktest.AssertGeneration(t, app(cfg))
}

func TestCheckGeneration_WithinOneResult(t *testing.T) {
	cfg := genFunc(func() ([]*client.Object, error) {
		dep := freshDeployment()
		dep.Spec.Selector.MatchLabels = dep.Labels
		return objs(dep), nil
	})
	report, err := stacktest.CheckGeneration(app(cfg))
	if err != nil {
		t.Fatal(err)
	}
	want := []stacktest.Sharing{{
		Kind:   "map",
		First:  "[0].(*v1.Deployment).ObjectMeta.Labels",
		Second: "[0].(*v1.Deployment).Spec.Selector.MatchLabels",
	}}
	if len(report.Shared) != 0 {
		t.Errorf("Shared = %+v, want none", report.Shared)
	}
	if !reflect.DeepEqual(report.Internal, want) {
		t.Errorf("Internal:\n got %+v\nwant %+v", report.Internal, want)
	}
}

// TestCheckGeneration_ManyResultsShareOneMap holds the cost of a value many
// results share to the results, not to their pairs: n results holding one
// map would give n² pairs of 16 bytes, of which n-1 are reported.
func TestCheckGeneration_ManyResultsShareOneMap(t *testing.T) {
	const n = 4000
	cfg := genFunc(func() ([]*client.Object, error) {
		labels := map[string]string{"app": "web"}
		out := make([]client.Object, n)
		for i := range out {
			cm := freshConfigMap()
			cm.Name = fmt.Sprintf("web-%d", i)
			cm.Labels = labels
			out[i] = cm
		}
		return objs(out...), nil
	})
	var before, after goruntime.MemStats
	goruntime.GC()
	goruntime.ReadMemStats(&before)
	report, err := stacktest.CheckGeneration(app(cfg))
	goruntime.ReadMemStats(&after)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Shared) != 0 {
		t.Errorf("Shared = %d sharings, want none", len(report.Shared))
	}
	if len(report.Internal) != n-1 {
		t.Fatalf("Internal = %d sharings, want %d", len(report.Internal), n-1)
	}
	for _, s := range report.Internal {
		if s.Kind != "map" || s.First != "[0].(*v1.ConfigMap).ObjectMeta.Labels" {
			t.Fatalf("Internal holds %+v, want each later result against the first", s)
		}
	}
	alloc, pairs := after.TotalAlloc-before.TotalAlloc, uint64(n*n*16)
	t.Logf("CheckGeneration allocated %d bytes for %d results", alloc, n)
	if alloc >= pairs {
		t.Errorf("CheckGeneration allocated %d bytes, the size of the n² pair set (%d)", alloc, pairs)
	}
}

// failingValidator fails validation.
type failingValidator struct{ genFunc }

func (failingValidator) Validate() error { return errors.New("invalid config") }

func TestCheckGeneration_Errors(t *testing.T) {
	fresh := func() ([]*client.Object, error) { return objs(freshConfigMap()), nil }
	cases := []struct {
		name string
		app  *stack.Application
		want string
	}{
		{"nil application", nil, "nil application"},
		{"nil config", app(nil), "call 1"},
		{"validation", app(failingValidator{genFunc(fresh)}), "call 1: validation failed"},
		{"func value", app(genFunc(func() ([]*client.Object, error) {
			return objs(&custom{hook: func() {}}), nil
		})), `unsupported func value at "[0].(*stacktest_test.custom).hook"`},
		{"two NaN map keys", app(genFunc(func() ([]*client.Object, error) {
			x := int32(1)
			weights := map[float64]*int32{}
			weights[math.NaN()] = &x
			weights[math.NaN()] = &x
			return objs(&custom{Weights: weights}), nil
		})), `unsupported map at "[0].(*stacktest_test.custom).Weights": two keys print as [NaN]`},
		{"keys 1 and \"1\"", app(genFunc(func() ([]*client.Object, error) {
			return objs(&unstructured.Unstructured{Object: map[string]any{"m": map[any]any{1: "int", "1": "string"}}}), nil
		})), `unsupported map at "[0].(*unstructured.Unstructured).Object[m].(map[interface {}]interface {})": two keys print as [1]`},
		// A pointer key prints what it points to: refused before then.
		{"pointer map key", app(genFunc(func() ([]*client.Object, error) {
			bad := map[float64]int{}
			bad[math.NaN()] = 1
			bad[math.NaN()] = 2
			return objs(&unstructured.Unstructured{Object: map[string]any{"m": map[*map[float64]int]int{&bad: 0}}}), nil
		})), `unsupported map at "[0].(*unstructured.Unstructured).Object[m].(map[*map[float64]int]int)": a *map[float64]int key is not a string, bool or number`},
		{"array key in an interface", app(genFunc(func() ([]*client.Object, error) {
			return objs(&unstructured.Unstructured{Object: map[string]any{"m": map[any]any{"a": 0, [2]int{1, 2}: 1, nil: 2}}}), nil
		})), `unsupported map at "[0].(*unstructured.Unstructured).Object[m].(map[interface {}]interface {})": a [2]int key is not a string, bool or number`},
		// Whichever entry MapRange returns first, the alike keys are
		// refused before the func value is reached.
		{"alike keys beside a func", app(genFunc(func() ([]*client.Object, error) {
			return objs(&unstructured.Unstructured{Object: map[string]any{"m": map[any]any{1: func() {}, "1": 0}}}), nil
		})), `unsupported map at "[0].(*unstructured.Unstructured).Object[m].(map[interface {}]interface {})": two keys print as [1]`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			report, err := stacktest.CheckGeneration(tc.app)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("err = %v, want one containing %q", err, tc.want)
			}
			if report != nil {
				t.Errorf("report = %+v, want none after an error", report)
			}
		})
	}

	t.Run("second call", func(t *testing.T) {
		cfg := genFunc(func() func() ([]*client.Object, error) {
			n := 0
			return func() ([]*client.Object, error) {
				if n++; n == 2 {
					return nil, errors.New("second call failed")
				}
				return objs(freshConfigMap()), nil
			}
		}())
		report, err := stacktest.CheckGeneration(app(cfg))
		if err == nil || !strings.Contains(err.Error(), "call 2: second call failed") {
			t.Errorf("err = %v, want the second call's error", err)
		}
		if report != nil {
			t.Errorf("report = %+v, want none after an error", report)
		}
	})
}

func TestCheckGeneration_UnexportedFields(t *testing.T) {
	notes := map[string]string{"cached": "yes"}
	cfg := genFunc(func() ([]*client.Object, error) {
		return objs(&custom{notes: notes}), nil
	})
	report, err := stacktest.CheckGeneration(app(cfg))
	if err != nil {
		t.Fatal(err)
	}
	want := []stacktest.Sharing{{Kind: "map", First: "[0].(*stacktest_test.custom).notes", Second: "[0].(*stacktest_test.custom).notes"}}
	if !reflect.DeepEqual(report.Shared, want) {
		t.Errorf("Shared:\n got %+v\nwant %+v", report.Shared, want)
	}
}

// fullConfig implements every optional interface.
type fullConfig struct{}

func (fullConfig) Generate(*stack.Application) ([]*client.Object, error) {
	return objs(freshConfigMap()), nil
}
func (c fullConfig) GenerateContext(_ context.Context, app *stack.Application) ([]*client.Object, error) {
	return c.Generate(app)
}
func (fullConfig) Validate() error                            { return nil }
func (fullConfig) AugmentLayout(*layout.ManifestLayout) error { return nil }
func (fullConfig) WantsOwnLayout() bool                       { return true }

type embeddingWrapper struct{ stack.ApplicationConfig }

type concreteWrapper struct{ fullConfig }

// contextlessWrapper forwards everything but GenerateContext, so kure would
// call it through Generate, without the context.
type contextlessWrapper struct{ inner fullConfig }

func (w contextlessWrapper) Generate(app *stack.Application) ([]*client.Object, error) {
	return w.inner.Generate(app)
}
func (w contextlessWrapper) Validate() error { return w.inner.Validate() }
func (w contextlessWrapper) AugmentLayout(ml *layout.ManifestLayout) error {
	return w.inner.AugmentLayout(ml)
}
func (w contextlessWrapper) WantsOwnLayout() bool { return w.inner.WantsOwnLayout() }

type forwardingWrapper struct{ contextlessWrapper }

func (w forwardingWrapper) GenerateContext(ctx context.Context, app *stack.Application) ([]*client.Object, error) {
	return w.inner.GenerateContext(ctx, app)
}

type augmentOnlyWrapper struct{ inner fullConfig }

func (w augmentOnlyWrapper) Generate(app *stack.Application) ([]*client.Object, error) {
	return w.inner.Generate(app)
}
func (w augmentOnlyWrapper) AugmentLayout(ml *layout.ManifestLayout) error {
	return w.inner.AugmentLayout(ml)
}

func TestInterfacesOf_Wrappers(t *testing.T) {
	want := stacktest.InterfacesOf(fullConfig{})
	if want != (stacktest.Interfaces{Validator: true, ContextApplicationConfig: true, LayoutAugmenter: true, LayoutIntentAugmenter: true}) {
		t.Fatalf("InterfacesOf(fullConfig) = %+v, want all four", want)
	}
	cases := []struct {
		name    string
		wrapper stack.ApplicationConfig
		missing []string
	}{
		{"embeds the interface", embeddingWrapper{fullConfig{}}, []string{"stack.Validator", "stack.ContextApplicationConfig", "layout.LayoutAugmenter", "layout.LayoutIntentAugmenter"}},
		{"embeds the concrete type", concreteWrapper{}, nil},
		{"forwards each interface", forwardingWrapper{}, nil},
		{"forwards all but GenerateContext", contextlessWrapper{}, []string{"stack.ContextApplicationConfig"}},
		{"forwards AugmentLayout only", augmentOnlyWrapper{}, []string{"stack.Validator", "stack.ContextApplicationConfig", "layout.LayoutIntentAugmenter"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := stacktest.InterfacesOf(tc.wrapper).Missing(want)
			if !reflect.DeepEqual(got, tc.missing) {
				t.Errorf("Missing = %q, want %q", got, tc.missing)
			}
		})
	}
	if got := stacktest.InterfacesOf(nil); got != (stacktest.Interfaces{}) {
		t.Errorf("InterfacesOf(nil) = %+v, want none", got)
	}
}

// TestInterfaces_MatchesApplicationConfigList holds Interfaces to the list of
// optional interfaces in the doc comment of stack.ApplicationConfig. It does
// not see an interface kure asserts and that comment leaves out.
func TestInterfaces_MatchesApplicationConfigList(t *testing.T) {
	const (
		source = "../application.go"
		before = "The optional interfaces "
		after  = " are found by type assertion"
		fix    = "add the field to Interfaces, to InterfacesOf, to Missing and to fullConfig"
	)
	file, err := parser.ParseFile(token.NewFileSet(), source, nil, parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	var doc string
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.TYPE {
			continue
		}
		if spec, ok := gen.Specs[0].(*ast.TypeSpec); ok && spec.Name.Name == "ApplicationConfig" {
			doc = strings.Join(strings.Fields(gen.Doc.Text()), " ")
		}
	}
	_, rest, found := strings.Cut(doc, before)
	list, _, closed := strings.Cut(rest, after)
	if !found || !closed {
		t.Fatalf("%s: the comment of ApplicationConfig no longer says %q...%q; point this test at the list of optional interfaces", source, before, after)
	}
	// The comment is in package stack, so it names that package's interfaces
	// without a qualifier.
	listed := regexp.MustCompile(`(?:\w+\.)?\b[A-Z]\w*`).FindAllString(list, -1)

	all := stacktest.InterfacesOf(fullConfig{})
	var fields []string
	for f, v := range reflect.ValueOf(all).Fields() {
		fields = append(fields, f.Name)
		if !v.Bool() {
			t.Errorf("InterfacesOf(fullConfig).%s = false: %s", f.Name, fix)
		}
	}
	var reported, named []string
	for _, name := range (stacktest.Interfaces{}).Missing(all) {
		reported = append(reported, strings.TrimPrefix(name, "stack."))
		_, short, _ := strings.Cut(name, ".")
		named = append(named, short)
	}
	if !slices.Equal(named, fields) {
		t.Errorf("Missing names %q for the fields %q: %s", named, fields, fix)
	}
	slices.Sort(reported)
	slices.Sort(listed)
	if !slices.Equal(reported, listed) {
		t.Errorf("Missing names %q, the comment of ApplicationConfig names %q: %s", reported, listed, fix)
	}
}
