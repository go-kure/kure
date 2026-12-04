package kubernetes

import (
	"testing"

	mariadbv1alpha1 "github.com/mariadb-operator/mariadb-operator/v26/api/v1alpha1"
	"k8s.io/apimachinery/pkg/runtime"
)

// kure registers the k8s.mariadb.com/v1alpha1 kinds by hand, not through the
// upstream AddToScheme, because it leaves MaxScale out. A hand list goes stale
// without a sound when an upstream release adds a kind, so this test holds it to
// upstream's own registration: every kind upstream registers is in kure's scheme
// at the same Go type, except MaxScale, which is not in it at all.
func TestScheme_MariaDBMatchesUpstreamLessMaxScale(t *testing.T) {
	if err := RegisterSchemes(); err != nil {
		t.Fatalf("RegisterSchemes: %v", err)
	}
	upstream := runtime.NewScheme()
	if err := mariadbv1alpha1.AddToScheme(upstream); err != nil {
		t.Fatalf("upstream AddToScheme: %v", err)
	}

	excluded := map[string]bool{"MaxScale": true, "MaxScaleList": true}
	gv := mariadbv1alpha1.GroupVersion
	ours := Scheme.KnownTypes(gv)
	theirs := upstream.KnownTypes(gv)
	if len(theirs) == 0 {
		t.Fatalf("upstream registers no kinds in %s", gv)
	}

	for kind, typ := range theirs {
		got, registered := ours[kind]
		switch {
		case excluded[kind] && registered:
			t.Errorf("%s/%s is registered; kure leaves it out", gv, kind)
		case excluded[kind]:
		case !registered:
			t.Errorf("%s/%s is registered upstream and missing from kure's scheme", gv, kind)
		case got != typ:
			t.Errorf("%s/%s is registered as %s, upstream registers %s", gv, kind, got, typ)
		}
	}
	for kind := range ours {
		if _, ok := theirs[kind]; !ok {
			t.Errorf("%s/%s is in kure's scheme but upstream does not register it", gv, kind)
		}
	}
}
