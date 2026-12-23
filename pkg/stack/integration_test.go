package stack_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/go-kure/kure/pkg/stack"
	_ "github.com/go-kure/kure/pkg/stack/argocd"
	"github.com/go-kure/kure/pkg/stack/fluxcd"
	"github.com/go-kure/kure/pkg/stack/layout"
)

// kindsAndNames names each object as Kind/name, in order.
func kindsAndNames(objects []client.Object) []string {
	names := make([]string, 0, len(objects))
	for _, o := range objects {
		names = append(names, o.GetObjectKind().GroupVersionKind().Kind+"/"+o.GetName())
	}
	return names
}

// MockAppConfig implements ApplicationConfig for integration testing
type MockAppConfig struct {
	Name      string
	Namespace string
	Image     string
	Replicas  int
}

func (m *MockAppConfig) Generate(app *stack.Application) ([]*client.Object, error) {
	// Return empty resources for mock - real integration tests would use actual generators
	return []*client.Object{}, nil
}

// TestFullPipelineFlux tests the complete generation workflow with FluxCD:
// Cluster → Node → Bundle → Application → Manifests
func TestFullPipelineFlux(t *testing.T) {
	// Create a complete cluster structure using fluent builders
	appConfig := &MockAppConfig{
		Name:      "nginx",
		Namespace: "default",
		Image:     "nginx:latest",
		Replicas:  3,
	}

	sourceRef := &stack.SourceRef{
		Kind:      "GitRepository",
		Name:      "infrastructure",
		Namespace: "flux-system",
	}

	gitOpsConfig := &stack.GitOpsConfig{
		Type: "flux",
		Bootstrap: &stack.BootstrapConfig{
			Enabled:     true,
			FluxMode:    "gotk",
			FluxVersion: fluxcd.GotkVersion,
			SourceURL:   "oci://ghcr.io/example/manifests",
		},
	}

	// Build cluster hierarchy:
	// production-cluster
	//   └── infrastructure
	//       └── monitoring (bundle: prometheus)
	cluster, err := stack.NewClusterBuilder("production-cluster").
		WithGitOps(gitOpsConfig).
		WithNode("infrastructure").
		WithBundle("platform-services").
		WithApplication("nginx", appConfig).
		WithSourceRef(sourceRef).
		End().
		WithChild("monitoring").
		WithBundle("prometheus").
		WithApplication("prometheus", appConfig).
		WithSourceRef(sourceRef).
		End().
		End().
		Build()
	if err != nil {
		t.Fatalf("failed to build cluster: %v", err)
	}

	// Verify cluster structure
	if cluster.Name != "production-cluster" {
		t.Errorf("expected cluster name 'production-cluster', got %s", cluster.Name)
	}

	if cluster.GitOps == nil || cluster.GitOps.Type != "flux" {
		t.Error("expected flux GitOps configuration")
	}

	// Create Flux workflow
	workflow, err := stack.NewWorkflow("flux")
	if err != nil {
		t.Fatalf("failed to create flux workflow: %v", err)
	}

	// One set of rules for both calls: the paths in the resources are the
	// directories the layout is written to
	rules := layout.DefaultLayoutRules()
	rules.ClusterName = "production-cluster"

	// Generate resources from cluster
	resources, err := workflow.GenerateFromCluster(cluster, rules)
	if err != nil {
		t.Fatalf("GenerateFromCluster failed: %v", err)
	}

	// One Kustomization for each bundle
	want := []string{"Kustomization/platform-services", "Kustomization/prometheus"}
	if got := kindsAndNames(resources); !slices.Equal(got, want) {
		t.Errorf("resources = %v, want %v", got, want)
	}

	// Test CreateLayoutWithResources
	layoutResult, err := workflow.CreateLayoutWithResources(cluster, rules)
	if err != nil {
		t.Fatalf("CreateLayoutWithResources failed: %v", err)
	}

	manifestLayout, ok := layoutResult.(*layout.ManifestLayout)
	if !ok {
		t.Fatal("expected *layout.ManifestLayout result")
	}

	if manifestLayout == nil {
		t.Fatal("manifest layout should not be nil")
	}

	// Test bootstrap generation
	bootstrapResources, err := workflow.GenerateBootstrap(cluster.GitOps.Bootstrap, cluster.Node, layout.LayoutRules{})
	if err != nil {
		t.Fatalf("GenerateBootstrap failed: %v", err)
	}

	if len(bootstrapResources) == 0 {
		t.Error("bootstrap generated no resources")
	}
}

// TestFullPipelineArgoCD tests the complete generation workflow with ArgoCD
func TestFullPipelineArgoCD(t *testing.T) {
	appConfig := &MockAppConfig{
		Name:      "web-app",
		Namespace: "default",
		Image:     "app:latest",
		Replicas:  2,
	}

	sourceRef := &stack.SourceRef{
		Kind:      "GitRepository",
		Name:      "app-repo",
		Namespace: "argocd",
	}

	gitOpsConfig := &stack.GitOpsConfig{
		Type: "argocd",
		Bootstrap: &stack.BootstrapConfig{
			Enabled:         true,
			ArgoCDVersion:   "v2.8.0",
			ArgoCDNamespace: "argocd",
		},
	}

	// Build cluster with ArgoCD configuration
	cluster, err := stack.NewClusterBuilder("staging-cluster").
		WithGitOps(gitOpsConfig).
		WithNode("applications").
		WithBundle("web-services").
		WithApplication("frontend", appConfig).
		WithApplication("backend", appConfig).
		WithSourceRef(sourceRef).
		End().
		End().
		Build()
	if err != nil {
		t.Fatalf("failed to build cluster: %v", err)
	}

	// Create ArgoCD workflow
	workflow, err := stack.NewWorkflow("argocd")
	if err != nil {
		t.Fatalf("failed to create argocd workflow: %v", err)
	}

	// One set of rules for both calls: the paths in the resources are the
	// directories the layout is written to
	rules := layout.DefaultLayoutRules()
	rules.ClusterName = "staging-cluster"

	// Generate resources from cluster
	resources, err := workflow.GenerateFromCluster(cluster, rules)
	if err != nil {
		t.Fatalf("GenerateFromCluster failed: %v", err)
	}

	want := []string{"Application/web-services"}
	if got := kindsAndNames(resources); !slices.Equal(got, want) {
		t.Errorf("resources = %v, want %v", got, want)
	}

	// Test CreateLayoutWithResources
	layoutResult, err := workflow.CreateLayoutWithResources(cluster, rules)
	if err != nil {
		t.Fatalf("CreateLayoutWithResources failed: %v", err)
	}

	if layoutResult == nil {
		t.Fatal("layout result should not be nil")
	}

	// ArgoCD bootstrap is refused until it is implemented
	_, err = workflow.GenerateBootstrap(cluster.GitOps.Bootstrap, cluster.Node, layout.LayoutRules{})
	if err == nil || err.Error() != "ArgoCD bootstrap is not yet implemented" {
		t.Errorf("GenerateBootstrap error = %v, want the not-implemented refusal", err)
	}
}

// TestLayoutGeneration tests directory structure creation with WriteManifest
func TestLayoutGeneration(t *testing.T) {
	// Create a temporary directory for output
	tempDir, err := os.MkdirTemp("", "kure-integration-test-*")
	if err != nil {
		t.Fatalf("failed to create temp directory: %v", err)
	}
	defer os.RemoveAll(tempDir)

	appConfig := &MockAppConfig{
		Name:      "app",
		Namespace: "default",
		Image:     "app:v1",
		Replicas:  1,
	}

	sourceRef := &stack.SourceRef{
		Kind:      "GitRepository",
		Name:      "repo",
		Namespace: "flux-system",
	}

	// Build cluster
	cluster, err := stack.NewClusterBuilder("test-cluster").
		WithGitOps(&stack.GitOpsConfig{Type: "flux"}).
		WithNode("apps").
		WithBundle("my-app").
		WithApplication("my-app", appConfig).
		WithSourceRef(sourceRef).
		End().
		End().
		Build()
	if err != nil {
		t.Fatalf("failed to build cluster: %v", err)
	}

	// Create workflow and generate layout
	workflow, err := stack.NewWorkflow("flux")
	if err != nil {
		t.Fatalf("failed to create workflow: %v", err)
	}

	rules := layout.DefaultLayoutRules()
	rules.ClusterName = "test-cluster"

	layoutResult, err := workflow.CreateLayoutWithResources(cluster, rules)
	if err != nil {
		t.Fatalf("CreateLayoutWithResources failed: %v", err)
	}

	manifestLayout, ok := layoutResult.(*layout.ManifestLayout)
	if !ok {
		t.Fatal("expected *layout.ManifestLayout result")
	}

	// Write manifest layout to disk
	cfg := layout.DefaultLayoutConfig()

	err = layout.WriteManifest(tempDir, cfg, manifestLayout)
	if err != nil {
		t.Fatalf("WriteManifest failed: %v", err)
	}

	// Verify directory structure was created
	clustersDir := filepath.Join(tempDir, "clusters")
	if _, err := os.Stat(clustersDir); os.IsNotExist(err) {
		t.Error("expected clusters directory to be created")
	}

	t.Logf("Successfully wrote manifest layout to %s", tempDir)

	// List created files for debugging
	err = filepath.Walk(tempDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		relPath, _ := filepath.Rel(tempDir, path)
		if info.IsDir() {
			t.Logf("  DIR: %s", relPath)
		} else {
			t.Logf("  FILE: %s", relPath)
		}
		return nil
	})
	if err != nil {
		t.Logf("Warning: failed to list files: %v", err)
	}
}

// TestMultiNodeClusterGeneration tests generation with multiple child nodes
func TestMultiNodeClusterGeneration(t *testing.T) {
	appConfig := &MockAppConfig{
		Name:      "service",
		Namespace: "default",
		Image:     "service:latest",
		Replicas:  2,
	}

	sourceRef := &stack.SourceRef{
		Kind:      "OCIRepository",
		Name:      "manifests",
		Namespace: "flux-system",
	}

	gitOpsConfig := &stack.GitOpsConfig{
		Type: "flux",
		Bootstrap: &stack.BootstrapConfig{
			Enabled:     true,
			FluxMode:    "flux-operator",
			FluxVersion: "v2.4.0",
			Registry:    "ghcr.io/fluxcd",
		},
	}

	// Build a cluster with multiple nodes at the same level
	// root
	//   └── infrastructure (bundle: cert-manager)
	cluster, err := stack.NewClusterBuilder("multi-env-cluster").
		WithGitOps(gitOpsConfig).
		WithNode("root").
		WithChild("infrastructure").
		WithBundle("cert-manager").
		WithApplication("cert-manager", appConfig).
		WithSourceRef(sourceRef).
		End().
		End().
		Build()
	if err != nil {
		t.Fatalf("failed to build cluster: %v", err)
	}

	// Verify multi-node structure
	if cluster.Node == nil {
		t.Fatal("expected root node")
	}

	if len(cluster.Node.Children) != 1 {
		t.Errorf("expected 1 child node, got %d", len(cluster.Node.Children))
	}

	// Test with flux workflow
	workflow, err := stack.NewWorkflow("flux")
	if err != nil {
		t.Fatalf("failed to create workflow: %v", err)
	}

	// One set of rules for both calls: the paths in the resources are the
	// directories the layout is written to
	rules := layout.DefaultLayoutRules()
	rules.ClusterName = "multi-env-cluster"

	resources, err := workflow.GenerateFromCluster(cluster, rules)
	if err != nil {
		t.Fatalf("GenerateFromCluster failed: %v", err)
	}

	want := []string{"Kustomization/cert-manager"}
	if got := kindsAndNames(resources); !slices.Equal(got, want) {
		t.Errorf("resources = %v, want %v", got, want)
	}

	// Test layout generation
	layoutResult, err := workflow.CreateLayoutWithResources(cluster, rules)
	if err != nil {
		t.Fatalf("CreateLayoutWithResources failed: %v", err)
	}

	manifestLayout, ok := layoutResult.(*layout.ManifestLayout)
	if !ok {
		t.Fatal("expected *layout.ManifestLayout result")
	}

	// Verify the layout nests the child node under the root node
	var nodes []string
	for _, child := range manifestLayout.Children {
		for _, grandchild := range child.Children {
			nodes = append(nodes, child.Name+"/"+grandchild.Name)
		}
	}
	if !slices.Contains(nodes, "root/infrastructure") {
		t.Errorf("layout nodes = %v, want root/infrastructure among them", nodes)
	}
}

// TestWorkflowSwitching tests switching between Flux and ArgoCD workflows
func TestWorkflowSwitching(t *testing.T) {
	appConfig := &MockAppConfig{
		Name:      "app",
		Namespace: "default",
		Image:     "app:latest",
		Replicas:  1,
	}

	sourceRef := &stack.SourceRef{
		Kind:      "GitRepository",
		Name:      "repo",
		Namespace: "flux-system",
	}

	// Create cluster without specific GitOps config
	cluster, err := stack.NewClusterBuilder("flexible-cluster").
		WithNode("apps").
		WithBundle("test-bundle").
		WithApplication("test-app", appConfig).
		WithSourceRef(sourceRef).
		End().
		End().
		Build()
	if err != nil {
		t.Fatalf("failed to build cluster: %v", err)
	}

	providers := []string{"flux", "argocd"}

	for _, provider := range providers {
		t.Run(provider, func(t *testing.T) {
			workflow, err := stack.NewWorkflow(provider)
			if err != nil {
				t.Fatalf("failed to create %s workflow: %v", provider, err)
			}

			// Set appropriate GitOps config
			switch provider {
			case "flux":
				cluster.GitOps = &stack.GitOpsConfig{
					Type: "flux",
					Bootstrap: &stack.BootstrapConfig{
						Enabled:  true,
						FluxMode: "gotk",
					},
				}
			case "argocd":
				cluster.GitOps = &stack.GitOpsConfig{
					Type: "argocd",
					Bootstrap: &stack.BootstrapConfig{
						Enabled:         true,
						ArgoCDNamespace: "argocd",
					},
				}
			}

			// One set of rules for both calls: the paths in the resources
			// are the directories the layout is written to
			rules := layout.DefaultLayoutRules()
			rules.ClusterName = "flexible-cluster"

			resources, err := workflow.GenerateFromCluster(cluster, rules)
			if err != nil {
				t.Fatalf("GenerateFromCluster failed for %s: %v", provider, err)
			}

			want := []string{map[string]string{
				"flux":   "Kustomization/test-bundle",
				"argocd": "Application/test-bundle",
			}[provider]}
			if got := kindsAndNames(resources); !slices.Equal(got, want) {
				t.Errorf("%s resources = %v, want %v", provider, got, want)
			}

			layoutResult, err := workflow.CreateLayoutWithResources(cluster, rules)
			if err != nil {
				t.Fatalf("CreateLayoutWithResources failed for %s: %v", provider, err)
			}

			if layoutResult == nil {
				t.Fatalf("layout result should not be nil for %s", provider)
			}
		})
	}
}

// TestBootstrapModes tests different bootstrap configurations
func TestBootstrapModes(t *testing.T) {
	bootstrapConfigs := []struct {
		name   string
		config *stack.BootstrapConfig
	}{
		{
			name: "flux-gotk",
			config: &stack.BootstrapConfig{
				Enabled:     true,
				FluxMode:    "gotk",
				FluxVersion: fluxcd.GotkVersion,
				Components:  []string{"source-controller", "kustomize-controller"},
			},
		},
		{
			name: "flux-operator",
			config: &stack.BootstrapConfig{
				Enabled:     true,
				FluxMode:    "flux-operator",
				FluxVersion: "v2.3.0",
				Registry:    "ghcr.io/fluxcd",
				SourceURL:   "oci://ghcr.io/flux/manifests",
			},
		},
		{
			name: "bootstrap-disabled",
			config: &stack.BootstrapConfig{
				Enabled: false,
			},
		},
	}

	workflow, err := stack.NewWorkflow("flux")
	if err != nil {
		t.Fatalf("failed to create workflow: %v", err)
	}

	rootNode := &stack.Node{
		Name: "root",
	}

	for _, tc := range bootstrapConfigs {
		t.Run(tc.name, func(t *testing.T) {
			resources, err := workflow.GenerateBootstrap(tc.config, rootNode, layout.LayoutRules{})
			if err != nil {
				t.Fatalf("GenerateBootstrap failed: %v", err)
			}

			if got := len(resources); (got > 0) != tc.config.Enabled {
				t.Errorf("enabled %v, generated %d bootstrap resources", tc.config.Enabled, got)
			}
		})
	}
}

// TestClusterBuilderChaining tests the fluent builder API comprehensively
func TestClusterBuilderChaining(t *testing.T) {
	appConfig := &MockAppConfig{
		Name:      "test-app",
		Namespace: "default",
		Image:     "test:latest",
		Replicas:  1,
	}

	sourceRef := &stack.SourceRef{
		Kind:      "GitRepository",
		Name:      "test-repo",
		Namespace: "flux-system",
	}

	// Test basic chaining
	cluster, err := stack.NewClusterBuilder("test").
		WithNode("root").
		WithBundle("bundle1").
		WithApplication("app1", appConfig).
		WithSourceRef(sourceRef).
		End(). // Back to NodeBuilder
		End(). // Back to ClusterBuilder
		Build()
	if err != nil {
		t.Fatalf("failed to build cluster: %v", err)
	}

	if cluster == nil {
		t.Fatal("cluster should not be nil")
	}

	if cluster.Name != "test" {
		t.Errorf("expected cluster name 'test', got %s", cluster.Name)
	}

	if cluster.Node == nil {
		t.Fatal("expected root node")
	}

	if cluster.Node.Bundle == nil {
		t.Fatal("expected bundle on root node")
	}

	if len(cluster.Node.Bundle.Applications) != 1 {
		t.Errorf("expected 1 application, got %d", len(cluster.Node.Bundle.Applications))
	}
}
