package v1beta1

import (
	"reflect"
	"testing"

	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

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
		"VMSingle": reflect.TypeFor[VMSingle](),
		"VMAgent":  reflect.TypeFor[VMAgent](),
		"VMAlert":  reflect.TypeFor[VMAlert](),

		"VMAlertmanager":       reflect.TypeFor[VMAlertmanager](),
		"VMAlertmanagerConfig": reflect.TypeFor[VMAlertmanagerConfig](),
		"VMAuth":               reflect.TypeFor[VMAuth](),
		"VMCluster":            reflect.TypeFor[VMCluster](),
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
		if typ.PkgPath() != reflect.TypeFor[VMSingle]().PkgPath() {
			continue // the meta types AddToGroupVersion adds
		}
		if _, ok := want[gvk]; !ok {
			t.Errorf("unexpected kind %s registered", gvk)
		}
	}
}
