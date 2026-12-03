package fluxcd_test

import (
	"context"
	"testing"

	kustv1 "github.com/fluxcd/kustomize-controller/api/v1"
	"github.com/fluxcd/pkg/apis/kustomize"

	"github.com/go-kure/kure/pkg/stack"
	fluxstack "github.com/go-kure/kure/pkg/stack/fluxcd"
)

// A context that goes done while the integration builds the tree to judge a
// kept node Kustomization or an umbrella (go-kure/kure#1394). The build's own
// error is dropped on purpose (go-kure/kure#1258), so without a check of the
// context after it a stop reads as a tree that does not build, and the
// caller gets a refusal about the tree in place of its own stop.
func TestContextEveryCheckIsHonoured_TreeSnapshot(t *testing.T) {
	// The kept apps names platform with a plain entry, and carries a patch that
	// names nothing the build holds: the build of the tree shows the entry
	// still plain, so the integration is admitted, and it needs that build to
	// say so (keptNodeReadiness).
	t.Run("a kept node under a patch", func(t *testing.T) {
		build := keptApps(&stack.Node{Name: "cert-manager", Bundle: srBundle("cert-manager", cmApp("cert-manager-app"))})
		sweepEveryCheck(t, 20, func(ctx context.Context) error {
			rules := perLayoutNodeOnly()
			ml, c := keptIn(t, build, rules, "apps", "typed", func(k *kustv1.Kustomization) {
				k.Spec.DependsOn = []kustv1.DependencyReference{exprDep("prod-platform-node", "")}
				k.Spec.Patches = []kustomize.Patch{toAddReadyExpr("nothing-is-named-this")}
			}, nil)
			return fluxstack.NewLayoutIntegrator(fluxstack.NewResourceGenerator()).IntegrateWithLayoutContext(ctx, ml, c, rules)
		})
	})

	// The kept apps names the leaves a and b of the umbrella p and carries the
	// same patch, so the tree holds an umbrella, which umbrellasDoNotWait
	// judges against the build of the tree as it stands, and a patch, which
	// makes the entries it kept read that build (provenHave).
	t.Run("an umbrella under UmbrellasDoNotWait", func(t *testing.T) {
		build := keptApps(&stack.Node{Name: "p", Bundle: srBundle("p", objApp("a-app", handWritten("a")), objApp("b-app", handWritten("b", "a")))})
		sweepEveryCheck(t, 31, func(ctx context.Context) error {
			rules := perLayoutNodeOnly()
			ml, c := keptIn(t, build, rules, "apps", "typed", func(k *kustv1.Kustomization) {
				k.Spec.DependsOn = []kustv1.DependencyReference{{Name: "a"}, {Name: "b"}}
				k.Spec.Patches = []kustomize.Patch{toAddReadyExpr("nothing-is-named-this")}
			}, nil)
			return fluxstack.NewLayoutIntegrator(noWaitGenerator()).IntegrateWithLayoutContext(ctx, ml, c, rules)
		})
	})
}
