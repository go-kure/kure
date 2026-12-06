package v1alpha1

import (
	"reflect"
	"testing"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/utils/ptr"

	vmv1beta1 "github.com/go-kure/kure/pkg/kubernetes/victoriametrics/api/v1beta1"
)

func TestVMDistributedCreatesClusterRBAC(t *testing.T) {
	secret := &corev1.SecretKeySelector{LocalObjectReference: corev1.LocalObjectReference{Name: "token"}, Key: "t"}
	withSecret := VMDistributedZoneRemoteWriteSpec{BearerTokenSecret: secret}
	single := func(sa string, ingestOnly *bool) *VMDistributedZoneSingle {
		return &VMDistributedZoneSingle{Spec: &vmv1beta1.VMSingleSpec{ServiceAccountName: sa, IngestOnlyMode: ingestOnly}}
	}
	agent := func(sa string) VMDistributedZoneAgent {
		return VMDistributedZoneAgent{Spec: VMDistributedZoneAgentSpec{ServiceAccountName: sa}}
	}
	for name, tc := range map[string]struct {
		spec VMDistributedSpec
		want bool
	}{
		"empty":            {VMDistributedSpec{}, false},
		"zones, no secret": {VMDistributedSpec{Zones: []VMDistributedZone{{Name: "a"}, {Name: "b"}}}, false},
		"secret in common, own account": {VMDistributedSpec{
			Zones:      []VMDistributedZone{{Name: "a"}},
			ZoneCommon: VMDistributedZoneCommon{RemoteWrite: withSecret},
		}, true},
		"secret in one zone reaches every agent": {VMDistributedSpec{
			Zones: []VMDistributedZone{{Name: "a", VMAgent: agent("mine")}, {Name: "b", RemoteWrite: withSecret}},
		}, true},
		"secret, every agent named by its zone": {VMDistributedSpec{
			Zones:      []VMDistributedZone{{Name: "a", VMAgent: agent("mine")}},
			ZoneCommon: VMDistributedZoneCommon{RemoteWrite: withSecret},
		}, false},
		"secret, every agent named in common": {VMDistributedSpec{
			Zones:      []VMDistributedZone{{Name: "a"}},
			ZoneCommon: VMDistributedZoneCommon{RemoteWrite: withSecret, VMAgent: agent("mine")},
		}, false},
		"secret, no zone, so no agent": {VMDistributedSpec{
			ZoneCommon: VMDistributedZoneCommon{RemoteWrite: withSecret},
		}, false},
		"single, not ingest only, own account": {VMDistributedSpec{
			BackendType: VMDistributedBackendTypeVMSingle,
			Zones:       []VMDistributedZone{{Name: "a", VMSingle: single("", ptr.To(false))}},
		}, true},
		"single, ingest only by default": {VMDistributedSpec{
			BackendType: VMDistributedBackendTypeVMSingle,
			Zones:       []VMDistributedZone{{Name: "a", VMSingle: single("", nil)}},
		}, false},
		"single, common not ingest only, zone account": {VMDistributedSpec{
			BackendType: VMDistributedBackendTypeVMSingle,
			Zones:       []VMDistributedZone{{Name: "a", VMSingle: single("mine", nil)}},
			ZoneCommon:  VMDistributedZoneCommon{VMSingle: single("", ptr.To(false))},
		}, false},
		"single, common not ingest only, one zone without account": {VMDistributedSpec{
			BackendType: VMDistributedBackendTypeVMSingle,
			Zones:       []VMDistributedZone{{Name: "a", VMSingle: single("mine", nil)}, {Name: "b"}},
			ZoneCommon:  VMDistributedZoneCommon{VMSingle: single("", ptr.To(false))},
		}, true},
		"single, zone sets ingest only over common": {VMDistributedSpec{
			BackendType: VMDistributedBackendTypeVMSingle,
			Zones:       []VMDistributedZone{{Name: "a", VMSingle: single("", ptr.To(true))}},
			ZoneCommon:  VMDistributedZoneCommon{VMSingle: single("", ptr.To(false))},
		}, false},
		"single settings under a cluster backend": {VMDistributedSpec{
			Zones: []VMDistributedZone{{Name: "a", VMSingle: single("", ptr.To(false))}},
		}, false},
	} {
		if got := tc.spec.CreatesClusterRBAC(); got != tc.want {
			t.Errorf("%s: CreatesClusterRBAC() = %v, want %v", name, got, tc.want)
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
		"VMDistributed": reflect.TypeFor[VMDistributed](),
		"VLDistributed": reflect.TypeFor[VLDistributed](),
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
		if typ.PkgPath() != reflect.TypeFor[VMDistributed]().PkgPath() {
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
	for _, obj := range []runtime.Object{&VMDistributed{}, &VLDistributed{}} {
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
