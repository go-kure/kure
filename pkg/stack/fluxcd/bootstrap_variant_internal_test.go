package fluxcd

import (
	"slices"
	"testing"

	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
)

// TestDistributionVariantsMatchTheVendoredCRD holds distributionVariants to the
// enum of the FluxInstance CRD in the vendored install bundle, which moves with
// the flux-operator module: a value added or dropped upstream fails here rather
// than being refused, or admitted, in silence.
func TestDistributionVariantsMatchTheVendoredCRD(t *testing.T) {
	const name = "fluxinstances.fluxcd.controlplane.io"
	objs, err := FluxOperatorInstallObjects()
	if err != nil {
		t.Fatalf("FluxOperatorInstallObjects() error = %v", err)
	}
	var crd *apiextensionsv1.CustomResourceDefinition
	for _, o := range objs {
		if o.GetName() != name {
			continue
		}
		switch typed := o.(type) {
		case *apiextensionsv1.CustomResourceDefinition:
			crd = typed
		case *unstructured.Unstructured:
			crd = &apiextensionsv1.CustomResourceDefinition{}
			if err := runtime.DefaultUnstructuredConverter.FromUnstructured(typed.Object, crd); err != nil {
				t.Fatalf("the vendored %s is not a CustomResourceDefinition: %v", name, err)
			}
		}
	}
	if crd == nil {
		t.Fatalf("no CustomResourceDefinition %q in the vendored flux-operator bundle (%s)", name, FluxOperatorVersion)
	}

	compared := 0
	for _, version := range crd.Spec.Versions {
		if !version.Served || version.Schema == nil {
			continue
		}
		schema := version.Schema.OpenAPIV3Schema.Properties["spec"].Properties["distribution"].Properties["variant"]
		var enum []string
		for _, value := range schema.Enum {
			enum = append(enum, string(value.Raw))
		}
		var want []string
		for _, value := range distributionVariants {
			want = append(want, `"`+value+`"`)
		}
		slices.Sort(enum)
		slices.Sort(want)
		if !slices.Equal(enum, want) {
			t.Errorf("%s %s spec.distribution.variant enum = %v, distributionVariants = %v", name, version.Name, enum, want)
		}
		compared++
	}
	if compared == 0 {
		t.Fatalf("the vendored %s serves no version with a schema: nothing was compared", name)
	}
}
