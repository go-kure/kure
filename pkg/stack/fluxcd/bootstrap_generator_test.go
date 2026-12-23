package fluxcd_test

import (
	"reflect"
	"strings"
	"testing"
	"time"

	fluxv1 "github.com/controlplaneio-fluxcd/flux-operator/api/v1"
	kustv1 "github.com/fluxcd/kustomize-controller/api/v1"
	sourcev1 "github.com/fluxcd/source-controller/api/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/go-kure/kure/internal/kuretest"
	"github.com/go-kure/kure/pkg/stack"
	fluxstack "github.com/go-kure/kure/pkg/stack/fluxcd"
	"github.com/go-kure/kure/pkg/stack/layout"
)

// assertOCISource fails unless the resources hold an OCIRepository and a
// Kustomization that reads it.
func assertOCISource(t *testing.T, resources []client.Object) {
	t.Helper()
	var source, ref string
	for _, obj := range resources {
		switch o := obj.(type) {
		case *sourcev1.OCIRepository:
			source = o.Name
		case *kustv1.Kustomization:
			ref = o.Spec.SourceRef.Kind + "/" + o.Spec.SourceRef.Name
		}
	}
	if source == "" || ref != "OCIRepository/"+source {
		t.Errorf("OCIRepository %q, Kustomization sourceRef %q", source, ref)
	}
}

// findFluxInstance locates the FluxInstance in a flux-operator bootstrap
// resource list. Since v0.1.0-rc.5 the list also contains the Flux
// Operator install bundle (Namespace, CRDs, RBAC, Deployment, Service)
// so FluxInstance is no longer at index 0.
func findFluxInstance(t *testing.T, resources []client.Object) *fluxv1.FluxInstance {
	t.Helper()
	for _, obj := range resources {
		if fi, ok := obj.(*fluxv1.FluxInstance); ok {
			return fi
		}
	}
	t.Fatalf("FluxInstance not found in %d resources", len(resources))
	return nil
}

func TestNewBootstrapGenerator(t *testing.T) {
	bg := fluxstack.NewBootstrapGenerator()

	if bg == nil {
		t.Fatal("expected non-nil bootstrap generator")
	}

	if bg.DefaultNamespace != "flux-system" {
		t.Errorf("DefaultNamespace = %q, want %q", bg.DefaultNamespace, "flux-system")
	}

	if bg.DefaultInterval != 60*time.Minute {
		t.Errorf("DefaultInterval = %v, want 60 minutes", bg.DefaultInterval)
	}
}

func TestSupportedBootstrapModes(t *testing.T) {
	bg := fluxstack.NewBootstrapGenerator()
	modes := bg.SupportedBootstrapModes()

	expectedModes := []string{"flux-operator", "gotk"}

	if len(modes) != len(expectedModes) {
		t.Errorf("SupportedBootstrapModes() returned %d modes, want %d", len(modes), len(expectedModes))
	}

	for i, mode := range expectedModes {
		if modes[i] != mode {
			t.Errorf("SupportedBootstrapModes()[%d] = %q, want %q", i, modes[i], mode)
		}
	}
}

func TestGenerateBootstrapNil(t *testing.T) {
	bg := fluxstack.NewBootstrapGenerator()

	rootNode := &stack.Node{Name: "test"}

	// Nil config
	resources, err := bg.GenerateBootstrap(nil, rootNode, layout.LayoutRules{})
	if err != nil {
		t.Errorf("GenerateBootstrap(nil, _) error = %v", err)
	}
	if resources != nil {
		t.Error("expected nil resources for nil config")
	}
}

func TestGenerateBootstrapDisabled(t *testing.T) {
	bg := fluxstack.NewBootstrapGenerator()

	config := &stack.BootstrapConfig{
		Enabled: false,
	}
	rootNode := &stack.Node{Name: "test"}

	resources, err := bg.GenerateBootstrap(config, rootNode, layout.LayoutRules{})
	if err != nil {
		t.Errorf("GenerateBootstrap(disabled, _) error = %v", err)
	}
	if resources != nil {
		t.Error("expected nil resources for disabled config")
	}
}

func TestGenerateBootstrapInvalidMode(t *testing.T) {
	bg := fluxstack.NewBootstrapGenerator()

	config := &stack.BootstrapConfig{
		Enabled:  true,
		FluxMode: "invalid",
	}
	rootNode := &stack.Node{Name: "test"}

	_, err := bg.GenerateBootstrap(config, rootNode, layout.LayoutRules{})
	if err == nil {
		t.Error("expected error for invalid flux mode")
	}
}

func TestGenerateFluxOperatorBootstrap(t *testing.T) {
	bg := fluxstack.NewBootstrapGenerator()

	config := &stack.BootstrapConfig{
		Enabled:     true,
		FluxMode:    "flux-operator",
		FluxVersion: "v2.0.0",
		Registry:    "ghcr.io/fluxcd",
		SourceURL:   "oci://registry.example.com/flux-system",
		SourceRef:   "latest",
	}

	rootNode := &stack.Node{Name: "test-cluster"}

	resources, err := bg.GenerateBootstrap(config, rootNode, layout.LayoutRules{})
	if err != nil {
		t.Fatalf("GenerateBootstrap() error = %v", err)
	}

	// Should return at least a FluxInstance
	if len(resources) == 0 {
		t.Error("expected at least one resource for flux-operator mode")
	}
	kuretest.AssertValid(t, resources...)
}

func TestGenerateFluxOperatorBootstrapWithComponents(t *testing.T) {
	bg := fluxstack.NewBootstrapGenerator()

	config := &stack.BootstrapConfig{
		Enabled:     true,
		FluxMode:    "flux-operator",
		FluxVersion: "v2.4.0",
		Registry:    "ghcr.io/fluxcd",
		Components:  []string{"source-controller", "kustomize-controller"},
	}

	rootNode := &stack.Node{Name: "test-cluster"}

	resources, err := bg.GenerateBootstrap(config, rootNode, layout.LayoutRules{})
	if err != nil {
		t.Fatalf("GenerateBootstrap() error = %v", err)
	}

	if len(resources) == 0 {
		t.Error("expected at least one resource")
	}
}

func TestGenerateFluxOperatorBootstrapNoSourceURL(t *testing.T) {
	bg := fluxstack.NewBootstrapGenerator()

	config := &stack.BootstrapConfig{
		Enabled:     true,
		FluxMode:    "flux-operator",
		FluxVersion: "v2.4.0",
		Registry:    "ghcr.io/fluxcd",
		// No SourceURL
	}

	rootNode := &stack.Node{Name: "test-cluster"}

	resources, err := bg.GenerateBootstrap(config, rootNode, layout.LayoutRules{})
	if err != nil {
		t.Fatalf("GenerateBootstrap() error = %v", err)
	}

	// Should still generate FluxInstance without Sync
	if len(resources) == 0 {
		t.Error("expected at least one resource")
	}
}

func TestGenerateBootstrapDefaultMode(t *testing.T) {
	bg := fluxstack.NewBootstrapGenerator()

	// Empty FluxMode should default to flux-operator
	config := &stack.BootstrapConfig{
		Enabled:     true,
		FluxVersion: "v2.4.0",
		Registry:    "ghcr.io/fluxcd",
		SourceURL:   "oci://registry.example.com/flux-system",
		SourceRef:   "latest",
	}

	rootNode := &stack.Node{Name: "test-cluster"}

	resources, err := bg.GenerateBootstrap(config, rootNode, layout.LayoutRules{})
	if err != nil {
		t.Fatalf("GenerateBootstrap() error = %v", err)
	}

	// flux-operator mode emits the install bundle + FluxInstance.
	if len(resources) == 0 {
		t.Fatal("expected at least one resource")
	}
	_ = findFluxInstance(t, resources)
}

func TestFluxOperatorSourceKindGitRepository(t *testing.T) {
	bg := fluxstack.NewBootstrapGenerator()

	config := &stack.BootstrapConfig{
		Enabled:     true,
		FluxMode:    "flux-operator",
		FluxVersion: "v2.4.0",
		Registry:    "ghcr.io/fluxcd",
		SourceKind:  "GitRepository",
		SourceURL:   "https://github.com/example/fleet.git",
		SourceRef:   "main",
	}

	rootNode := &stack.Node{Name: "production"}

	resources, err := bg.GenerateBootstrap(config, rootNode, layout.LayoutRules{})
	if err != nil {
		t.Fatalf("GenerateBootstrap() error = %v", err)
	}

	fi := findFluxInstance(t, resources)

	if fi.Spec.Sync == nil {
		t.Fatal("expected Sync to be set")
	}
	if fi.Spec.Sync.Kind != "GitRepository" {
		t.Errorf("Sync.Kind = %q, want %q", fi.Spec.Sync.Kind, "GitRepository")
	}
	if fi.Spec.Sync.URL != "https://github.com/example/fleet.git" {
		t.Errorf("Sync.URL = %q, want %q", fi.Spec.Sync.URL, "https://github.com/example/fleet.git")
	}
	// flux-operator renders a Git sync ref as ref.name, a full reference.
	if fi.Spec.Sync.Ref != "refs/heads/main" {
		t.Errorf("Sync.Ref = %q, want %q", fi.Spec.Sync.Ref, "refs/heads/main")
	}
}

func TestFluxOperatorSourceKindOCIDefault(t *testing.T) {
	bg := fluxstack.NewBootstrapGenerator()

	// SourceKind empty should default to OCIRepository
	config := &stack.BootstrapConfig{
		Enabled:     true,
		FluxMode:    "flux-operator",
		FluxVersion: "v2.4.0",
		Registry:    "ghcr.io/fluxcd",
		SourceURL:   "oci://registry.example.com/flux-system",
		SourceRef:   "latest",
	}

	rootNode := &stack.Node{Name: "staging"}

	resources, err := bg.GenerateBootstrap(config, rootNode, layout.LayoutRules{})
	if err != nil {
		t.Fatalf("GenerateBootstrap() error = %v", err)
	}
	kuretest.AssertValid(t, resources...)

	fi := findFluxInstance(t, resources)

	if fi.Spec.Sync == nil {
		t.Fatal("expected Sync to be set")
	}
	if fi.Spec.Sync.Kind != "OCIRepository" {
		t.Errorf("Sync.Kind = %q, want %q", fi.Spec.Sync.Kind, "OCIRepository")
	}
}

func TestFluxOperatorSourceKindExplicitOCI(t *testing.T) {
	bg := fluxstack.NewBootstrapGenerator()

	config := &stack.BootstrapConfig{
		Enabled:     true,
		FluxMode:    "flux-operator",
		FluxVersion: "v2.4.0",
		Registry:    "ghcr.io/fluxcd",
		SourceKind:  "OCIRepository",
		SourceURL:   "oci://registry.example.com/flux-system",
		SourceRef:   "v1.0.0",
	}

	rootNode := &stack.Node{Name: "prod"}

	resources, err := bg.GenerateBootstrap(config, rootNode, layout.LayoutRules{})
	if err != nil {
		t.Fatalf("GenerateBootstrap() error = %v", err)
	}

	fi := findFluxInstance(t, resources)

	if fi.Spec.Sync.Kind != "OCIRepository" {
		t.Errorf("Sync.Kind = %q, want %q", fi.Spec.Sync.Kind, "OCIRepository")
	}
}

func TestGotkSourceKindGitRepository(t *testing.T) {
	bg := fluxstack.NewBootstrapGenerator()

	config := &stack.BootstrapConfig{
		Enabled:    true,
		FluxMode:   "gotk",
		SourceKind: "GitRepository",
		SourceURL:  "https://github.com/example/fleet.git",
		SourceRef:  "main",
	}

	rootNode := &stack.Node{Name: "cluster"}

	// the whole gotk output: the install bundle, the GitRepository the
	// SourceKind selects, and the bootstrap Kustomization
	resources, err := bg.GenerateBootstrap(config, rootNode, layout.LayoutRules{})
	if err != nil {
		t.Fatalf("GenerateBootstrap() error = %v", err)
	}
	kuretest.AssertValid(t, resources...)
}

func TestGotkSourceKindOCIDefault(t *testing.T) {
	bg := fluxstack.NewBootstrapGenerator()

	config := &stack.BootstrapConfig{
		Enabled:   true,
		FluxMode:  "gotk",
		SourceURL: "oci://registry.example.com/flux-system",
		SourceRef: "latest",
	}

	rootNode := &stack.Node{Name: "cluster"}

	// The source generation defaults to OCIRepository when SourceKind is empty.
	resources, err := bg.GenerateBootstrap(config, rootNode, layout.LayoutRules{})
	if err != nil {
		t.Fatalf("GenerateBootstrap() error = %v", err)
	}
	assertOCISource(t, resources)
}

func TestV1alpha1BootstrapConfigSourceKind(t *testing.T) {
	// Verify the SourceKind field exists and round-trips in the runtime config
	config := &stack.BootstrapConfig{
		Enabled:    true,
		FluxMode:   "flux-operator",
		SourceKind: "GitRepository",
		SourceURL:  "https://github.com/example/fleet.git",
		SourceRef:  "main",
	}

	if config.SourceKind != "GitRepository" {
		t.Errorf("SourceKind = %q, want %q", config.SourceKind, "GitRepository")
	}

	// Verify OCIRepository
	config.SourceKind = "OCIRepository"
	if config.SourceKind != "OCIRepository" {
		t.Errorf("SourceKind = %q, want %q", config.SourceKind, "OCIRepository")
	}

	// Verify empty (backward compat)
	config.SourceKind = ""
	if config.SourceKind != "" {
		t.Errorf("SourceKind = %q, want empty", config.SourceKind)
	}
}

func TestGotkGitRepositorySourceGeneration(t *testing.T) {
	bg := fluxstack.NewBootstrapGenerator()

	// Flux-operator with GitRepository SourceKind should produce FluxInstance with Git sync
	config := &stack.BootstrapConfig{
		Enabled:     true,
		FluxMode:    "flux-operator",
		FluxVersion: "v2.4.0",
		Registry:    "ghcr.io/fluxcd",
		SourceKind:  "GitRepository",
		SourceURL:   "https://github.com/org/fleet.git",
		SourceRef:   "main",
	}

	rootNode := &stack.Node{Name: "test"}

	resources, err := bg.GenerateBootstrap(config, rootNode, layout.LayoutRules{})
	if err != nil {
		t.Fatalf("GenerateBootstrap() error = %v", err)
	}

	fi := findFluxInstance(t, resources)
	if fi.Spec.Sync == nil {
		t.Fatal("Sync should be set")
	}
	if fi.Spec.Sync.Kind != "GitRepository" {
		t.Errorf("Sync.Kind = %q, want GitRepository", fi.Spec.Sync.Kind)
	}
	if fi.Spec.Sync.Path != "./test" {
		t.Errorf("Sync.Path = %q, want ./test", fi.Spec.Sync.Path)
	}
}

// TestGotkBootstrapKustomizationReferencesTheEmittedSource pins the fix for a
// dangling reference: the bootstrap Kustomization's sourceRef.name used to be
// the hardcoded "flux-system" while the source object it points at is named
// after the root node, so a named root node produced a Kustomization
// referencing a source that was never emitted. Both names now come from the
// same derivation.
func TestGotkBootstrapKustomizationReferencesTheEmittedSource(t *testing.T) {
	bg := fluxstack.NewBootstrapGenerator()
	config := &stack.BootstrapConfig{
		Enabled:    true,
		FluxMode:   "gotk",
		SourceKind: "GitRepository",
		SourceURL:  "https://github.com/org/fleet.git",
		SourceRef:  "main",
	}

	for name, rootNode := range map[string]*stack.Node{
		"named root node":   {Name: "prod"},
		"unnamed root node": {},
	} {
		t.Run(name, func(t *testing.T) {
			resources, err := bg.GenerateBootstrap(config, rootNode, layout.LayoutRules{})
			if err != nil {
				t.Fatalf("GenerateBootstrap() error = %v", err)
			}
			kuretest.AssertValid(t, resources...)

			var kust *kustv1.Kustomization
			var source *sourcev1.GitRepository
			for _, obj := range resources {
				switch o := obj.(type) {
				case *kustv1.Kustomization:
					kust = o
				case *sourcev1.GitRepository:
					source = o
				}
			}
			if kust == nil {
				t.Fatal("no bootstrap Kustomization emitted")
			}
			if source == nil {
				t.Fatal("no GitRepository emitted")
			}
			if kust.Spec.SourceRef.Name != source.Name {
				t.Errorf("sourceRef.name = %q but the emitted source is named %q — dangling reference",
					kust.Spec.SourceRef.Name, source.Name)
			}
			if kust.Spec.SourceRef.Kind != "GitRepository" {
				t.Errorf("sourceRef.kind = %q, want GitRepository", kust.Spec.SourceRef.Kind)
			}
		})
	}
}

// TestGotkBootstrapKustomizationPruneIsAnInput pins the tri-state pass-through
// on the bootstrap Kustomization: it used to hardcode prune: true.
func TestGotkBootstrapKustomizationPruneIsAnInput(t *testing.T) {
	prune := true
	for name, tc := range map[string]struct {
		prune *bool
		want  bool
	}{
		"unset means no garbage collection": {nil, false},
		"explicit true":                     {&prune, true},
	} {
		t.Run(name, func(t *testing.T) {
			bg := fluxstack.NewBootstrapGenerator()
			resources, err := bg.GenerateBootstrap(&stack.BootstrapConfig{
				Enabled:    true,
				FluxMode:   "gotk",
				SourceKind: "GitRepository",
				SourceURL:  "https://github.com/org/fleet.git",
				Prune:      tc.prune,
			}, &stack.Node{Name: "prod"}, layout.LayoutRules{})

			if err != nil {
				t.Fatalf("GenerateBootstrap() error = %v", err)
			}
			for _, obj := range resources {
				if kust, ok := obj.(*kustv1.Kustomization); ok {
					if kust.Spec.Prune != tc.want {
						t.Errorf("prune = %v, want %v", kust.Spec.Prune, tc.want)
					}
					return
				}
			}
			t.Fatal("no bootstrap Kustomization emitted")
		})
	}
}

func TestGenerateFluxInstanceNilConfig(t *testing.T) {
	bg := fluxstack.NewBootstrapGenerator()

	fi, err := bg.GenerateFluxInstance(nil, nil, layout.LayoutRules{})
	if err != nil {
		t.Errorf("GenerateFluxInstance(nil, nil) error = %v, want nil", err)
	}
	if fi != nil {
		t.Errorf("GenerateFluxInstance(nil, nil) = %v, want nil", fi)
	}
}

func TestGenerateFluxInstanceDistribution(t *testing.T) {
	bg := fluxstack.NewBootstrapGenerator()

	config := &stack.BootstrapConfig{
		Enabled:     true,
		FluxVersion: "v2.4.0",
		Registry:    "registry.example.com",
	}

	fi, err := bg.GenerateFluxInstance(config, nil, layout.LayoutRules{})
	if err != nil {
		t.Fatalf("GenerateFluxInstance() error = %v", err)
	}
	if fi == nil {
		t.Fatal("expected non-nil FluxInstance")
	}

	if fi.Spec.Distribution.Version != "v2.4.0" {
		t.Errorf("Distribution.Version = %q, want %q", fi.Spec.Distribution.Version, "v2.4.0")
	}
	if fi.Spec.Distribution.Registry != "registry.example.com" {
		t.Errorf("Distribution.Registry = %q, want %q", fi.Spec.Distribution.Registry, "registry.example.com")
	}
}

func TestGenerateFluxInstanceSyncFromSourceURL(t *testing.T) {
	bg := fluxstack.NewBootstrapGenerator()

	config := &stack.BootstrapConfig{
		Enabled:     true,
		FluxVersion: "v2.4.0",
		Registry:    "ghcr.io/fluxcd",
		SourceURL:   "https://github.com/example/fleet.git",
		SourceRef:   "main",
		SourceKind:  "GitRepository",
	}
	rootNode := &stack.Node{Name: "production"}

	fi, err := bg.GenerateFluxInstance(config, rootNode, layout.LayoutRules{})
	if err != nil {
		t.Fatalf("GenerateFluxInstance() error = %v", err)
	}
	if fi == nil {
		t.Fatal("expected non-nil FluxInstance")
	}

	if fi.Spec.Sync == nil {
		t.Fatal("expected Sync to be set when SourceURL is non-empty")
	}
	if fi.Spec.Sync.Kind != "GitRepository" {
		t.Errorf("Sync.Kind = %q, want %q", fi.Spec.Sync.Kind, "GitRepository")
	}
	if fi.Spec.Sync.URL != "https://github.com/example/fleet.git" {
		t.Errorf("Sync.URL = %q, want %q", fi.Spec.Sync.URL, "https://github.com/example/fleet.git")
	}
	if fi.Spec.Sync.Ref != "refs/heads/main" {
		t.Errorf("Sync.Ref = %q, want %q", fi.Spec.Sync.Ref, "refs/heads/main")
	}
	if fi.Spec.Sync.Path != "./production" {
		t.Errorf("Sync.Path = %q, want %q", fi.Spec.Sync.Path, "./production")
	}
}

// TestGenerateFluxInstanceSyncName pins the SyncName pass-through to
// spec.sync.name. Without it the operator names the sync source and
// Kustomization after the FluxInstance's namespace, which leaves any
// reference to a differently named source dangling.
func TestGenerateFluxInstanceSyncName(t *testing.T) {
	for name, tc := range map[string]struct {
		syncName  string
		sourceURL string
		wantSync  bool
		wantName  string
	}{
		"set with a source":    {syncName: "stack-src", sourceURL: "oci://registry.example.com/fleet", wantSync: true, wantName: "stack-src"},
		"unset keeps default":  {sourceURL: "oci://registry.example.com/fleet", wantSync: true, wantName: ""},
		"set without a source": {syncName: "stack-src", wantSync: false},
	} {
		t.Run(name, func(t *testing.T) {
			bg := fluxstack.NewBootstrapGenerator()
			fi, err := bg.GenerateFluxInstance(&stack.BootstrapConfig{
				Enabled:     true,
				FluxVersion: "v2.4.0",
				Registry:    "ghcr.io/fluxcd",
				SourceURL:   tc.sourceURL,
				SyncName:    tc.syncName,
			}, &stack.Node{Name: "production"}, layout.LayoutRules{})

			if err != nil {
				t.Fatalf("GenerateFluxInstance() error = %v", err)
			}
			if fi == nil {
				t.Fatal("expected non-nil FluxInstance")
			}
			if !tc.wantSync {
				if fi.Spec.Sync != nil {
					t.Errorf("expected no Sync without SourceURL, got %+v", fi.Spec.Sync)
				}
				return
			}
			if fi.Spec.Sync == nil {
				t.Fatal("expected Sync to be set when SourceURL is non-empty")
			}
			if fi.Spec.Sync.Name != tc.wantName {
				t.Errorf("Sync.Name = %q, want %q", fi.Spec.Sync.Name, tc.wantName)
			}
		})
	}
}

// TestFluxOperatorBootstrapCarriesSyncName covers the entry point callers use:
// flux-operator GenerateBootstrap must carry SyncName into the FluxInstance it
// emits alongside the operator install bundle.
func TestFluxOperatorBootstrapCarriesSyncName(t *testing.T) {
	bg := fluxstack.NewBootstrapGenerator()
	resources, err := bg.GenerateBootstrap(&stack.BootstrapConfig{
		Enabled:     true,
		FluxMode:    "flux-operator",
		FluxVersion: "v2.4.0",
		Registry:    "ghcr.io/fluxcd",
		SourceURL:   "oci://registry.example.com/fleet",
		SourceRef:   "latest",
		SyncName:    "stack",
	}, &stack.Node{Name: "production"}, layout.LayoutRules{})

	if err != nil {
		t.Fatalf("GenerateBootstrap() error = %v", err)
	}
	fi := findFluxInstance(t, resources)
	if fi.Spec.Sync == nil {
		t.Fatal("expected Sync to be set when SourceURL is non-empty")
	}
	if fi.Spec.Sync.Name != "stack" {
		t.Errorf("Sync.Name = %q, want %q", fi.Spec.Sync.Name, "stack")
	}
}

// TestGenerateBootstrapGotkSyncName pins SyncName in gotk mode
// (go-kure/kure#1089). With a SourceURL it names the source and the bootstrap
// Kustomization, whose sourceRef follows, ahead of the root node's name and
// BootstrapName; unset, those two still name them. Without a SourceURL it
// changes nothing, as in flux-operator mode, where no sync is emitted then:
// the oracle is the generator's own output with SyncName unset. Every call
// builds from the vendored GotkVersion bundle, so none touches the network.
func TestGenerateBootstrapGotkSyncName(t *testing.T) {
	t.Parallel()
	generate := func(t *testing.T, kind, url, syncName string) []client.Object {
		t.Helper()
		bg := fluxstack.NewBootstrapGenerator()
		bg.BootstrapName = "bootstrap"
		resources, err := bg.GenerateBootstrap(&stack.BootstrapConfig{
			Enabled:     true,
			FluxMode:    fluxstack.ModeGotk,
			FluxVersion: fluxstack.GotkVersion,
			SourceKind:  kind,
			SourceURL:   url,
			SourceRef:   "main",
			SyncName:    syncName,
		}, &stack.Node{Name: "prod"}, layout.LayoutRules{})
		if err != nil {
			t.Fatalf("GenerateBootstrap(syncName=%q): %v", syncName, err)
		}
		return resources
	}
	// names reports the root the output carries: "Kind name" of the source,
	// the Kustomization's name and its sourceRef.
	names := func(t *testing.T, objs []client.Object) (source, kust, ref string) {
		t.Helper()
		for _, obj := range objs {
			switch o := obj.(type) {
			case *sourcev1.GitRepository:
				source = "GitRepository " + o.Name
			case *sourcev1.OCIRepository:
				source = "OCIRepository " + o.Name
			case *kustv1.Kustomization:
				kust, ref = o.Name, o.Spec.SourceRef.Kind+" "+o.Spec.SourceRef.Name
			}
		}
		return source, kust, ref
	}

	for _, tc := range []struct {
		name, kind, url, syncName     string
		wantSource, wantKust, wantRef string
	}{
		{"git, SyncName set", "GitRepository", "https://git.example.com/fleet.git", "fleet",
			"GitRepository fleet", "fleet", "GitRepository fleet"},
		{"oci, SyncName set", "OCIRepository", "oci://registry.example.com/fleet", "fleet",
			"OCIRepository fleet", "fleet", "OCIRepository fleet"},
		{"git, SyncName unset", "GitRepository", "https://git.example.com/fleet.git", "",
			"GitRepository prod", "bootstrap", "GitRepository prod"},
		{"oci, SyncName unset", "OCIRepository", "oci://registry.example.com/fleet", "",
			"OCIRepository prod", "bootstrap", "OCIRepository prod"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source, kust, ref := names(t, generate(t, tc.kind, tc.url, tc.syncName))
			if source != tc.wantSource || kust != tc.wantKust || ref != tc.wantRef {
				t.Errorf("source %q, Kustomization %q, sourceRef %q; want %q, %q, %q",
					source, kust, ref, tc.wantSource, tc.wantKust, tc.wantRef)
			}
		})
	}

	t.Run("no SourceURL", func(t *testing.T) {
		without, with := generate(t, "", "", ""), generate(t, "", "", "fleet")
		if !reflect.DeepEqual(without, with) {
			t.Errorf("gotk output without a SourceURL changed when SyncName was set: %d resources without, %d with", len(without), len(with))
		}
	})

	// The name checked as an object name is the one that names the source:
	// the root's, unless SyncName set with a SourceURL names it instead. Then
	// SyncName is checked as a Flux Kustomization name, since it names the
	// Kustomization too, and the root as a directory alone, as flux-operator
	// mode checks it.
	t.Run("name checks", func(t *testing.T) {
		const url = "oci://registry.example.com/fleet"
		for _, tc := range []struct {
			name, root, url, syncName string
			wantErr                   bool
		}{
			{"SyncName names the source, root not an object name", "Prod", url, "fleet", false},
			{"SyncName unset, root not an object name", "Prod", url, "", true},
			{"no SourceURL, root not an object name", "Prod", "", "fleet", true},
			{"SyncName with upper case", "prod", url, "Fleet", true},
			{"SyncName with underscore", "prod", url, "fleet_src", true},
			{"SyncName at the Kustomization limit", "prod", url, strings.Repeat("a", 63), false},
			{"SyncName over the Kustomization limit", "prod", url, strings.Repeat("a", 64), true},
			{"invalid SyncName without SourceURL is unused", "prod", "", "Fleet", false},
		} {
			t.Run(tc.name, func(t *testing.T) {
				_, err := fluxstack.NewBootstrapGenerator().GenerateBootstrap(&stack.BootstrapConfig{
					Enabled:     true,
					FluxMode:    fluxstack.ModeGotk,
					FluxVersion: fluxstack.GotkVersion,
					SourceURL:   tc.url,
					SyncName:    tc.syncName,
				}, &stack.Node{Name: tc.root}, layout.LayoutRules{})
				if (err != nil) != tc.wantErr {
					t.Errorf("GenerateBootstrap(root %q, SyncName %q, SourceURL %q) error = %v, want error %v",
						tc.root, tc.syncName, tc.url, err, tc.wantErr)
				}
			})
		}
	})
}

func TestGenerateFluxInstanceNoSyncWhenNoSourceURL(t *testing.T) {
	bg := fluxstack.NewBootstrapGenerator()

	config := &stack.BootstrapConfig{
		Enabled:     true,
		FluxVersion: "v2.4.0",
		Registry:    "ghcr.io/fluxcd",
		// No SourceURL
	}

	fi, err := bg.GenerateFluxInstance(config, nil, layout.LayoutRules{})
	if err != nil {
		t.Fatalf("GenerateFluxInstance() error = %v", err)
	}
	if fi == nil {
		t.Fatal("expected non-nil FluxInstance")
	}

	if fi.Spec.Sync != nil {
		t.Errorf("expected Sync to be nil when SourceURL is empty, got %+v", fi.Spec.Sync)
	}
}

// TestGenerateGotkComponents_FieldBranches exercises the optional field branches
// in generateGotkComponents (FluxVersion, Registry, ImagePullSecret, Components).
// These are exercised via GenerateBootstrap with gotk mode so coverage flows
// through the real implementation path.
func TestGenerateGotkComponents_FieldBranches(t *testing.T) {
	bg := fluxstack.NewBootstrapGenerator()

	config := &stack.BootstrapConfig{
		Enabled:         true,
		FluxMode:        "gotk",
		FluxVersion:     fluxstack.GotkVersion,
		Registry:        "ghcr.io/fluxcd",
		ImagePullSecret: "my-pull-secret",
		Components:      []string{"source-controller", "kustomize-controller"},
		SourceURL:       "oci://registry.example.com/fleet",
		SourceRef:       "v1.0.0",
	}
	rootNode := &stack.Node{Name: "test"}

	// The pinned version builds from the vendored bundle, so this runs offline
	// and must succeed.
	resources, err := bg.GenerateBootstrap(config, rootNode, layout.LayoutRules{})
	if err != nil {
		t.Fatalf("GenerateBootstrap() error = %v", err)
	}
	assertOCISource(t, resources)
}

// TestGenerateFluxSystemKustomization_OCISourceKind exercises the OCIRepository
// branch in generateFluxSystemKustomization. We reach it via the gotk bootstrap
// path with SourceKind set to "OCIRepository".
func TestGenerateFluxSystemKustomization_OCISourceKind(t *testing.T) {
	bg := fluxstack.NewBootstrapGenerator()

	config := &stack.BootstrapConfig{
		Enabled:    true,
		FluxMode:   "gotk",
		SourceKind: "OCIRepository",
		SourceURL:  "oci://registry.example.com/flux-system",
		SourceRef:  "latest",
	}
	rootNode := &stack.Node{Name: "cluster"}

	// We call generateBootstrap which internally calls generateGotkBootstrap →
	// generateFluxSystemKustomization with OCIRepository as sourceKind.
	resources, err := bg.GenerateBootstrap(config, rootNode, layout.LayoutRules{})
	if err != nil {
		t.Fatalf("GenerateBootstrap() error = %v", err)
	}
	assertOCISource(t, resources)
}

// TestGenerateFluxInstance_ComponentsBranch covers the Components field branch
// in generateFluxInstance via GenerateFluxInstance.
func TestGenerateFluxInstance_ComponentsBranch(t *testing.T) {
	bg := fluxstack.NewBootstrapGenerator()

	config := &stack.BootstrapConfig{
		Enabled:     true,
		FluxVersion: "v2.4.0",
		Registry:    "ghcr.io/fluxcd",
		Components:  []string{"source-controller", "kustomize-controller"},
	}

	fi, err := bg.GenerateFluxInstance(config, nil, layout.LayoutRules{})
	if err != nil {
		t.Fatalf("GenerateFluxInstance() error = %v", err)
	}
	if fi == nil {
		t.Fatal("expected non-nil FluxInstance")
	}
	if len(fi.Spec.Components) != 2 {
		t.Errorf("expected 2 components, got %d: %v", len(fi.Spec.Components), fi.Spec.Components)
	}
}

// TestFluxOperatorInstallObjects verifies the vendored install.yaml parses
// into the expected resource inventory. If the manifest is bumped to a
// newer flux-operator release the counts may shift and this test should
// be updated deliberately.
func TestFluxOperatorInstallObjects(t *testing.T) {
	objs, err := fluxstack.FluxOperatorInstallObjects()
	if err != nil {
		t.Fatalf("FluxOperatorInstallObjects() error = %v", err)
	}

	// TestVendoredPinsMatchGoMod checks the value against go.mod.
	if fluxstack.FluxOperatorVersion == "" {
		t.Error("FluxOperatorVersion must not be empty")
	}

	counts := map[string]int{}
	for _, obj := range objs {
		kind := obj.GetObjectKind().GroupVersionKind().Kind
		counts[kind]++
	}

	// Inventory from upstream install.yaml at FluxOperatorVersion.
	// Update deliberately if the vendored manifest is refreshed.
	wantCounts := map[string]int{
		"Namespace":                1,
		"CustomResourceDefinition": 4, // FluxInstance, FluxReport, ResourceSet, ResourceSetInputProvider
		"ServiceAccount":           1,
		"ClusterRole":              4,
		"ClusterRoleBinding":       1,
		"Service":                  1,
		"Deployment":               1,
	}
	for kind, want := range wantCounts {
		if got := counts[kind]; got != want {
			t.Errorf("install bundle kind %q: got %d, want %d (all kinds: %v)", kind, got, want, counts)
		}
	}
	// A refreshed bundle can add a kind (a new Role, a webhook configuration)
	// while keeping every expected one. Renovate re-vendors the bundle
	// unattended, so an unlisted kind must fail here and put a human in front of
	// the new resource instead of shipping it silently.
	for kind, got := range counts {
		if _, ok := wantCounts[kind]; !ok {
			t.Errorf("install bundle has unexpected kind %q (%d): review it, then add it to wantCounts (all kinds: %v)", kind, got, counts)
		}
	}
}

// TestFluxOperatorBootstrapIncludesInstallBundle asserts the install
// bundle is emitted before the FluxInstance so a single apply of the
// result is enough to stand up flux-operator from scratch.
func TestFluxOperatorBootstrapIncludesInstallBundle(t *testing.T) {
	bg := fluxstack.NewBootstrapGenerator()

	config := &stack.BootstrapConfig{
		Enabled:     true,
		FluxMode:    "flux-operator",
		FluxVersion: "v2.4.0",
		Registry:    "ghcr.io/fluxcd",
	}
	rootNode := &stack.Node{Name: "test"}

	resources, err := bg.GenerateBootstrap(config, rootNode, layout.LayoutRules{})
	if err != nil {
		t.Fatalf("GenerateBootstrap() error = %v", err)
	}

	// Expect install bundle objects (> 1) plus the FluxInstance.
	if len(resources) < 2 {
		t.Fatalf("expected install bundle + FluxInstance, got %d resources", len(resources))
	}

	// FluxInstance must be the last object so it's applied after the CRDs
	// and controller are in place.
	last := resources[len(resources)-1]
	if _, ok := last.(*fluxv1.FluxInstance); !ok {
		t.Errorf("last resource: got %T, want *fluxv1.FluxInstance", last)
	}

	// Find the install-bundle marker resources to be sure they were prepended.
	kinds := map[string]bool{}
	for _, obj := range resources {
		kinds[obj.GetObjectKind().GroupVersionKind().Kind] = true
	}
	mustHave := []string{"Namespace", "CustomResourceDefinition", "ClusterRole", "ClusterRoleBinding", "ServiceAccount", "Deployment"}
	for _, k := range mustHave {
		if !kinds[k] {
			t.Errorf("missing expected install-bundle kind %q (have: %v)", k, kinds)
		}
	}
}

// TestGotkBootstrapSourceRefMatchesTheEmittedSourceKind pins that the bootstrap
// Kustomization's sourceRef.Kind names the kind of the object bootstrap actually
// emits, for every SourceKind value including the ones nobody thought about.
//
// The assertion deliberately reads the emitted object's own Go type instead of
// restating an expected kind per case: a table that hardcoded "GitRepository"
// here would encode the same assumption the defect made.
func TestGotkBootstrapSourceRefMatchesTheEmittedSourceKind(t *testing.T) {
	for name, sourceKind := range map[string]string{
		"named GitRepository": "GitRepository",
		"named OCIRepository": "OCIRepository",
		"unnamed":             "",
		"unrecognised":        "Bucket",
	} {
		t.Run(name, func(t *testing.T) {
			bg := fluxstack.NewBootstrapGenerator()
			resources, err := bg.GenerateBootstrap(&stack.BootstrapConfig{
				Enabled:    true,
				FluxMode:   "gotk",
				SourceKind: sourceKind,
				SourceURL:  "https://example.test/fleet.git",
			}, &stack.Node{Name: "prod"}, layout.LayoutRules{})

			if err != nil {
				t.Fatalf("GenerateBootstrap: %v", err)
			}

			var refKind, emittedKind string
			for _, obj := range resources {
				switch o := obj.(type) {
				case *kustv1.Kustomization:
					refKind = o.Spec.SourceRef.Kind
				case *sourcev1.GitRepository:
					emittedKind = "GitRepository"
				case *sourcev1.OCIRepository:
					emittedKind = "OCIRepository"
				}
			}
			if emittedKind == "" {
				t.Fatal("bootstrap emitted no source object")
			}
			if refKind != emittedKind {
				t.Errorf("sourceRef.Kind = %q but the emitted source is a %s — dangling reference",
					refKind, emittedKind)
			}
		})
	}
}

// TestGotkBootstrapAcceptsANilRootNode pins that bootstrap does not panic when
// called without a root node.
//
// GenerateBootstrap's signature accepts a *stack.Node and every other consumer
// of it tests for nil, so nil is a reachable input rather than a contract
// violation — but the flux-system Kustomization dereferenced it unconditionally
// to build spec.path, so a nil rootNode crashed the caller instead of producing
// a manifest.
func TestGotkBootstrapAcceptsANilRootNode(t *testing.T) {
	bg := fluxstack.NewBootstrapGenerator()
	resources, err := bg.GenerateBootstrap(&stack.BootstrapConfig{
		Enabled:  true,
		FluxMode: "gotk",
	}, nil, layout.LayoutRules{})

	if err != nil {
		t.Fatalf("GenerateBootstrap: %v", err)
	}

	var kust *kustv1.Kustomization
	for _, obj := range resources {
		if k, ok := obj.(*kustv1.Kustomization); ok {
			kust = k
			break
		}
	}
	if kust == nil {
		t.Fatal("bootstrap emitted no Kustomization")
	}
	if got, want := kust.Spec.Path, "."; got != want {
		t.Errorf("spec.path = %q, want %q (the root of the source) — a nameless root must not add a path segment", got, want)
	}
	if got, want := kust.Spec.SourceRef.Name, fluxstack.DefaultSourceName; got != want {
		t.Errorf("sourceRef.name = %q, want DefaultSourceName (%q)", got, want)
	}
}

// TestGenerateGotkComponents_NamespaceFollowsDefaultNamespace asserts over the
// whole gotk bundle that every namespaced object lands in DefaultNamespace.
//
// The case that matters is the override. At the default value all three
// producers agree — the components because install.MakeDefaultOptions already
// says "flux-system", the Kustomization and the source because they read
// DefaultNamespace — so a single-value test cannot tell a fix from the bug it
// fixes. Only a value differing from the upstream default separates them:
// before the fix this bundle split 15 objects into flux-system against 1 in the
// configured namespace.
//
// The assertion covers the whole bundle rather than the objects a test already
// knows to look for, because the components are precisely the ones that used to
// be wrong and they are the bulk of the bundle.
func TestGenerateGotkComponents_NamespaceFollowsDefaultNamespace(t *testing.T) {
	for _, tc := range []struct {
		name string
		ns   string
	}{
		{name: "upstream default", ns: fluxstack.DefaultNamespace},
		{name: "override", ns: "custom-flux"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bg := fluxstack.NewBootstrapGenerator()
			bg.DefaultNamespace = tc.ns

			objects, err := bg.GenerateBootstrap(
				&stack.BootstrapConfig{Enabled: true, FluxMode: "gotk"},
				&stack.Node{Name: "test"}, layout.LayoutRules{})

			if err != nil {
				t.Fatalf("GenerateBootstrap: %v", err)
			}

			// A bundle that generated nothing would satisfy the "no stray
			// namespace" check vacuously, so require the namespaced objects to
			// actually be present. The components alone account for well over ten.
			var placed int
			for _, obj := range objects {
				got := obj.GetNamespace()
				if got == "" {
					continue // cluster-scoped: CRDs, ClusterRoles, the Namespace itself
				}
				if got != tc.ns {
					t.Errorf("%s/%s is in namespace %q, want %q",
						obj.GetObjectKind().GroupVersionKind().Kind, obj.GetName(), got, tc.ns)
				}
				placed++
			}
			if placed < 10 {
				t.Errorf("only %d namespaced objects in a %d-object bundle; too few to prove anything",
					placed, len(objects))
			}
		})
	}
}
