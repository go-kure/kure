package fluxcd

import (
	"context"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"time"

	kustv1 "github.com/fluxcd/kustomize-controller/api/v1"
	"github.com/fluxcd/pkg/apis/kustomize"
	metaapi "github.com/fluxcd/pkg/apis/meta"
	sourcev1 "github.com/fluxcd/source-controller/api/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
	"sigs.k8s.io/controller-runtime/pkg/client"
	kusttypes "sigs.k8s.io/kustomize/api/types"
	"sigs.k8s.io/kustomize/kyaml/resid"

	"github.com/go-kure/kure/internal/built"
	"github.com/go-kure/kure/pkg/errors"
	pubfluxcd "github.com/go-kure/kure/pkg/kubernetes/fluxcd"
	"github.com/go-kure/kure/pkg/stack"
	"github.com/go-kure/kure/pkg/stack/layout"
)

// ResourceGenerator implements the workflow.ResourceGenerator interface for Flux.
// It focuses purely on generating Flux CRDs from stack components.
type ResourceGenerator struct {
	// DefaultInterval is the default reconciliation interval for generated resources
	DefaultInterval time.Duration
	// DefaultNamespace is the default namespace for generated Flux resources
	DefaultNamespace string
	// Prune is the garbage-collection input for a Kustomization generated from
	// a layout.ManifestLayout (FluxIntegratedPerLayout mode) where neither the
	// layout (ManifestLayout.Prune) nor the bundle that holds its application
	// (Bundle.Prune) sets one. Kustomizations generated from a stack.Bundle
	// use that bundle's own Prune and ignore this field. nil emits
	// prune: false — see pruneValue.
	Prune *bool
	// UmbrellasDoNotWait, when true, makes readiness flow through dependsOn
	// only. kustomize-controller runs a Kustomization's health wait inside
	// one of its --concurrent workers, so umbrellas that wait for child
	// Kustomizations can hold every worker while no child has one to
	// reconcile with; a dependsOn that is not met yet holds none. With it:
	//
	//   - R1: an umbrella, a Kustomization whose build applies a Flux
	//     Kustomization, is written without wait and without health checks,
	//     and is Ready once applied. An explicit Wait true or HealthChecks
	//     that reach one are refused (ErrUmbrellaWait).
	//   - R2: an unset wait on any other Kustomization (a leaf) resolves to
	//     true; an explicit false is kept.
	//   - R3: a dependsOn on an umbrella is written as one on its terminal
	//     leaves (UmbrellaTerminals), so the dependent still starts after
	//     every last stage of the umbrella is Ready (ErrUmbrellaDependency).
	//
	// R1 and R3 need the integrator's placement: only
	// LayoutIntegrator with FluxIntegratedPerLayout or FluxIntegratedPerBundle
	// applies all three, GenerateForBundle applies R1 and R2 to the one
	// bundle, and the other entry points refuse the setting. The zero value
	// leaves every output as it is without it. A Flux Kustomization the
	// integration did not place is read in its context: its spec.path is a
	// directory of the tree only when it reads the Source of the
	// Kustomization whose apply writes it, without spec.kubeConfig, and so
	// its wait waits for what that directory holds, also when it transforms
	// its build (patches, components, name prefix or suffix, target
	// namespace: not modelled, so the wait is kept; with patches or
	// components, also for the Flux Kustomizations held as local config);
	// a health check on another cluster names none of the tree's
	// Kustomizations, and a spec.healthCheckExprs entry for Flux
	// Kustomizations is read as a wait for the checked one to be Ready,
	// whatever its expression says.
	UmbrellasDoNotWait bool
	// OmitUmbrellaChildHealthChecks, when true, writes none of the automatic
	// health checks an umbrella's Kustomization gets for its children
	// (Bundle.Children), in every placement and from every entry point; the
	// bundle's own HealthChecks are written as without it. Under an
	// integrated placement a Kustomization kept from an earlier integration
	// stays as written, child entries included; under FluxSeparate an
	// earlier flux-system child written with them no longer matches and is
	// refused, so integrate a freshly walked layout. The zero value leaves
	// every output as it is without it: with Wait unset or false and
	// UmbrellasDoNotWait unset, an umbrella gets one health check per child.
	//
	// It is for an umbrella whose children are applied by their own
	// Kustomizations, as under FluxSeparate, where they are not in the
	// umbrella's build: kustomize-controller runs the umbrella's health wait
	// inside one of its --concurrent workers until every child is Ready, and
	// each child needs a worker of its own to become Ready. The trade-off is
	// readiness: with Wait unset or false the umbrella no longer waits for
	// its children; it is Ready once applied and its own HealthChecks, if
	// any, pass, so a bundle that depends on it no longer waits for its
	// children. To keep that, list the children's Kustomizations in the
	// umbrella's HealthChecks, or depend on the children directly. With Wait
	// true the field changes nothing in any placement, since no entry was
	// written before either; under an integrated placement the umbrella's
	// wait still covers its children, under FluxSeparate it never did.
	// Unlike UmbrellasDoNotWait it changes no other field, and no entry
	// point refuses it.
	OmitUmbrellaChildHealthChecks bool
	// AdditiveCELDependencyCheckOff states that every kustomize-controller
	// reconciling the tree runs with its AdditiveCELDependencyCheck feature
	// gate off. That is Flux's default since v1.7 (kustomize-controller
	// v1.10.1 internal/features/features.go:97-99), so an operator running the
	// default controller sets this to true. kure cannot see the gate.
	//
	// false keeps the conservative read: a dependsOn with a readyExpr waits
	// for the dependency's Ready, whatever the expression says.
	//
	// true changes one case: a dependsOn whose readyExpr is exactly "true"
	// waits only for the dependency to exist. With the gate off Flux evaluates
	// the expression instead of its own readiness check, and it always
	// requires the dependency to exist first
	// (internal/controller/kustomization_controller.go:597-628). The
	// reconcile-order checks then wait for the apply of the Kustomization
	// that creates the dependency, or for nothing when no Kustomization of
	// the tree does (the Flux bootstrap, say). Every other expression still
	// waits for Ready in those checks. Picking terminal leaves and checking
	// a node's kept dependsOn count only an entry with no readyExpr as a wait
	// for Ready, with the field or without. Set on a cluster whose gate is on, where Flux checks
	// Ready after the expression, the checks can admit a tree that never
	// becomes Ready. Kustomizations kure generates carry no readyExpr, so it
	// changes only how Kustomizations an application emits, or a caller
	// keeps, patches or substitutes, are judged; no entry point refuses it.
	AdditiveCELDependencyCheckOff bool
}

// waitFor resolves a bundle's or a layout's tri-state wait input: waitValue,
// except that an unset one is true under UmbrellasDoNotWait (R2). An umbrella
// generated with it is reset by R1.
func (g *ResourceGenerator) waitFor(wait *bool) bool {
	if wait == nil && g.UmbrellasDoNotWait {
		return true
	}
	return waitValue(wait)
}

// NewResourceGenerator creates a FluxCD resource generator seeded with the
// exported defaults ([DefaultInterval], [DefaultNamespace]).
// Assign the fields afterwards to override any of them; nothing else is
// injected into generated resources.
func NewResourceGenerator() *ResourceGenerator {
	return &ResourceGenerator{
		DefaultInterval:  DefaultInterval,
		DefaultNamespace: DefaultNamespace,
	}
}

// GenerateFromCluster creates Flux Kustomizations and Sources from a cluster
// definition: it walks the cluster with rules and generates from that layout
// (see GenerateFromLayout).
//
// It refuses, in this order: FluxIntegratedPerLayout rules (below), whatever
// the cluster; invalid rules with an absent or empty cluster, which otherwise
// yields nothing; a cluster stack.ValidateCluster refuses (umbrella cycles,
// disjointness violations, etc.), before the walk; rules the walk refuses
// (layout.LayoutRules.Validate), reported like every other walk error; and,
// after the walk, a cluster in which an application sets a delivery intent
// (below). Invalid rules are therefore an error whatever the cluster is.
//
// The spec.path values are the directories WalkCluster writes under rules, so
// rules must be the ones the caller writes the tree with: with
// layout.DefaultLayoutRules, the root node at <root> and its children at
// <root>/<child>. The objects are returned as a list and placed nowhere
// (CreateLayoutWithResources places them in the layout it walks), and the list
// is the same under FluxSeparate and FluxIntegratedPerBundle.
//
// FluxIntegratedPerLayout is refused. A tree written with it lists no
// directory child in its parent, and the Kustomizations that apply those
// children (application, augmenter and bundle-less node directories) exist
// only where the integrator places them, so this list would leave them applied
// by nothing: use CreateLayoutWithResources with those rules.
//
// A set delivery intent (stack.Application.Delivery) is refused, naming the
// application. The intent is annotations on the application's objects, which
// the integrator sets on a layout; this call discards the layout it walks and
// returns none of those objects, so the intent would be dropped without a
// word: use CreateLayoutWithResources. GenerateFromLayout does not refuse a
// delivery intent: its caller holds the layout and may have integrated it.
//
// The walk renders every application and runs every LayoutAugmenter, so their
// errors surface here.
//
// GenerateFromCluster cannot be stopped: GenerateFromClusterContext is the same
// call with a context.
func (g *ResourceGenerator) GenerateFromCluster(c *stack.Cluster, rules layout.LayoutRules) ([]client.Object, error) {
	return g.GenerateFromClusterContext(context.Background(), c, rules)
}

// GenerateFromClusterContext is GenerateFromCluster that a caller can stop with
// ctx. ctx is checked before the call starts and between the units it
// generates, and the walk checks it before each node, bundle and application
// and hands it to every application whose config implements
// stack.ContextApplicationConfig (layout.WalkClusterContext). A done ctx ends
// the call with no objects and ctx.Err(), which matches errors.Is. A step
// already running is not interrupted: one application's Generate unless its
// config takes the context, a LayoutAugmenter, and the checks of the finished
// layout. With context.Background() the result is GenerateFromCluster's.
func (g *ResourceGenerator) GenerateFromClusterContext(ctx context.Context, c *stack.Cluster, rules layout.LayoutRules) ([]client.Object, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if rules.FluxPlacement == layout.FluxIntegratedPerLayout {
		return nil, errors.Errorf("GenerateFromCluster does not support FluxPlacement %q: the Kustomizations that apply a per-layout tree's child directories exist only in a layout; use CreateLayoutWithResources with these rules", rules.FluxPlacement)
	}
	if c == nil || c.Node == nil {
		// Nothing to generate; the walk still refuses rules it would not walk.
		_, err := layout.WalkClusterContext(ctx, nil, rules)
		return nil, err
	}
	if err := stack.ValidateCluster(c); err != nil {
		return nil, err
	}
	ml, err := layout.WalkClusterContext(ctx, c, rules)
	if err != nil {
		if stoppedBy(ctx, err) {
			return nil, err
		}
		return nil, errors.ResourceValidationError("Cluster", c.Name, "layout",
			"failed to walk the cluster with the given layout rules", err)
	}
	if err := refuseDeliveryIntent(ml); err != nil {
		return nil, err
	}
	out, _, err := g.generateFromLayout(ctx, ml, c)
	return out, err
}

// GenerateFromLayout creates one Kustomization (and, when its SourceRef has a
// URL, a Source) for every reconciliation unit of the layout tree root — every
// directory that renders bundles — in layout pre-order. root must have been
// walked from c (layout.WalkCluster): layout.IndexOrigins refuses anything
// else. Each spec.path is that directory, relative to the writer's output
// root; the bundles a grouping axis merged into it share the Kustomization
// (see generateForUnit).
//
// A tree in which any layout carries FluxIntegratedPerLayout is refused,
// before anything else and whatever c is. The writers list no directory child
// of such a layout in its kustomization.yaml, and the Kustomizations that
// apply those children (application, augmenter and bundle-less node
// directories) are placed only by the integrator, so this list would leave
// them applied by nothing: use LayoutIntegrator.CreateLayoutWithResources or
// IntegrateWithLayout. The placement decides, not the tree's shape: a
// per-layout tree without such a child is refused too, and so is one the
// integrator already placed, which holds every Kustomization it needs. The
// error names the first such layout in pre-order.
//
// Only bundles get a Kustomization here, so a node's KustomizationName,
// DependsOn and NamedDependsOn are refused, and so is any of the eleven
// settings of a layout's own Kustomization a layout sets
// (go-kure/kure#1032): the error names the first such layout in pre-order
// and every such field it sets.
//
// An unstructured object in root that holds a value apimachinery cannot read,
// a plain int say, is replaced in place by one that holds its JSON typed
// counterpart, an int64 for it: its Object field is set to a new map, so the
// object the caller passed changes, and the caller's map does not. An object
// that holds only JSON typed values is left alone. A value of a shape outside
// the closed list at jsonContentOf (a struct, a pointer, a type with a
// marshaler) refuses the call, with the object and the field named, and
// replaces no object, and a refusal after it puts every Object map back
// (go-kure/kure#1201).
//
// A caller's object whose GetObjectKind, GetName, GetNamespace, GetLabels or
// GetAnnotations panics, in a layout, in an origin record of one or in a typed
// List, refuses the call, in an error that names its Go type and never the
// panic's text, whether or not the call would have read it: bundles merged
// into one directory read each other's objects to check a targeted patch
// (go-kure/kure#1245).
//
// GenerateFromLayout cannot be stopped: GenerateFromLayoutContext is the same
// call with a context.
func (g *ResourceGenerator) GenerateFromLayout(root *layout.ManifestLayout, c *stack.Cluster) ([]client.Object, error) {
	return g.GenerateFromLayoutContext(context.Background(), root, c)
}

// GenerateFromLayoutContext is GenerateFromLayout that a caller can stop with
// ctx, checked before the call starts and between the units it generates. A
// done ctx ends the call with no objects and ctx.Err(), which matches
// errors.Is, and the caller's objects are put back as for any refusal. One
// unit's generation is not interrupted. With context.Background() the result is
// GenerateFromLayout's.
func (g *ResourceGenerator) GenerateFromLayoutContext(ctx context.Context, root *layout.ManifestLayout, c *stack.Cluster) ([]client.Object, error) {
	out, _, err := g.generateFromLayout(ctx, root, c)
	return out, err
}

// generateFromLayout is GenerateFromLayout, and returns the index of the
// tree's origins it generated from as well: nil when there was nothing to
// index (a nil root, cluster or root node). It checks ctx between the units it
// generates.
func (g *ResourceGenerator) generateFromLayout(ctx context.Context, root *layout.ManifestLayout, c *stack.Cluster) (out []client.Object, ix *layout.OriginIndex, err error) {
	if err = ctx.Err(); err != nil {
		return nil, nil, err
	}
	if root != nil && c != nil && c.Node != nil {
		var undo func()
		if undo, err = normalizeCallerObjects(root); err != nil {
			return nil, nil, err
		}
		defer func() {
			if err != nil {
				undo()
			}
		}()
		// The check that a bundle's patch selects none of the other bundles of its
		// unit calls the metadata methods of their objects (checkPatchScope), so
		// the probe goes before it (go-kure/kure#1245).
		if err = probeCallerObjects(root); err != nil {
			return nil, nil, err
		}
	}
	return g.generateFromNormalizedLayout(ctx, root, c)
}

// generateFromNormalizedLayout is generateFromLayout for a tree whose
// caller's objects are read as JSON.
func (g *ResourceGenerator) generateFromNormalizedLayout(ctx context.Context, root *layout.ManifestLayout, c *stack.Cluster) ([]client.Object, *layout.OriginIndex, error) {
	if g.UmbrellasDoNotWait {
		// The list says nothing about which Kustomization's build applies
		// which: there is no umbrella to read for R1 or R3.
		return nil, nil, errors.Wrapf(ErrUmbrellaWait, "GenerateFromLayout, GenerateFromCluster and FluxPlacement %q do not support UmbrellasDoNotWait: they place no Kustomization, so which one applies which is not known; use LayoutIntegrator.CreateLayoutWithResources with FluxIntegratedPerLayout or FluxIntegratedPerBundle", string(layout.FluxSeparate))
	}
	if l := perLayoutCarrier(root); l != nil {
		return nil, nil, errors.Errorf("GenerateFromLayout does not support FluxPlacement %q, which layout %q carries: the Kustomizations that apply a per-layout tree's child directories are placed only by the integrator; use LayoutIntegrator.CreateLayoutWithResources or IntegrateWithLayout", l.FluxPlacement, l.FullRepoPath())
	}
	if root == nil || c == nil || c.Node == nil {
		return nil, nil, nil
	}
	ix, err := layout.IndexOrigins(root, c)
	if err != nil {
		return nil, nil, err
	}
	// Only bundles get a Kustomization here: a node's name or dependencies
	// would be dropped.
	if err := newNodeIndex(ix, c).checkFields(false); err != nil {
		return nil, nil, err
	}
	// Nor does a layout: what it sets for one would be dropped.
	if err := checkLayoutFields(root, fmt.Sprintf("ResourceGenerator.GenerateFromLayout, which FluxPlacement %q uses, gives a Kustomization to bundles alone", string(layout.FluxSeparate))); err != nil {
		return nil, nil, err
	}
	var out []client.Object
	var kusts []*kustv1.Kustomization
	for _, l := range ix.Units() {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		objs, err := g.generateForUnit(l, ix)
		if err != nil {
			return nil, nil, err
		}
		for _, o := range objs {
			if k, ok := o.(*kustv1.Kustomization); ok {
				kusts = append(kusts, k)
				out = append(out, o)
				continue
			}
			// Bundles in different units may share one URL-bearing
			// SourceRef: the Source is emitted once, and two different
			// definitions of one Source are refused.
			if same := findObject(out, o); same != nil {
				if sameObject(same, o) {
					continue
				}
				return nil, nil, errors.Errorf("%s %q is defined twice with different content: bundles %q and %q name one Source differently",
					o.GetObjectKind().GroupVersionKind().Kind, o.GetName(), sourceOwner(out, same), l.OriginBundles()[0].Name)
			}
			out = append(out, o)
		}
	}
	if err := checkReconcileOrder(kusts, nil, nil, g.AdditiveCELDependencyCheckOff); err != nil {
		return nil, nil, err
	}
	// The last unit's generation cannot be stopped: a ctx that went done during
	// it, or during the order check, is reported now.
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	return out, ix, nil
}

// perLayoutCarrier returns the first layout of the tree, in pre-order, whose
// FluxPlacement is FluxIntegratedPerLayout, or nil. The writers decide from
// each layout's own placement whether it lists its directory children, so one
// such layout anywhere in the tree is enough, whatever the root carries.
func perLayoutCarrier(l *layout.ManifestLayout) *layout.ManifestLayout {
	if l == nil {
		return nil
	}
	if l.FluxPlacement == layout.FluxIntegratedPerLayout {
		return l
	}
	for _, child := range l.Children {
		if found := perLayoutCarrier(child); found != nil {
			return found
		}
	}
	return nil
}

// generateForUnit creates the one Kustomization (and Source) for layout l, a
// directory that renders bundles. It is named after l's first bundle. Bundles
// merged into l must agree on every setting a Kustomization holds once; their
// health checks, labels, annotations and patches are combined, a patch only
// when its target selects none of the other bundles' objects
// (checkPatchScope); and
// spec.dependsOn is the units they depend on (OriginIndex.UnitDependencies)
// plus their NamedDependsOn.
//
// The 63-character limit of a Kustomization name (checkKustomizationName) is
// checked on the names that reach the output and that nothing else checks:
// the unit's own, which is its first bundle's name in effect, and that of a
// DependsOn bundle the index does not render, which is written as it is. The
// name of a bundle merged into the unit is written nowhere. A reference to a
// bundle the index renders, a DependsOn bundle or an umbrella child (the
// index renders every umbrella descendant, IndexOrigins refuses a tree that
// does not), is written as the name of that bundle's unit, and this function
// runs for every unit of the index in the pass that calls it
// (GenerateFromLayout, the integrator's placement), so that name is checked
// as that unit's own.
func (g *ResourceGenerator) generateForUnit(l *layout.ManifestLayout, ix *layout.OriginIndex) ([]client.Object, error) {
	bundles := l.OriginBundles()
	if len(bundles) == 0 {
		return nil, nil
	}
	path := l.FullRepoPath()
	first := bundles[0]
	if err := checkKustomizationName(first); err != nil {
		return nil, err
	}
	for _, b := range bundles {
		for _, dep := range b.DependsOn {
			if dep == nil || rendersBundleNamed(ix, dep.Name) {
				continue
			}
			if err := checkKustomizationName(dep); err != nil {
				return nil, err
			}
		}
	}
	obj, err := g.kustomizationForBundle(first, path, false)
	if err != nil {
		return nil, err
	}
	unit := obj.(*kustv1.Kustomization)
	for _, b := range bundles[1:] {
		o, err := g.kustomizationForBundle(b, path, false)
		if err != nil {
			return nil, err
		}
		if err := g.mergeIntoUnit(unit, o.(*kustv1.Kustomization), first, b, path); err != nil {
			return nil, err
		}
	}
	if len(bundles) > 1 {
		for _, b := range bundles {
			for _, p := range b.Patches {
				if p.Target == nil {
					other := first
					if b == first {
						other = bundles[1]
					}
					return nil, unitConflict(other, b, path, "patches", "an untargeted patch would apply to every merged bundle's objects")
				}
				if err := checkPatchScope(l, b, p.Target, path); err != nil {
					return nil, err
				}
			}
		}
	}
	// A health check on a Flux Kustomization this pass generates names a
	// bundle's Kustomization; it follows the merge to that bundle's unit,
	// and one on the unit itself is dropped (it would wait for itself).
	var checks []metaapi.NamespacedObjectKindReference
	for _, hc := range unit.Spec.HealthChecks {
		if hc.Kind == "Kustomization" && strings.HasPrefix(hc.APIVersion, kustv1.GroupVersion.Group+"/") &&
			effectiveNS(hc.Namespace, g.DefaultNamespace) == effectiveNS(g.DefaultNamespace, "") {
			hc.Name = ix.UnitOfName(hc.Name)
			if hc.Name == unit.Name {
				continue
			}
		}
		if !slices.ContainsFunc(checks, func(x metaapi.NamespacedObjectKindReference) bool { return reflect.DeepEqual(x, hc) }) {
			checks = append(checks, hc)
		}
	}
	unit.Spec.HealthChecks = checks

	unit.Spec.DependsOn = nil
	named := map[string]bool{}
	for _, name := range append(ix.UnitDependencies(l), ix.UnitNamedDependencies(l)...) {
		if !named[name] {
			named[name] = true
			unit.Spec.DependsOn = append(unit.Spec.DependsOn, kustv1.DependencyReference{Name: name})
		}
	}
	resources := []client.Object{unit}
	if first.SourceRef != nil {
		source, err := g.createSource(first.SourceRef, first.Name)
		if err != nil {
			return nil, errors.ResourceValidationError("Bundle", first.Name, "source",
				"failed to create source", err)
		}
		if source != nil {
			resources = append(resources, source)
		}
	}
	return resources, nil
}

// mergeIntoUnit folds other, the Kustomization bundle b would have had on its
// own, into unit, the one for its directory.
func (g *ResourceGenerator) mergeIntoUnit(unit, other *kustv1.Kustomization, first, b *stack.Bundle, path string) error {
	same := []struct {
		field string
		a, b  any
	}{
		{"sourceRef", g.effectiveSourceRef(first.SourceRef), g.effectiveSourceRef(b.SourceRef)},
		{"interval", unit.Spec.Interval, other.Spec.Interval},
		{"timeout", unit.Spec.Timeout, other.Spec.Timeout},
		{"retryInterval", unit.Spec.RetryInterval, other.Spec.RetryInterval},
		{"prune", unit.Spec.Prune, other.Spec.Prune},
		{"wait", unit.Spec.Wait, other.Spec.Wait},
		{"force", unit.Spec.Force, other.Spec.Force},
		{"suspend", unit.Spec.Suspend, other.Spec.Suspend},
		{"postBuild", unit.Spec.PostBuild, other.Spec.PostBuild},
		{"serviceAccountName", unit.Spec.ServiceAccountName, other.Spec.ServiceAccountName},
	}
	for _, s := range same {
		// Under UmbrellasDoNotWait an unset wait resolves by what the unit
		// turns out to be, which the placement knows once every Kustomization
		// sits where it stays: unitWaitConflict compares the waits then.
		if s.field == "wait" && g.UmbrellasDoNotWait {
			continue
		}
		if !reflect.DeepEqual(s.a, s.b) {
			return unitConflict(first, b, path, s.field, "one Kustomization holds one value")
		}
	}
	// A slice, not a map: labels are checked before annotations on every
	// run, so a bundle conflicting on both is refused with one stable message.
	for _, m := range []struct {
		field string
		maps  [2]map[string]string
	}{
		{"labels", [2]map[string]string{unit.Labels, other.Labels}},
		{"annotations", [2]map[string]string{unit.Annotations, other.Annotations}},
	} {
		field := m.field
		merged, err := unionStrings(m.maps[0], m.maps[1])
		if err != nil {
			return unitConflict(first, b, path, field, err.Error())
		}
		if field == "labels" {
			unit.Labels = merged
		} else {
			unit.Annotations = merged
		}
	}
	for _, hc := range other.Spec.HealthChecks {
		if !slices.ContainsFunc(unit.Spec.HealthChecks, func(x metaapi.NamespacedObjectKindReference) bool { return reflect.DeepEqual(x, hc) }) {
			unit.Spec.HealthChecks = append(unit.Spec.HealthChecks, hc)
		}
	}
	unit.Spec.Patches = append(unit.Spec.Patches, other.Spec.Patches...)
	return nil
}

// effectiveNS is namespace as Kubernetes reads it: an omitted one is fallback,
// or "default" when fallback is empty too.
func effectiveNS(namespace, fallback string) string {
	if namespace != "" {
		return namespace
	}
	if fallback != "" {
		return fallback
	}
	return "default"
}

// sourceOwner names the unit whose generated objects include obj.
func sourceOwner(out []client.Object, obj client.Object) string {
	owner := ""
	for _, o := range out {
		if k, ok := o.(*kustv1.Kustomization); ok {
			owner = k.Name
		}
		if o == obj {
			return owner
		}
	}
	return owner
}

// effectiveSourceRef is ref as the generated objects use it: an omitted
// namespace is the generator's DefaultNamespace (createSource, and the
// Kustomization's own namespace for its sourceRef).
func (g *ResourceGenerator) effectiveSourceRef(ref *stack.SourceRef) *stack.SourceRef {
	if ref == nil {
		return nil
	}
	out := *ref
	if out.Namespace == "" {
		out.Namespace = g.DefaultNamespace
	}
	if out.URL == "" {
		// Without a URL no Source is generated: only the reference's kind,
		// name and namespace reach an object.
		out.Tag, out.Branch = "", ""
	}
	return &out
}

// unionStrings merges two string maps, refusing one key with two values.
func unionStrings(a, b map[string]string) (map[string]string, error) {
	if len(a) == 0 && len(b) == 0 {
		return a, nil
	}
	out := make(map[string]string, len(a)+len(b))
	for k, v := range a {
		out[k] = v
	}
	for k, v := range b {
		if prev, ok := out[k]; ok && prev != v {
			return nil, errors.Errorf("key %q is %q and %q", k, prev, v)
		}
		out[k] = v
	}
	return out, nil
}

// unitWaitConflict is mergeIntoUnit's wait check under UmbrellasDoNotWait, for
// a unit that applies no Flux Kustomization (a leaf): the bundles rendering
// directory path must resolve to one wait (waitFor), so an unset Wait, true
// there, conflicts with an explicit false. An umbrella unit is not checked:
// R1 writes it without a wait whatever its bundles leave unset or false.
func (g *ResourceGenerator) unitWaitConflict(bundles []*stack.Bundle, path string) error {
	if len(bundles) < 2 {
		return nil
	}
	first := bundles[0]
	for _, b := range bundles[1:] {
		if b != nil && g.waitFor(b.Wait) != g.waitFor(first.Wait) {
			return unitConflict(first, b, path, "wait", "one Kustomization holds one value; under UmbrellasDoNotWait an unset Wait is true on a Kustomization that applies no Flux Kustomization")
		}
	}
	return nil
}

// unitConflict is the refusal for bundles merged into one directory whose
// Kustomization cannot express both.
func unitConflict(first, b *stack.Bundle, path, field, why string) error {
	return errors.ResourceValidationError("Bundle", b.Name, field,
		fmt.Sprintf("bundles %q and %q render one directory %q and so share one Kustomization, but their %s differ (%s); give them directories of their own (NodeGrouping or BundleGrouping GroupByName) or align them",
			first.Name, b.Name, path, field, why), nil)
}

// checkPatchScope refuses a patch of bundle b whose target selects an object
// another bundle of unit l renders. Flux applies a Kustomization's patches to
// everything it builds, and the unit builds every merged bundle's objects, so
// such a patch would change objects its bundle does not own — something it
// did not do while b had a directory of its own. The target is matched as
// patchTargetMatcher matches it.
func checkPatchScope(l *layout.ManifestLayout, b *stack.Bundle, t *stack.PatchSelector, path string) error {
	selects, err := patchTargetMatcher(t)
	if err != nil {
		return errors.Wrapf(err, "bundle %q", b.Name)
	}
	// Under FluxIntegratedPerLayout a per-app directory is applied by its own
	// CR, not built by this unit: only the objects in l's own directory are,
	// and those of an AppFileSingle application child, whose one file l's
	// kustomization.yaml lists.
	inBuild := func(client.Object) bool { return true }
	if l.FluxPlacement == layout.FluxIntegratedPerLayout {
		own := map[client.Object]bool{}
		for _, o := range l.Resources {
			own[o] = true
		}
		for _, child := range l.Children {
			if child != nil && child.ApplicationFileMode == layout.AppFileSingle {
				for _, o := range child.Resources {
					own[o] = true
				}
			}
		}
		inBuild = func(o client.Object) bool { return own[o] }
	}
	// An object the layouts below l do not hold as a resource is a generated
	// ConfigMap's stand-in, which the writers do not write.
	written := map[client.Object]bool{}
	var collect func(*layout.ManifestLayout)
	collect = func(m *layout.ManifestLayout) {
		if m == nil {
			return
		}
		for _, o := range m.Resources {
			written[o] = true
		}
		for _, child := range m.Children {
			collect(child)
		}
	}
	collect(l)
	for _, other := range l.OriginBundles() {
		if other == b {
			continue
		}
		for _, o := range l.OriginBundleObjects(other) {
			if !inBuild(o) {
				continue
			}
			selected, err := selects(o, written[o])
			if err != nil {
				return errors.Wrapf(err, "bundle %q", b.Name)
			}
			if !selected {
				continue
			}
			return errors.ResourceValidationError("Bundle", b.Name, "patches",
				fmt.Sprintf("bundles %q and %q render one directory %q and so share one Kustomization, which applies every patch to everything it builds: bundle %q's patch target %s also selects %s %q of bundle %q; narrow the target to %q's own objects, or give the bundles directories of their own (NodeGrouping or BundleGrouping GroupByName)",
					b.Name, other.Name, path, b.Name, describeTarget(t), o.GetObjectKind().GroupVersionKind().Kind, objectName(o), other.Name, b.Name), nil)
		}
	}
	return nil
}

// patchTargetMatcher returns whether patch target t selects an object, the
// way kustomize selects a patch's targets (ResMap.Select): group, version,
// kind, name and namespace as anchored regular expressions (an empty one
// matches anything) against the object's effective namespace — "default" for
// a namespaced object that names none — and label and annotation selectors as
// Kubernetes selector expressions. The selectors match the labels and
// annotations of a written object as kustomize reads them from what the
// writers write (built.Text), so that a map holding a boolean or a number is
// matched as kustomize matches it and not as no map at all
// (go-kure/kure#1100). An object that is not written is the stand-in for a
// ConfigMap a configMapGenerator builds (layout's OriginBundleObjects):
// kustomize gives that ConfigMap its entry's annotations, strings it writes
// as they are, so they are matched as they are. An object without a kind
// cannot be matched and is never selected.
func patchTargetMatcher(t *stack.PatchSelector) (func(o client.Object, written bool) (bool, error), error) {
	sel := kusttypes.Selector{
		ResId: resid.ResId{
			Gvk:       resid.Gvk{Group: t.Group, Version: t.Version, Kind: t.Kind},
			Name:      t.Name,
			Namespace: t.Namespace,
		},
		LabelSelector:      t.LabelSelector,
		AnnotationSelector: t.AnnotationSelector,
	}
	sr, err := kusttypes.NewSelectorRegex(&sel)
	if err != nil {
		return nil, errors.Wrapf(err, "patch target %s", sel.String())
	}
	labelSel, err := labels.Parse(t.LabelSelector)
	if err != nil {
		return nil, errors.Wrap(err, "patch target label selector")
	}
	annotationSel, err := labels.Parse(t.AnnotationSelector)
	if err != nil {
		return nil, errors.Wrap(err, "patch target annotation selector")
	}
	return func(o client.Object, written bool) (bool, error) {
		gvk := o.GetObjectKind().GroupVersionKind()
		id := resid.NewResIdWithNamespace(resid.Gvk{Group: gvk.Group, Version: gvk.Version, Kind: gvk.Kind}, o.GetName(), o.GetNamespace())
		if gvk.Kind == "" || !sr.MatchGvk(id.Gvk) ||
			!sr.MatchName(o.GetName()) || !sr.MatchNamespace(id.EffectiveNamespace()) {
			return false, nil
		}
		if labelSel.Empty() && annotationSel.Empty() {
			return true, nil
		}
		objLabels, objAnnotations := o.GetLabels(), o.GetAnnotations()
		if written {
			var err error
			objLabels, objAnnotations, err = built.Text(o)
			if err != nil {
				return false, errors.Wrapf(err, "%s %q", gvk.Kind, objectName(o))
			}
		}
		return labelSel.Matches(labels.Set(objLabels)) && annotationSel.Matches(labels.Set(objAnnotations)), nil
	}, nil
}

// describeTarget renders a patch target as its set fields, e.g.
// {kind: ConfigMap, name: one-.*}.
func describeTarget(t *stack.PatchSelector) string {
	var parts []string
	for _, f := range []struct{ k, v string }{
		{"group", t.Group}, {"version", t.Version}, {"kind", t.Kind}, {"name", t.Name},
		{"namespace", t.Namespace}, {"labelSelector", t.LabelSelector}, {"annotationSelector", t.AnnotationSelector},
	} {
		if f.v != "" {
			parts = append(parts, f.k+": "+f.v)
		}
	}
	return "{" + strings.Join(parts, ", ") + "}"
}

// objectName is obj's namespace/name, or its name when it has no namespace.
func objectName(obj client.Object) string {
	if obj.GetNamespace() == "" {
		return obj.GetName()
	}
	return obj.GetNamespace() + "/" + obj.GetName()
}

// GenerateForBundle creates the Flux resources for b itself: a Kustomization
// whose spec.path is path, verbatim, and a Source when b.SourceRef has a URL.
// Umbrella Children are not recursed. The generator computes no path: take
// it from the layout that renders b (layout.OriginIndex.KustomizationPath).
// A DependsOn bundle, a child, a NamedDependsOn entry or a health check with
// b's own Kustomization name is an error: the Kustomization would refer to
// itself. So are two children with one Kustomization name. The health check
// is accepted when b.Wait is true, where Flux ignores spec.healthChecks.
func (g *ResourceGenerator) GenerateForBundle(b *stack.Bundle, path string) ([]client.Object, error) {
	if b == nil {
		return nil, nil
	}
	if err := g.checkOwnUnitName(b); err != nil {
		return nil, err
	}

	kustomization, err := g.kustomizationForBundle(b, path, true)
	if err != nil {
		return nil, err
	}
	// Under UmbrellasDoNotWait a bundle with children is an umbrella: its
	// build is the caller's, but the children are the ones it names (R1).
	// There are no other Kustomizations here whose dependsOn R3 would rewrite.
	if g.UmbrellasDoNotWait && isUmbrellaBundle(b) {
		if err := refuseUmbrellaWaitInputs(fmt.Sprintf("Flux Kustomization %q of bundle %q", b.UnitName(), b.GetPath()), bundleWaitInputs(b)); err != nil {
			return nil, err
		}
		k := kustomization.(*kustv1.Kustomization)
		k.Spec.Wait = false
		k.Spec.HealthChecks = nil
	}
	resources := []client.Object{kustomization}

	if b.SourceRef != nil {
		source, err := g.createSource(b.SourceRef, b.Name)
		if err != nil {
			return nil, errors.ResourceValidationError("Bundle", b.Name, "source",
				"failed to create source", err)
		}
		if source != nil {
			resources = append(resources, source)
		}
	}

	return resources, nil
}

// kustomizationForBundle creates a Flux Kustomization resource from a bundle,
// with spec.path set to path. It is named by the bundle's KustomizationName,
// or its Name without one (Bundle.UnitName), and names the bundles it refers
// to the same way: each umbrella child in a health check, each DependsOn
// bundle in spec.dependsOn. An empty Interval takes g.DefaultInterval and an empty Timeout or
// RetryInterval leaves the field unset; a non-empty value that does not parse
// is an error, never a silent fallback. Bundle.Validate reports the same
// error earlier; checking here as well covers callers that generate without
// validating first. A value that parses and that Flux does not take, and a
// DefaultInterval of that kind, is refused here alone (parseBundleDuration,
// checkDefaultInterval).
//
// With checkNames, the names this Kustomization is written with are checked
// with stack.ValidateKustomizationName (checkKustomizationName): the bundle's
// own name in effect, and that of the other bundles the Kustomization names,
// each umbrella child, written as a health check, and each DependsOn bundle,
// written as a dependency. The 63-character limit is checked nowhere but in
// this package: it is Flux's, so Bundle.Validate and stack.ValidateCluster
// accept a longer name, which another engine can deliver. GenerateForBundle
// asks for the check: it returns this Kustomization as it is and builds none
// of the ones it refers to, so a reference to a name Flux cannot reconcile
// would otherwise be returned unchecked. generateForUnit does not: what it
// returns is named after the unit's first bundle and refers to units, so it
// checks those names itself. A NamedDependsOn entry is a caller-supplied
// reference that need not name a bundle kure builds, and is not checked.
// The error names the bundle by its path (Bundle.GetPath), which for an
// umbrella child of a walked cluster holds its umbrella's. path is the
// caller's, so no directory rule applies to the name here.
func (g *ResourceGenerator) kustomizationForBundle(b *stack.Bundle, path string, checkNames bool) (client.Object, error) {
	if checkNames {
		if err := checkKustomizationName(b); err != nil {
			return nil, err
		}
	}

	interval := g.DefaultInterval
	if b.Interval != "" {
		d, err := parseBundleDuration(b, "interval", b.Interval)
		if err != nil {
			return nil, err
		}
		interval = d
	} else if err := checkDefaultInterval("ResourceGenerator", g.DefaultInterval); err != nil {
		return nil, err
	}

	// Prune is a declared tri-state input, passed through untouched. An unset
	// Prune emits prune: false — see pruneValue for why nil cannot mean "leave
	// the key out".

	kust := &kustv1.Kustomization{
		TypeMeta: metav1.TypeMeta{
			APIVersion: kustv1.GroupVersion.String(),
			Kind:       "Kustomization",
		},
		// Copies: the Kustomization is the caller's to edit, and shares no
		// map with the bundle (go-kure/kure#1082).
		ObjectMeta: metav1.ObjectMeta{
			Name:        b.UnitName(),
			Namespace:   g.DefaultNamespace,
			Labels:      maps.Clone(b.Labels),
			Annotations: maps.Clone(b.Annotations),
		},
		Spec: kustv1.KustomizationSpec{
			Interval: metav1.Duration{Duration: interval},
			Path:     path,
			Prune:    pruneValue(b.Prune),
			Wait:     g.waitFor(b.Wait),
		},
	}

	// The service account is the bundle's own, an umbrella's not passed to
	// its children; unset leaves the field out. Bundle.Validate refuses a
	// name no ServiceAccount can have; GenerateForBundle is reached without it.
	if b.ServiceAccountName != "" {
		if err := stack.ValidateServiceAccountName(b.ServiceAccountName); err != nil {
			return nil, errors.ResourceValidationError("Bundle", b.GetPath(), "serviceAccountName", err.Error(), nil)
		}
		kust.Spec.ServiceAccountName = b.ServiceAccountName
	}

	// Set timeout if specified
	if b.Timeout != "" {
		d, err := parseBundleDuration(b, "timeout", b.Timeout)
		if err != nil {
			return nil, err
		}
		kust.Spec.Timeout = &metav1.Duration{Duration: d}
	}

	// Set retry interval if specified
	if b.RetryInterval != "" {
		d, err := parseBundleDuration(b, "retryInterval", b.RetryInterval)
		if err != nil {
			return nil, err
		}
		kust.Spec.RetryInterval = &metav1.Duration{Duration: d}
	}

	// Set force if specified
	if b.Force != nil {
		kust.Spec.Force = *b.Force
	}

	// Set suspend if specified
	if b.Suspend != nil {
		kust.Spec.Suspend = *b.Suspend
	}

	// Set source reference
	if b.SourceRef != nil {
		kust.Spec.SourceRef = kustv1.CrossNamespaceSourceReference{
			Kind: b.SourceRef.Kind,
			Name: b.SourceRef.Name,
		}
		if b.SourceRef.Namespace != "" {
			kust.Spec.SourceRef.Namespace = b.SourceRef.Namespace
		}
	}

	// Umbrella bundles: prepend an auto HealthCheck for each child
	// Kustomization, so the umbrella is Ready only when every child is.
	// User-supplied HealthChecks are appended AFTER the auto entries.
	//
	// With Wait true none is written: upstream documents that "when enabled,
	// the HealthChecks are ignored" (kustomize-controller
	// api/v1/kustomization_types.go:175-176), so the entries would make
	// nothing wait in any placement. The placement is not consulted: where the
	// umbrella's own build applies the children's Kustomizations, its wait
	// covers them; where it does not, Wait unset or false is what makes the
	// entries take effect. Each child's name is checked either way: the
	// child's own Kustomization is written with it. Under UmbrellasDoNotWait
	// none is written either: an umbrella does not wait (R1). Nor under
	// OmitUmbrellaChildHealthChecks, the caller's choice.
	if len(b.Children) > 0 {
		b.InitializeUmbrella()
		for _, child := range b.Children {
			if child == nil {
				continue
			}
			if checkNames {
				if err := checkKustomizationName(child); err != nil {
					return nil, err
				}
			}
			if kust.Spec.Wait || g.UmbrellasDoNotWait || g.OmitUmbrellaChildHealthChecks {
				continue
			}
			kust.Spec.HealthChecks = append(kust.Spec.HealthChecks, metaapi.NamespacedObjectKindReference{
				APIVersion: kustv1.GroupVersion.String(),
				Kind:       "Kustomization",
				Name:       child.UnitName(),
				Namespace:  g.DefaultNamespace,
			})
		}
	}

	// Append user-specified health checks. For umbrella bundles, these come
	// AFTER the auto entries emitted above.
	for _, hc := range b.HealthChecks {
		kust.Spec.HealthChecks = append(kust.Spec.HealthChecks, metaapi.NamespacedObjectKindReference{
			APIVersion: hc.APIVersion,
			Kind:       hc.Kind,
			Name:       hc.Name,
			Namespace:  hc.Namespace,
		})
	}

	// Apply patches
	for _, p := range b.Patches {
		kust.Spec.Patches = append(kust.Spec.Patches, fluxPatch(p))
	}

	// Apply postBuild variable substitution
	kust.Spec.PostBuild = fluxPostBuild(b.PostBuild)

	// Add dependencies
	for i, dep := range b.DependsOn {
		// Bundle.Validate refuses a nil entry; GenerateForBundle is reached
		// without it.
		if dep == nil {
			return nil, errors.ResourceValidationError("Bundle", b.GetPath(), "dependsOn",
				fmt.Sprintf("dependency at index %d is nil", i), nil)
		}
		if checkNames {
			if err := checkKustomizationName(dep); err != nil {
				return nil, err
			}
		}
		kust.Spec.DependsOn = append(kust.Spec.DependsOn, kustv1.DependencyReference{
			Name: dep.UnitName(),
		})
	}
	for _, name := range b.NamedDependsOn {
		kust.Spec.DependsOn = append(kust.Spec.DependsOn, kustv1.DependencyReference{
			Name: name,
		})
	}

	return kust, nil
}

// fluxPatch returns a bundle's patch as a Flux Kustomization holds it in
// spec.patches.
func fluxPatch(p stack.Patch) kustomize.Patch {
	patch := kustomize.Patch{Patch: p.Patch}
	if p.Target != nil {
		patch.Target = &kustomize.Selector{
			Group:              p.Target.Group,
			Version:            p.Target.Version,
			Kind:               p.Target.Kind,
			Name:               p.Target.Name,
			Namespace:          p.Target.Namespace,
			LabelSelector:      p.Target.LabelSelector,
			AnnotationSelector: p.Target.AnnotationSelector,
		}
	}
	return patch
}

// fluxPostBuild returns a bundle's postBuild substitution as a Flux
// Kustomization holds it in spec.postBuild, or nil when the bundle sets none.
// It is a copy: each Kustomization it is written into (the bundle's own, and
// under FluxIntegratedPerLayout that of each layout of its applications) holds
// its own.
func fluxPostBuild(pb *stack.PostBuild) *kustv1.PostBuild {
	if pb == nil {
		return nil
	}
	out := &kustv1.PostBuild{}
	if len(pb.Substitute) > 0 {
		out.Substitute = maps.Clone(pb.Substitute)
	}
	for _, ref := range pb.SubstituteFrom {
		out.SubstituteFrom = append(out.SubstituteFrom, kustv1.SubstituteReference{
			Kind:     ref.Kind,
			Name:     ref.Name,
			Optional: ref.Optional,
		})
	}
	return out
}

// checkKustomizationName refuses a bundle whose name in effect
// (Bundle.UnitName) cannot be a Flux Kustomization's
// (stack.ValidateKustomizationName), naming the bundle by its path and the
// field that holds that name: kustomizationName when it is set, name
// otherwise. A Name over the limit next to a KustomizationName within it is
// accepted: the Name is then no Kustomization's.
func checkKustomizationName(b *stack.Bundle) error {
	if err := stack.ValidateKustomizationName(b.UnitName()); err != nil {
		field := "name"
		if b.KustomizationName != "" {
			field = "kustomizationName"
		}
		return errors.ResourceValidationError("Bundle", b.GetPath(), field, err.Error(), nil)
	}
	return nil
}

// rendersBundleNamed reports whether ix renders a bundle with that Name: a
// DependsOn bundle with it resolves to that bundle's unit
// (layout.OriginIndex.UnitName), any other keeps its own name.
func rendersBundleNamed(ix *layout.OriginIndex, name string) bool {
	return slices.ContainsFunc(ix.Bundles(), func(b *stack.Bundle) bool { return b.Name == name })
}

// parseBundleDuration parses one of a bundle's duration fields, returning a
// validation error that names the field and the rejected value. A value that
// parses is then held to what Flux takes in a Kustomization (fluxDuration):
// a negative one, or a positive one under a millisecond, is refused here,
// naming the bundle by its path, where the API server would refuse the
// Kustomization.
// Bundle.Validate does not make that second check: it is Flux's rule, and
// another engine refuses nothing for it.
func parseBundleDuration(b *stack.Bundle, field, value string) (time.Duration, error) {
	d, err := time.ParseDuration(value)
	if err != nil {
		return 0, errors.ResourceValidationError("Bundle", b.Name, field,
			fmt.Sprintf("%s %q is not a valid duration", field, value), err)
	}
	if written, ok := fluxDuration(d); !ok {
		return 0, errors.ResourceValidationError("Bundle", b.GetPath(), field,
			durationRefusal(field, value, "", written), nil)
	}
	return d, nil
}

// createKustomizationForLayout creates a Flux Kustomization CR named name for a
// ManifestLayout child in FluxIntegratedPerLayout mode. spec.path is
// ml.FullRepoPath(); spec.dependsOn is dependsOn, the Kustomization names the
// layout integrator resolved from ml.DependsOn and, for a node layout, from
// the node's DependsOn (layoutDependsOn).
//
// settings are the interval, prune, force, suspend, wait, timeout, retry
// interval, labels, annotations, postBuild substitution and service account in
// effect on it: the layout's own over those of the bundle that holds its
// application (the substitution and the account are the bundle's alone), and
// for interval and prune the generator's where neither sets one
// (integratedPlacement.layoutSettings). A tree whose layouts and bundles set
// none of interval, prune, force, suspend and postBuild therefore gets the
// Kustomization it got before those were read (go-kure/kure#1021).
//
// It is created without patches: which of the holding bundle's patches it
// takes depends on what its build holds, which is known once every
// Kustomization is placed (integratedPlacement.placeBundlePatches).
//
// It gets no health checks: wait is its readiness setting, and with wait Flux
// ignores health checks.
func (g *ResourceGenerator) createKustomizationForLayout(
	name string,
	ml *layout.ManifestLayout,
	sourceRef kustv1.CrossNamespaceSourceReference,
	dependsOn []string,
	settings layoutSettings,
) *kustv1.Kustomization {
	kust := &kustv1.Kustomization{
		TypeMeta: metav1.TypeMeta{
			APIVersion: kustv1.GroupVersion.String(),
			Kind:       "Kustomization",
		},
		ObjectMeta: metav1.ObjectMeta{
			Name:        name,
			Namespace:   g.DefaultNamespace,
			Labels:      settings.labels,
			Annotations: settings.annotations,
		},
		Spec: kustv1.KustomizationSpec{
			Interval:           metav1.Duration{Duration: settings.interval},
			Path:               ml.FullRepoPath(),
			Prune:              settings.prune,
			SourceRef:          sourceRef,
			Wait:               settings.wait,
			Timeout:            settings.timeout,
			RetryInterval:      settings.retryInterval,
			Force:              settings.force,
			Suspend:            settings.suspend,
			PostBuild:          settings.postBuild,
			ServiceAccountName: settings.serviceAccountName,
		},
	}
	for _, dep := range dependsOn {
		kust.Spec.DependsOn = append(kust.Spec.DependsOn,
			kustv1.DependencyReference{Name: dep})
	}
	return kust
}

// createSource creates a Flux source resource based on the source reference.
// When the SourceRef has a URL, the corresponding source CRD is created.
// When URL is empty, only a reference is used (the source already exists in the cluster).
func (g *ResourceGenerator) createSource(ref *stack.SourceRef, name string) (client.Object, error) {
	if ref.URL == "" {
		return nil, nil
	}

	namespace := ref.Namespace
	if namespace == "" {
		namespace = g.DefaultNamespace
	}

	// A generated source's interval is the generator's, held to what Flux
	// takes like every interval this package writes (checkDefaultInterval).
	switch ref.Kind {
	case "GitRepository":
		if err := checkDefaultInterval("ResourceGenerator", g.DefaultInterval); err != nil {
			return nil, err
		}
		gr := pubfluxcd.CreateGitRepository(ref.Name, namespace)
		gr.Spec.URL = ref.URL
		gr.Spec.Interval = metav1.Duration{Duration: g.DefaultInterval}
		if ref.Branch != "" {
			pubfluxcd.SetGitRepositoryReference(gr, &sourcev1.GitRepositoryRef{Branch: ref.Branch})
		} else if ref.Tag != "" {
			pubfluxcd.SetGitRepositoryReference(gr, &sourcev1.GitRepositoryRef{Tag: ref.Tag})
		}
		return gr, nil
	case "OCIRepository":
		if err := checkDefaultInterval("ResourceGenerator", g.DefaultInterval); err != nil {
			return nil, err
		}
		or := pubfluxcd.CreateOCIRepository(ref.Name, namespace)
		or.Spec.URL = ref.URL
		or.Spec.Interval = &metav1.Duration{Duration: g.DefaultInterval}
		if ref.Tag != "" {
			pubfluxcd.SetOCIRepositoryReference(or, &sourcev1.OCIRepositoryRef{Tag: ref.Tag})
		}
		return or, nil
	default:
		return nil, errors.NewValidationError("kind", ref.Kind, "SourceRef", slices.Clone(derivedSourceKinds))
	}
}

// derivedSourceKinds are the kinds createSource derives a Source for.
var derivedSourceKinds = []string{"GitRepository", "OCIRepository"}

// GetName returns the name of this resource generator.
func (g *ResourceGenerator) GetName() string {
	return "FluxCD Resource Generator"
}

// GetVersion returns the version of this resource generator.
func (g *ResourceGenerator) GetVersion() string {
	return "v1.0.0"
}

// checkOwnUnitName refuses a DependsOn bundle or an umbrella child that would
// get b's own Kustomization name (Bundle.UnitName), two children that would
// get one name, b itself among its Children, and b itself or its name among
// its own dependencies or, as a Flux Kustomization in the generator's
// namespace and unless b.Wait is true, its health checks. A longer cycle of
// Children is Bundle.Validate's to refuse. The cluster and layout entry
// points have layout.IndexOrigins refuse two rendered bundles with one name
// and drop a unit's reference to itself; GenerateForBundle has no index, and
// without this check it would emit a Kustomization that depends on or waits
// for itself.
func (g *ResourceGenerator) checkOwnUnitName(b *stack.Bundle) error {
	refuse := func(field string, first, second *stack.Bundle) error {
		return errors.ResourceValidationError("Bundle", b.Name, field,
			fmt.Sprintf("bundles %q and %q would both get a Flux Kustomization named %q: that name, the bundle's KustomizationName or else its Name, must be unique",
				first.GetPath(), second.GetPath(), first.UnitName()), nil)
	}
	own := func(field, list string) error {
		return errors.ResourceValidationError("Bundle", b.Name, field,
			fmt.Sprintf("bundle %q names its own Flux Kustomization %q in %s: the Kustomization would depend on itself",
				b.GetPath(), b.UnitName(), list), nil)
	}
	for _, dep := range b.DependsOn {
		if dep == b {
			return own("dependsOn", "DependsOn")
		}
		if dep != nil && dep.UnitName() == b.UnitName() {
			return refuse("dependsOn", b, dep)
		}
	}
	for _, name := range b.NamedDependsOn {
		if name == b.UnitName() {
			return own("namedDependsOn", "NamedDependsOn")
		}
	}
	for _, hc := range b.HealthChecks {
		// With spec.wait true Flux ignores spec.healthChecks: the check
		// is inert and is written as given.
		if !waitValue(b.Wait) &&
			hc.Kind == "Kustomization" && strings.HasPrefix(hc.APIVersion, kustv1.GroupVersion.Group+"/") &&
			effectiveNS(hc.Namespace, g.DefaultNamespace) == effectiveNS(g.DefaultNamespace, "") &&
			hc.Name == b.UnitName() {
			return errors.ResourceValidationError("Bundle", b.Name, "healthChecks",
				fmt.Sprintf("bundle %q has its own Flux Kustomization %q in HealthChecks: the Kustomization would wait for itself",
					b.GetPath(), b.UnitName()), nil)
		}
	}
	// Before InitializeUmbrella, which follows Children and would not
	// return from a bundle that is its own child.
	if slices.Contains(b.Children, b) {
		return errors.ResourceValidationError("Bundle", b.Name, "children",
			fmt.Sprintf("bundle %q lists itself in Children: an umbrella cannot be its own child", b.Name), nil)
	}
	if len(b.Children) > 0 {
		b.InitializeUmbrella()
	}
	children := make(map[string]*stack.Bundle, len(b.Children))
	for _, child := range b.Children {
		if child == nil {
			continue
		}
		if child.UnitName() == b.UnitName() {
			return refuse("children", b, child)
		}
		if first, ok := children[child.UnitName()]; ok && first != child {
			return refuse("children", first, child)
		}
		children[child.UnitName()] = child
	}
	return nil
}
