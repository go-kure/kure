//go:build integration

package fluxcd_test

import (
	"testing"

	"github.com/go-kure/kure/pkg/stack"
	fluxstack "github.com/go-kure/kure/pkg/stack/fluxcd"
	"github.com/go-kure/kure/pkg/stack/layout"
)

func TestGenerateGotkBootstrap(t *testing.T) {
	bg := fluxstack.NewBootstrapGenerator()

	config := &stack.BootstrapConfig{
		Enabled:  true,
		FluxMode: "gotk",
	}

	rootNode := &stack.Node{Name: "test-cluster"}

	// No FluxVersion: built from the vendored bundle, no network.
	_, _ = bg.GenerateBootstrap(config, rootNode, layout.LayoutRules{})
}

func TestGenerateGotkBootstrapWithOptions(t *testing.T) {
	bg := fluxstack.NewBootstrapGenerator()

	config := &stack.BootstrapConfig{
		Enabled:         true,
		FluxMode:        "gotk",
		FluxVersion:     fluxstack.GotkVersion,
		Registry:        "ghcr.io/fluxcd",
		ImagePullSecret: "my-secret",
		Components:      []string{"source-controller", "kustomize-controller"},
		SourceURL:       "oci://registry.example.com/flux-system",
		SourceRef:       "latest",
	}

	rootNode := &stack.Node{Name: "test-cluster"}

	// The vendored version: no network.
	_, _ = bg.GenerateBootstrap(config, rootNode, layout.LayoutRules{})
}
