package v1

import (
	"encoding/json"
	"reflect"
	"testing"

	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

func TestVLAgentCreatesClusterRBAC(t *testing.T) {
	for name, tc := range map[string]struct {
		spec VLAgentSpec
		want bool
	}{
		"empty":                    {VLAgentSpec{}, false},
		"collector, own account":   {VLAgentSpec{K8sCollector: VLAgentK8sCollector{Enabled: true}}, true},
		"collector, given account": {VLAgentSpec{ServiceAccountName: "mine", K8sCollector: VLAgentK8sCollector{Enabled: true}}, false},
		"no collector":             {VLAgentSpec{ServiceAccountName: "mine"}, false},
	} {
		if got := tc.spec.CreatesClusterRBAC(); got != tc.want {
			t.Errorf("%s: CreatesClusterRBAC() = %v, want %v", name, got, tc.want)
		}
	}
}

// TestVMEstimatorHasConfigReloader: the operator creates the storage section
// where it is unset, and the storage pod always runs a reloader.
func TestVMEstimatorHasConfigReloader(t *testing.T) {
	for name, spec := range map[string]VMEstimatorSpec{
		"empty":           {},
		"storage written": {Storage: &VMEstimatorStorage{}},
		"select only":     {Select: &VMEstimatorSelect{}},
	} {
		if !spec.HasConfigReloader() {
			t.Errorf("%s: HasConfigReloader() = false, want true", name)
		}
	}
}

// TestFieldsListString: the operator's decoder takes a string whose content
// decodes into a []string, the strings "null" and "[null]" included, and refuses
// any other, a JSON null value and an empty string included; an unset field is
// left out of an encoding, so what kure encodes decodes again.
func TestFieldsListString(t *testing.T) {
	type holds struct {
		Fields FieldsListString `json:"fields,omitempty"`
	}
	var got holds
	if err := json.Unmarshal([]byte(`{"fields":"[\"a\",\"b\"]"}`), &got); err != nil {
		t.Fatal(err)
	}
	if want := FieldsListString(`["a","b"]`); got.Fields != want {
		t.Errorf("decoded %q, want %q", got.Fields, want)
	}
	for _, in := range []holds{got, {}} {
		encoded, err := json.Marshal(in)
		if err != nil {
			t.Fatal(err)
		}
		var again holds
		if err := json.Unmarshal(encoded, &again); err != nil || again != in {
			t.Errorf("%s decoded to %+v, %v; want %+v", encoded, again, err, in)
		}
	}
	for _, taken := range []string{`{"fields":"null"}`, `{"fields":"[null]"}`} {
		if err := json.Unmarshal([]byte(taken), &holds{}); err != nil {
			t.Errorf("%s: %v, want it accepted as the operator accepts it", taken, err)
		}
	}
	for _, bad := range []string{`{"fields":null}`, `{"fields":""}`, `{"fields":"a,b"}`, `{"fields":["a"]}`, `{"fields":"[1]"}`} {
		if err := json.Unmarshal([]byte(bad), &holds{}); err == nil {
			t.Errorf("%s decoded with no error", bad)
		}
	}
}

// TestAddToScheme: the package's kinds register under the operator's group and
// version, each as its own Go type, and nothing else of this package does.
func TestAddToScheme(t *testing.T) {
	if got := SchemeGroupVersion.String(); got != GroupVersion {
		t.Fatalf("SchemeGroupVersion = %q, GroupVersion = %q", got, GroupVersion)
	}
	s := runtime.NewScheme()
	if err := AddToScheme(s); err != nil {
		t.Fatal(err)
	}
	want := map[string]reflect.Type{
		"VLSingle":    reflect.TypeFor[VLSingle](),
		"VLAgent":     reflect.TypeFor[VLAgent](),
		"VLCluster":   reflect.TypeFor[VLCluster](),
		"VTSingle":    reflect.TypeFor[VTSingle](),
		"VTAgent":     reflect.TypeFor[VTAgent](),
		"VTCluster":   reflect.TypeFor[VTCluster](),
		"VMAnomaly":   reflect.TypeFor[VMAnomaly](),
		"VMEstimator": reflect.TypeFor[VMEstimator](),
	}
	for kind, typ := range want {
		gvk := schema.GroupVersionKind{Group: SchemeGroupVersion.Group, Version: SchemeGroupVersion.Version, Kind: kind}
		got, ok := s.AllKnownTypes()[gvk]
		if !ok {
			t.Errorf("%s is not registered", gvk)
			continue
		}
		if got != typ {
			t.Errorf("%s registers %s, want %s", gvk, got, typ)
		}
	}
	for gvk, typ := range s.KnownTypes(SchemeGroupVersion) {
		if typ.PkgPath() != reflect.TypeFor[VLSingle]().PkgPath() {
			continue // the meta types AddToGroupVersion adds
		}
		if _, ok := want[gvk]; !ok {
			t.Errorf("unexpected kind %s registered", gvk)
		}
	}
}

// TestObjectCopies: an object copies to an equal object that shares nothing
// with it, a spec copy likewise, and a nil copies to nil.
func TestObjectCopies(t *testing.T) {
	for _, obj := range []runtime.Object{
		&VLSingle{}, &VLAgent{}, &VLCluster{}, &VTSingle{}, &VTAgent{}, &VTCluster{}, &VMAnomaly{}, &VMEstimator{},
	} {
		name := reflect.TypeOf(obj).Elem().Name()
		got := obj.DeepCopyObject()
		if got == obj || !reflect.DeepEqual(got, obj) {
			t.Errorf("%s: object copy = %#v, want an equal copy", name, got)
		}
		spec := reflect.ValueOf(obj).Elem().FieldByName("Spec").Addr()
		copied := spec.MethodByName("DeepCopySpec").Call(nil)[0]
		if copied.Pointer() == spec.Pointer() || !reflect.DeepEqual(copied.Interface(), spec.Interface()) {
			t.Errorf("%s: spec copy = %#v, want an equal copy", name, copied.Interface())
		}
		none, _ := reflect.Zero(reflect.TypeOf(obj)).Interface().(runtime.Object)
		if nilCopy := none.DeepCopyObject(); nilCopy != nil {
			t.Errorf("%s: a nil object copies to %v", name, nilCopy)
		}
	}
}
