package fluxcd

import (
	"context"

	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/go-kure/kure/pkg/errors"
	"github.com/go-kure/kure/pkg/stack"
	"github.com/go-kure/kure/pkg/stack/layout"
)

// Ensure WorkflowEngine implements the stack.Workflow interface, and the
// optional stack.ContextWorkflow
var (
	_ stack.Workflow        = (*WorkflowEngine)(nil)
	_ stack.ContextWorkflow = (*WorkflowEngine)(nil)
)

// WorkflowEngine implements the stack.Workflow interface by composing
// the specialized generator components. This provides a complete FluxCD workflow
// implementation with clear separation of concerns.
type WorkflowEngine struct {
	// ResourceGen handles core resource generation
	ResourceGen *ResourceGenerator
	// LayoutInteg handles layout integration
	LayoutInteg *LayoutIntegrator
	// BootstrapGen handles bootstrap resource generation
	BootstrapGen *BootstrapGenerator
}

// NewWorkflowEngine creates a FluxCD workflow engine with default components.
func NewWorkflowEngine() *WorkflowEngine {
	resourceGen := NewResourceGenerator()
	layoutInteg := NewLayoutIntegrator(resourceGen)
	bootstrapGen := NewBootstrapGenerator()

	return &WorkflowEngine{
		ResourceGen:  resourceGen,
		LayoutInteg:  layoutInteg,
		BootstrapGen: bootstrapGen,
	}
}

// ResourceGenerator interface implementation

// GenerateFromCluster creates Flux resources from a cluster definition, with
// the spec.path values of a walk with rules (see
// ResourceGenerator.GenerateFromCluster). rules must be a layout.LayoutRules
// value: anything else, nil included, is refused rather than replaced by
// defaults. Rules with FluxIntegratedPerLayout are refused as well: use
// CreateLayoutWithResources for that placement.
//
// GenerateFromCluster cannot be stopped: GenerateFromClusterContext is the same
// call with a context.
func (we *WorkflowEngine) GenerateFromCluster(c *stack.Cluster, rules stack.LayoutRulesProvider) ([]client.Object, error) {
	return we.GenerateFromClusterContext(context.Background(), c, rules)
}

// GenerateFromClusterContext is GenerateFromCluster that a caller can stop with
// ctx (ResourceGenerator.GenerateFromClusterContext).
func (we *WorkflowEngine) GenerateFromClusterContext(ctx context.Context, c *stack.Cluster, rules stack.LayoutRulesProvider) ([]client.Object, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	layoutRules, ok := rules.(layout.LayoutRules)
	if !ok {
		return nil, errors.New("rules must be of type layout.LayoutRules")
	}
	return we.ResourceGen.GenerateFromClusterContext(ctx, c, layoutRules)
}

// LayoutIntegrator interface implementation

// IntegrateWithLayout adds Flux resources to an existing manifest layout.
func (we *WorkflowEngine) IntegrateWithLayout(ml *layout.ManifestLayout, c *stack.Cluster, rules layout.LayoutRules) error {
	return we.LayoutInteg.IntegrateWithLayout(ml, c, rules)
}

// IntegrateWithLayoutContext is IntegrateWithLayout that a caller can stop with
// ctx (LayoutIntegrator.IntegrateWithLayoutContext).
func (we *WorkflowEngine) IntegrateWithLayoutContext(ctx context.Context, ml *layout.ManifestLayout, c *stack.Cluster, rules layout.LayoutRules) error {
	return we.LayoutInteg.IntegrateWithLayoutContext(ctx, ml, c, rules)
}

// CreateLayoutWithResources creates a new layout that includes Flux resources.
//
// CreateLayoutWithResources cannot be stopped: CreateLayoutWithResourcesContext
// is the same call with a context.
func (we *WorkflowEngine) CreateLayoutWithResources(c *stack.Cluster, rules stack.LayoutRulesProvider) (stack.ManifestLayoutResult, error) {
	return we.CreateLayoutWithResourcesContext(context.Background(), c, rules)
}

// CreateLayoutWithResourcesContext is CreateLayoutWithResources that a caller
// can stop with ctx (LayoutIntegrator.CreateLayoutWithResourcesContext).
func (we *WorkflowEngine) CreateLayoutWithResourcesContext(ctx context.Context, c *stack.Cluster, rules stack.LayoutRulesProvider) (stack.ManifestLayoutResult, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	layoutRules, ok := rules.(layout.LayoutRules)
	if !ok {
		return nil, errors.New("rules must be of type layout.LayoutRules")
	}
	return we.LayoutInteg.CreateLayoutWithResourcesContext(ctx, c, layoutRules)
}

// BootstrapGenerator interface implementation

// GenerateBootstrap creates bootstrap resources for setting up Flux, pointed
// at the top directory of the tree a walk with rules writes for rootNode (see
// BootstrapGenerator.GenerateBootstrap). rules must be a layout.LayoutRules
// value, the one the tree is written with: anything else, nil included, is
// refused rather than replaced by defaults, whatever config is.
func (we *WorkflowEngine) GenerateBootstrap(config *stack.BootstrapConfig, rootNode *stack.Node, rules stack.LayoutRulesProvider) ([]client.Object, error) {
	return we.GenerateBootstrapContext(context.Background(), config, rootNode, rules)
}

// GenerateBootstrapContext is GenerateBootstrap that a caller can stop with ctx
// (BootstrapGenerator.GenerateBootstrapContext).
func (we *WorkflowEngine) GenerateBootstrapContext(ctx context.Context, config *stack.BootstrapConfig, rootNode *stack.Node, rules stack.LayoutRulesProvider) ([]client.Object, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	layoutRules, ok := rules.(layout.LayoutRules)
	if !ok {
		return nil, errors.New("rules must be of type layout.LayoutRules")
	}
	return we.BootstrapGen.GenerateBootstrapContext(ctx, config, rootNode, layoutRules)
}

// SupportedBootstrapModes returns the bootstrap modes supported by this engine.
func (we *WorkflowEngine) SupportedBootstrapModes() []string {
	return we.BootstrapGen.SupportedBootstrapModes()
}

// WorkflowEngine interface implementation

// GetName returns a human-readable name for this workflow engine.
func (we *WorkflowEngine) GetName() string {
	return "FluxCD Workflow Engine"
}

// GetVersion returns the version of this workflow engine.
func (we *WorkflowEngine) GetVersion() string {
	return "v2.0.0"
}

// Configuration methods

// GetResourceGenerator returns the underlying resource generator for advanced configuration.
func (we *WorkflowEngine) GetResourceGenerator() *ResourceGenerator {
	return we.ResourceGen
}

// GetLayoutIntegrator returns the underlying layout integrator for advanced configuration.
func (we *WorkflowEngine) GetLayoutIntegrator() *LayoutIntegrator {
	return we.LayoutInteg
}

// GetBootstrapGenerator returns the underlying bootstrap generator for advanced configuration.
func (we *WorkflowEngine) GetBootstrapGenerator() *BootstrapGenerator {
	return we.BootstrapGen
}
