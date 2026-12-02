package stack

import (
	"context"

	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/go-kure/kure/pkg/errors"
)

// LayoutRulesProvider is the interface for layout configuration passed to
// GenerateFromCluster, CreateLayoutWithResources and GenerateBootstrap. The concrete
// implementation is layout.LayoutRules from pkg/stack/layout. Defined here to
// avoid an import cycle between pkg/stack and pkg/stack/layout.
type LayoutRulesProvider interface {
	Validate() error
}

// ManifestLayoutResult is the interface for layout results returned by
// CreateLayoutWithResources. The concrete implementation is *layout.ManifestLayout
// from pkg/stack/layout. Callers that need the full concrete type should
// type-assert: ml, ok := result.(*layout.ManifestLayout).
type ManifestLayoutResult interface {
	WriteToDisk(basePath string) error
	FullRepoPath() string
}

// Workflow defines the core interface for GitOps workflow implementations.
// This interface provides a minimal abstraction for converting stack definitions
// into GitOps-specific resources (Flux Kustomizations, ArgoCD Applications, etc.).
type Workflow interface {
	// GenerateFromCluster creates GitOps resources from a cluster definition.
	// This is the primary entry point for resource generation.
	// Every path in the resources is a directory a walk with the rules
	// writes, so the rules must be the ones the tree is written with.
	// The rules parameter must be a layout.LayoutRules value.
	GenerateFromCluster(*Cluster, LayoutRulesProvider) ([]client.Object, error)

	// CreateLayoutWithResources creates a new manifest layout that includes
	// both the application manifests and the GitOps resources needed to
	// deploy them. This combines manifest generation with GitOps resource
	// generation in a single operation.
	// The rules parameter must be a layout.LayoutRules value.
	// The returned ManifestLayoutResult is a *layout.ManifestLayout.
	CreateLayoutWithResources(*Cluster, LayoutRulesProvider) (ManifestLayoutResult, error)

	// GenerateBootstrap creates bootstrap resources for initializing the
	// GitOps system itself. This is used to set up the GitOps controller
	// (Flux, ArgoCD, etc.) in the cluster.
	// The rules are the ones the tree is written with: the Flux bootstrap
	// points Flux at the top directory of that tree. For Flux the rules
	// parameter must be a layout.LayoutRules value; the ArgoCD engine reads
	// nothing from it.
	GenerateBootstrap(*BootstrapConfig, *Node, LayoutRulesProvider) ([]client.Object, error)
}

// ContextWorkflow is an optional interface for a Workflow whose generation a
// caller can stop with a context. Both engines kure ships implement it; find
// it by type assertion on the Workflow, as Validator is found on an
// ApplicationConfig. Each method is the Workflow method of the same name with
// a context as its first argument: it returns an error matching ctx.Err()
// under errors.Is once ctx is done, except in the cases pkg/stack/README.md
// lists under "What is not", and with context.Background() it gives the
// Workflow method's result. Stack generation checks ctx between steps; a step
// already running is not interrupted (see pkg/stack/README.md).
//
// GenerateBootstrapContext checks ctx at entry and between its steps and
// hands it to nothing else.
type ContextWorkflow interface {
	Workflow
	GenerateFromClusterContext(context.Context, *Cluster, LayoutRulesProvider) ([]client.Object, error)
	CreateLayoutWithResourcesContext(context.Context, *Cluster, LayoutRulesProvider) (ManifestLayoutResult, error)
	GenerateBootstrapContext(context.Context, *BootstrapConfig, *Node, LayoutRulesProvider) ([]client.Object, error)
}

// NewWorkflow creates a workflow implementation based on the provider type.
// Supported providers: "flux", "argocd"
func NewWorkflow(provider string) (Workflow, error) {
	switch provider {
	case "flux", "fluxcd":
		if newFluxWorkflow == nil {
			return nil, errors.New("workflow provider 'flux' not registered — import github.com/go-kure/kure/pkg/stack/fluxcd")
		}
		return newFluxWorkflow(), nil
	case "argo", "argocd":
		if newArgoWorkflow == nil {
			return nil, errors.New("workflow provider 'argocd' not registered — import github.com/go-kure/kure/pkg/stack/argocd")
		}
		return newArgoWorkflow(), nil
	default:
		return nil, errors.Errorf("unsupported GitOps provider: %s", provider)
	}
}

// These factory functions will be implemented by the respective packages
// to avoid import cycles.
var (
	newFluxWorkflow func() Workflow
	newArgoWorkflow func() Workflow
)

// RegisterFluxWorkflow registers the Flux workflow factory.
// This is called by the fluxcd package during init.
func RegisterFluxWorkflow(factory func() Workflow) {
	newFluxWorkflow = factory
}

// RegisterArgoWorkflow registers the ArgoCD workflow factory.
// This is called by the argocd package during init.
func RegisterArgoWorkflow(factory func() Workflow) {
	newArgoWorkflow = factory
}
