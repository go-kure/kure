package io

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	reflectorv1 "github.com/fluxcd/image-reflector-controller/api/v1"
	admissionregistrationv1 "k8s.io/api/admissionregistration/v1"
	coordinationv1 "k8s.io/api/coordination/v1"
	discoveryv1 "k8s.io/api/discovery/v1"
	flowcontrolv1 "k8s.io/api/flowcontrol/v1"
	nodev1 "k8s.io/api/node/v1"
	resourcev1 "k8s.io/api/resource/v1"
	schedulingv1 "k8s.io/api/scheduling/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	apiregistrationv1 "k8s.io/kube-aggregator/pkg/apis/apiregistration/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	errors2 "github.com/go-kure/kure/pkg/errors"
)

// The base kinds registered from scheduling/v1, discovery/v1, coordination/v1,
// node/v1, admissionregistration/v1, resource/v1 and flowcontrol/v1 parse to
// their upstream Go types. Before
// they were registered a strict parse refused them and a parse with
// AllowUnstructured returned *unstructured.Unstructured, so both modes are
// asserted: the second is the one a caller's type switch notices.
func TestParseYAML_BaseKindsAreTyped(t *testing.T) {
	cases := []struct {
		apiVersion string
		kind       string
		want       client.Object
	}{
		{"scheduling.k8s.io/v1", "PriorityClass", &schedulingv1.PriorityClass{}},
		{"discovery.k8s.io/v1", "EndpointSlice", &discoveryv1.EndpointSlice{}},
		{"coordination.k8s.io/v1", "Lease", &coordinationv1.Lease{}},
		{"node.k8s.io/v1", "RuntimeClass", &nodev1.RuntimeClass{}},
		{"admissionregistration.k8s.io/v1", "MutatingWebhookConfiguration", &admissionregistrationv1.MutatingWebhookConfiguration{}},
		{"admissionregistration.k8s.io/v1", "ValidatingWebhookConfiguration", &admissionregistrationv1.ValidatingWebhookConfiguration{}},
		{"admissionregistration.k8s.io/v1", "ValidatingAdmissionPolicy", &admissionregistrationv1.ValidatingAdmissionPolicy{}},
		{"admissionregistration.k8s.io/v1", "ValidatingAdmissionPolicyBinding", &admissionregistrationv1.ValidatingAdmissionPolicyBinding{}},
		{"admissionregistration.k8s.io/v1", "MutatingAdmissionPolicy", &admissionregistrationv1.MutatingAdmissionPolicy{}},
		{"admissionregistration.k8s.io/v1", "MutatingAdmissionPolicyBinding", &admissionregistrationv1.MutatingAdmissionPolicyBinding{}},
		// The Flux image kinds, registered from image-reflector-controller's API
		// module, changed the same way.
		{"image.toolkit.fluxcd.io/v1", "ImageRepository", &reflectorv1.ImageRepository{}},
		{"image.toolkit.fluxcd.io/v1", "ImagePolicy", &reflectorv1.ImagePolicy{}},
		// APIService, registered from k8s.io/kube-aggregator, as well. It was
		// the refused control below until then.
		{"apiregistration.k8s.io/v1", "APIService", &apiregistrationv1.APIService{}},
		// Dynamic resource allocation and API priority and fairness.
		{"resource.k8s.io/v1", "DeviceClass", &resourcev1.DeviceClass{}},
		{"resource.k8s.io/v1", "DeviceTaintRule", &resourcev1.DeviceTaintRule{}},
		{"resource.k8s.io/v1", "ResourceClaim", &resourcev1.ResourceClaim{}},
		{"resource.k8s.io/v1", "ResourceClaimTemplate", &resourcev1.ResourceClaimTemplate{}},
		{"resource.k8s.io/v1", "ResourceSlice", &resourcev1.ResourceSlice{}},
		{"flowcontrol.apiserver.k8s.io/v1", "FlowSchema", &flowcontrolv1.FlowSchema{}},
		{"flowcontrol.apiserver.k8s.io/v1", "PriorityLevelConfiguration", &flowcontrolv1.PriorityLevelConfiguration{}},
	}
	for _, c := range cases {
		doc := fmt.Sprintf("apiVersion: %s\nkind: %s\nmetadata:\n  name: sample\n", c.apiVersion, c.kind)
		for _, m := range parseModes {
			t.Run(c.kind+"/"+m.name, func(t *testing.T) {
				objs, err := ParseYAMLWithOptions([]byte(doc), m.opts)
				if err != nil {
					t.Fatalf("parse: %v", err)
				}
				if len(objs) != 1 {
					t.Fatalf("got %d objects, want 1", len(objs))
				}
				if got, want := reflect.TypeOf(objs[0]), reflect.TypeOf(c.want); got != want {
					t.Errorf("parsed as %v, want %v", got, want)
				}
				if objs[0].GetName() != "sample" {
					t.Errorf("name = %q, want %q", objs[0].GetName(), "sample")
				}
				gvk := objs[0].GetObjectKind().GroupVersionKind()
				if gvk.GroupVersion().String() != c.apiVersion || gvk.Kind != c.kind {
					t.Errorf("GVK = %s, want %s %s", gvk, c.apiVersion, c.kind)
				}
			})
		}
	}
}

// A typed object holds the pinned Go type's fields and no others, so what a
// parse with AllowUnstructured kept while the kind was unregistered is not there
// to encode once it is registered. pkg/io/README.md states this.
func TestParseYAML_TypedKindKeepsOnlyKnownFields(t *testing.T) {
	doc := "apiVersion: resource.k8s.io/v1\nkind: DeviceClass\nmetadata:\n  name: sample\nspec:\n  notAField: kept\n"
	objs, err := ParseYAMLWithOptions([]byte(doc), ParseOptions{AllowUnstructured: true})
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	out, err := EncodeObjectsToYAML([]*client.Object{&objs[0]})
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	if !strings.Contains(string(out), "name: sample") || strings.Contains(string(out), "notAField") {
		t.Errorf("encoded = %q, want the object without the unknown field", out)
	}
}

// Registering a kind registers its list type with it. What the parser does
// with a list of these kinds is asserted in runtime_lists_test.go, next to the
// control that was registered all along.

// VerticalPodAutoscaler is a kind kure does not register: it is out of scope,
// for the reasons pkg/kubernetes/README.md gives under "Base kinds covered". It
// is the control for the test above: a strict parse still refuses it, so
// "typed" there is a statement about the registered kinds and not about every
// kind a cluster serves. What stays available is asserted with it: a parse with
// AllowUnstructured returns the object untyped.
func TestParseYAML_UnregisteredKindIsStillRefused(t *testing.T) {
	doc := "apiVersion: autoscaling.k8s.io/v1\nkind: VerticalPodAutoscaler\nmetadata:\n  name: sample\n  namespace: default\n"
	_, err := ParseYAML([]byte(doc))
	if err == nil {
		t.Fatal("a strict parse must refuse a kind the scheme does not register")
	}
	var parseErrs *errors2.ParseErrors
	if !errors.As(err, &parseErrs) {
		t.Fatalf("error is %T, want *errors.ParseErrors: %v", err, err)
	}

	objs, err := ParseYAMLWithOptions([]byte(doc), ParseOptions{AllowUnstructured: true})
	if err != nil {
		t.Fatalf("parse with AllowUnstructured: %v", err)
	}
	if len(objs) != 1 {
		t.Fatalf("got %d objects, want 1", len(objs))
	}
	if _, ok := objs[0].(*unstructured.Unstructured); !ok {
		t.Errorf("parsed as %T, want *unstructured.Unstructured", objs[0])
	}
	if got := objs[0].GetObjectKind().GroupVersionKind().Kind; got != "VerticalPodAutoscaler" {
		t.Errorf("kind = %q, want VerticalPodAutoscaler", got)
	}
}
