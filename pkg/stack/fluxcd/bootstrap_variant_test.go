package fluxcd_test

import (
	"strings"
	"testing"

	fluxv1 "github.com/controlplaneio-fluxcd/flux-operator/api/v1"

	"github.com/go-kure/kure/pkg/errors"
	"github.com/go-kure/kure/pkg/stack"
	fluxstack "github.com/go-kure/kure/pkg/stack/fluxcd"
	"github.com/go-kure/kure/pkg/stack/layout"
)

// distributionVariants are the values the FluxInstance CRD admits for
// spec.distribution.variant.
var distributionVariants = []string{
	"upstream-alpine",
	"enterprise-alpine",
	"enterprise-distroless",
	"enterprise-distroless-fips",
}

func mirrorConfig(mode, variant string) *stack.BootstrapConfig {
	return &stack.BootstrapConfig{
		Enabled:     true,
		FluxMode:    mode,
		FluxVersion: "2.x",
		Registry:    "mirror.example.com/fluxcd",
		Variant:     variant,
	}
}

// TestBootstrapVariantReachesTheFluxInstance covers both public entry points,
// under both spellings of flux-operator mode. An empty Variant is the control:
// the field stays empty and so out of the serialized object.
func TestBootstrapVariantReachesTheFluxInstance(t *testing.T) {
	for _, mode := range []string{"flux-operator", ""} {
		for _, variant := range append([]string{""}, distributionVariants...) {
			t.Run("mode="+mode+"/variant="+variant, func(t *testing.T) {
				bg := fluxstack.NewBootstrapGenerator()
				want := fluxv1.Distribution{Version: "2.x", Registry: "mirror.example.com/fluxcd", Variant: variant}

				resources, err := bg.GenerateBootstrap(mirrorConfig(mode, variant), &stack.Node{Name: "prod"}, layout.LayoutRules{})
				if err != nil {
					t.Fatalf("GenerateBootstrap() error = %v", err)
				}
				if got := findFluxInstance(t, resources).Spec.Distribution; got != want {
					t.Errorf("GenerateBootstrap() spec.distribution = %+v, want %+v", got, want)
				}

				fi, err := bg.GenerateFluxInstance(mirrorConfig(mode, variant), &stack.Node{Name: "prod"}, layout.LayoutRules{})
				if err != nil {
					t.Fatalf("GenerateFluxInstance() error = %v", err)
				}
				if fi.Spec.Distribution != want {
					t.Errorf("GenerateFluxInstance() spec.distribution = %+v, want %+v", fi.Spec.Distribution, want)
				}
			})
		}
	}
}

// TestBootstrapRefusesAnUnknownVariant checks that the error names every value
// the caller may use instead, and that nothing is returned with it.
func TestBootstrapRefusesAnUnknownVariant(t *testing.T) {
	// A near miss, a wrong case and padding: each is outside the CRD's enum.
	for _, variant := range []string{"alpine", "Upstream-Alpine", " upstream-alpine", " "} {
		t.Run("variant="+variant, func(t *testing.T) {
			bg := fluxstack.NewBootstrapGenerator()
			check := func(entry string, err error) {
				t.Helper()
				if err == nil {
					t.Fatalf("%s error = nil, want a refusal of variant %q", entry, variant)
				}
				if !errors.IsType(err, errors.ErrorTypeResource) {
					t.Errorf("%s error type = %T (%v), want a resource validation error", entry, err, err)
				}
				for _, want := range append([]string{"variant"}, distributionVariants...) {
					if !strings.Contains(err.Error(), want) {
						t.Errorf("%s error does not name %q: %v", entry, want, err)
					}
				}
			}

			resources, err := bg.GenerateBootstrap(mirrorConfig("flux-operator", variant), &stack.Node{Name: "prod"}, layout.LayoutRules{})
			check("GenerateBootstrap()", err)
			if len(resources) != 0 {
				t.Errorf("GenerateBootstrap() returned %d resources alongside an error, want none", len(resources))
			}

			fi, err := bg.GenerateFluxInstance(mirrorConfig("flux-operator", variant), &stack.Node{Name: "prod"}, layout.LayoutRules{})
			check("GenerateFluxInstance()", err)
			if fi != nil {
				t.Errorf("GenerateFluxInstance() = %v alongside an error, want nil", fi)
			}
		})
	}
}

// TestGotkBootstrapRefusesAVariant covers a value flux-operator mode accepts
// and one it does not: gotk mode has nowhere to write either.
func TestGotkBootstrapRefusesAVariant(t *testing.T) {
	for _, variant := range []string{"upstream-alpine", "alpine"} {
		t.Run("variant="+variant, func(t *testing.T) {
			resources, err := fluxstack.NewBootstrapGenerator().GenerateBootstrap(
				mirrorConfig(fluxstack.ModeGotk, variant), &stack.Node{Name: "prod"}, layout.LayoutRules{})
			if err == nil {
				t.Fatal("GenerateBootstrap() error = nil, want a refusal of Variant in gotk mode")
			}
			if !errors.IsType(err, errors.ErrorTypeResource) {
				t.Errorf("error type = %T (%v), want a resource validation error", err, err)
			}
			for _, want := range []string{"variant", "flux-operator mode only"} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error does not name %q: %v", want, err)
				}
			}
			if len(resources) != 0 {
				t.Errorf("GenerateBootstrap() returned %d resources alongside an error, want none", len(resources))
			}
		})
	}
}
