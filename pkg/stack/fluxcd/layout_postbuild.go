package fluxcd

import (
	"context"
	"fmt"
	"path"
	"reflect"
	"slices"
	"strings"

	kustv1 "github.com/fluxcd/kustomize-controller/api/v1"
	fluxkustomize "github.com/fluxcd/pkg/kustomize"
	apivalidation "k8s.io/apimachinery/pkg/api/validation"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/util/validation/field"
	"sigs.k8s.io/kustomize/api/provider"
	"sigs.k8s.io/kustomize/api/resource"

	"github.com/go-kure/kure/internal/kustomizeschema"
	"github.com/go-kure/kure/pkg/errors"
	"github.com/go-kure/kure/pkg/stack/layout"
)

// substituteOptOut is the key of Flux's opt-out from postBuild substitution:
// an object whose label or annotation of that key is "disabled" is applied
// as built, without substitution (fluxcd/pkg/kustomize, SubstituteVariables).
const substituteOptOut = "kustomize.toolkit.fluxcd.io/substitute"

// optOutRemedy ends keepEmbeddedPostBuild's refusal; its %s takes the other
// fields the parents' substitution changes.
const optOutRemedy = "remove the ${...} expressions from its %s (written from the bundle's labels and annotations and the layout's path), or the ${...} expressions and escapes ($${...}) from the bundle's patches and postBuild substitute values"

// keepEmbeddedPostBuild keeps the postBuild and the patches of each per-layout
// Kustomization this pass created as they were written, through the build of
// the Kustomization that applies it (go-kure/kure#1021). A per-layout
// Kustomization is a resource of its parent's build, and Flux's postBuild
// substitution of that build runs over everything it applies, this
// Kustomization's own postBuild and patches among it, before this
// Kustomization reads them.
//
// The substitution of every Kustomization this pass placed or kept whose build
// holds the per-layout one is run over it as Flux's own, offline
// (parentSubstitution), and those runs together decide:
//
//   - when none changes the postBuild or the patches, the Kustomization is
//     written as before;
//   - when one changes either and none changes another field, the
//     Kustomization gets Flux's opt-out annotation, so that every build
//     holding it applies it as written; the integration is refused when its
//     annotations with the opt-out are more than the API accepts;
//   - when one changes either and one, the same or another, changes another
//     field as well (a label, an annotation, the path), the integration is
//     refused: the opt-out would drop that substitution, which the parent's
//     build has made until now, without a word.
//
// Any change to the postBuild or the patches counts. The Kustomization
// substitutes what its patches write with its own vars, over the serialized
// objects, after the patches are applied: what a patch the parent substituted
// first comes to there depends on those objects (one may carry the opt-out
// itself, and a value's YAML type is read from the object, not from the
// patch), so no reading of the patches alone tells that it comes to the same.
// With the opt-out the Kustomization applies its postBuild and patches as if
// no parent had run.
//
// A Kustomization that carries neither a postBuild nor patches is not read,
// and neither is one an earlier integration placed and this pass kept: that
// one is left as it is.
func (p *integratedPlacement) keepEmbeddedPostBuild(top *layout.ManifestLayout) error {
	if !p.perLayout {
		return nil
	}
	var children []patchBuild
	for _, b := range p.patchOrder {
		for _, build := range p.patchBuilds[b].layouts {
			if build.cr != nil && (build.cr.Spec.PostBuild != nil || len(build.cr.Spec.Patches) > 0) {
				children = append(children, build)
			}
		}
	}
	if len(children) == 0 {
		return nil
	}
	layoutAt, crs, err := p.indexGenerated(top)
	if err != nil {
		return err
	}
	kustomizeschema.Parse()
	rf := provider.NewDefaultDepProvider().GetResourceFactory()
	for _, child := range children {
		// own and other gather over every Kustomization whose build holds the
		// child: the opt-out drops the substitution of each, so one that
		// changes only its postBuild or patches and another that changes only
		// another field are refused as one that changes both. No tree the
		// writers accept has two: the integration places every layout
		// PerLayout (setPlacement), so a build holds its own directory and
		// the AppFileSingle files in it, which hold no child layouts; no two
		// layouts share a directory (both checked by the writers before they
		// write); and each layout has one Kustomization, since add keeps one
		// already there only at the generated one's host and spec.path.
		var own, other []string
		var ownBy, otherBy *kustv1.Kustomization
		for _, k := range crs {
			if k.Spec.PostBuild == nil {
				continue
			}
			b := layoutAt[path.Clean(k.Spec.Path)]
			if b == nil || !slices.ContainsFunc(buildScope(b), func(l *layout.ManifestLayout) bool { return holds(l, child.cr) }) {
				continue
			}
			kOwn, kOther, err := parentSubstitution(p.context(), rf, k, child.cr)
			if err != nil {
				return errors.Wrapf(err, "Flux Kustomization %q (spec.path %q) builds Flux Kustomization %q, of layout %q, and its postBuild substitution fails on it",
					k.Name, k.Spec.Path, child.name, child.layout.FullRepoPath())
			}
			if len(kOwn) > 0 && ownBy == nil {
				ownBy = k
			}
			if len(kOther) > 0 && otherBy == nil {
				otherBy = k
			}
			for _, f := range kOwn {
				if !slices.Contains(own, f) {
					own = append(own, f)
				}
			}
			for _, f := range kOther {
				if !slices.Contains(other, f) {
					other = append(other, f)
				}
			}
		}
		if ownBy != nil && otherBy == ownBy {
			return errors.Errorf("Flux Kustomization %q (spec.path %q) builds Flux Kustomization %q, of layout %q, and its postBuild substitution changes what the latter applies to its own build (%s) as well as its %s: Flux's opt-out from the substitution would keep the first as written and drop the second, which the build substitutes today; "+optOutRemedy,
				otherBy.Name, otherBy.Spec.Path, child.name, child.layout.FullRepoPath(), strings.Join(own, " and "), strings.Join(other, ", "), strings.Join(other, ", "))
		}
		if ownBy != nil && otherBy != nil {
			return errors.Errorf("Flux Kustomizations %q (spec.path %q) and %q (spec.path %q) both build Flux Kustomization %q, of layout %q, and their postBuild substitutions change what the latter applies to its own build (%s) as well as its %s: Flux's opt-out from the substitution would keep the postBuild and patches as written and drop the substitution of the other fields, which those builds make today; "+optOutRemedy,
				ownBy.Name, ownBy.Spec.Path, otherBy.Name, otherBy.Spec.Path, child.name, child.layout.FullRepoPath(), strings.Join(own, " and "), strings.Join(other, ", "), strings.Join(other, ", "))
		}
		if ownBy != nil {
			annotations := child.cr.GetAnnotations()
			if annotations == nil {
				annotations = map[string]string{}
			}
			annotations[substituteOptOut] = fluxkustomize.DisabledValue
			// The layout's annotations were checked before the opt-out was
			// added (layoutMetadata); with it they can pass the total size
			// the API accepts, which the parent's build would then fail on.
			if errs := apivalidation.ValidateAnnotations(annotations, field.NewPath("metadata", "annotations")); len(errs) > 0 {
				return errors.ResourceValidationError("ManifestLayout", child.layout.FullRepoPath(), "annotations",
					fmt.Sprintf("the annotations of the layout's Flux Kustomization %q, with Flux's opt-out from the substitution (%s: %s) that Flux Kustomization %q (spec.path %q) makes it need, are not what the Kubernetes API accepts: %v; shorten the layout's or the bundle's annotations",
						child.name, substituteOptOut, fluxkustomize.DisabledValue, ownBy.Name, ownBy.Spec.Path, errs.ToAggregate()), nil)
			}
			child.cr.SetAnnotations(annotations)
		}
	}
	return nil
}

// parentSubstitution runs Flux's postBuild substitution with k's vars over
// child, a Kustomization in k's build, as Flux's own in dry-run mode, which
// reads no cluster: a var only substituteFrom sets is substituted with
// nothing. It returns the fields it changes by their path below the object's
// top ("metadata.labels", "spec.path"; "kind" for a top-level value), in
// order: own those of child's postBuild and patches, other every other field
// it changes. An object Flux's opt-out excludes changes nothing.
func parentSubstitution(ctx context.Context, rf *resource.Factory, k, child *kustv1.Kustomization) (own, other []string, err error) {
	content, err := comparableContent(child)
	if err != nil {
		return nil, nil, err
	}
	before, after, err := substituteOnce(ctx, rf, k, content)
	if err != nil || after == nil {
		return nil, nil, err
	}
	for _, f := range fieldPaths(before, after) {
		if reflect.DeepEqual(fieldAt(before, f), fieldAt(after, f)) {
			continue
		}
		if f == "spec.postBuild" || f == "spec.patches" {
			own = append(own, f)
		} else {
			other = append(other, f)
		}
	}
	return own, other, nil
}

// substituteOnce runs k's postBuild substitution, offline, over content. It
// returns content as read, and as substituted, which is nil when Flux's
// opt-out excludes the object; with no vars and no substituteFrom it is
// content unchanged.
func substituteOnce(ctx context.Context, rf *resource.Factory, k *kustv1.Kustomization, content map[string]any) (before, after map[string]any, err error) {
	res, err := rf.FromMap(content)
	if err != nil {
		return nil, nil, errors.Wrap(err, "read the object")
	}
	before, err = res.Map()
	if err != nil {
		return nil, nil, errors.Wrap(err, "read the object")
	}
	kust, err := runtime.DefaultUnstructuredConverter.ToUnstructured(k)
	if err != nil {
		return nil, nil, errors.Wrap(err, "convert the Kustomization to unstructured")
	}
	opts := []fluxkustomize.SubstituteOption{fluxkustomize.SubstituteWithDryRun(true)}
	if len(k.Spec.PostBuild.SubstituteFrom) > 0 {
		opts = append(opts, fluxkustomize.SubstituteWithAlways(true))
	}
	out, err := fluxkustomize.SubstituteVariables(ctx, nil, unstructured.Unstructured{Object: kust}, res, opts...)
	if err != nil {
		return nil, nil, errors.Wrap(err, "substitute the variables")
	}
	if out == nil {
		return before, nil, nil
	}
	after, err = out.Map()
	if err != nil {
		return nil, nil, errors.Wrap(err, "read the substituted object")
	}
	return before, after, nil
}

// fieldPaths lists, in order, the fields of two objects' content: the keys of a
// map at the top joined to that map's own keys, and every other top-level key
// alone.
func fieldPaths(a, b map[string]any) []string {
	var out []string
	for _, key := range unionKeys(a, b) {
		am, aIsMap := a[key].(map[string]any)
		bm, bIsMap := b[key].(map[string]any)
		if (aIsMap || a[key] == nil) && (bIsMap || b[key] == nil) && (aIsMap || bIsMap) {
			for _, sub := range unionKeys(am, bm) {
				out = append(out, key+"."+sub)
			}
			continue
		}
		out = append(out, key)
	}
	return out
}

// unionKeys is the sorted union of a's and b's keys.
func unionKeys(a, b map[string]any) []string {
	var keys []string
	for k := range a {
		keys = append(keys, k)
	}
	for k := range b {
		if _, ok := a[k]; !ok {
			keys = append(keys, k)
		}
	}
	slices.Sort(keys)
	return keys
}

// fieldAt is the value at f, a path fieldPaths returned, in content.
func fieldAt(content map[string]any, f string) any {
	top, sub, nested := strings.Cut(f, ".")
	if !nested {
		return content[top]
	}
	m, _ := content[top].(map[string]any)
	return m[sub]
}
