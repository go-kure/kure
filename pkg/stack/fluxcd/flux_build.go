package fluxcd

import (
	"context"
	"encoding/json"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"

	kustv1 "github.com/fluxcd/kustomize-controller/api/v1"
	"github.com/fluxcd/pkg/envsubst"
	fluxkustomize "github.com/fluxcd/pkg/kustomize"
	securefs "github.com/fluxcd/pkg/kustomize/filesys"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	utiljson "k8s.io/apimachinery/pkg/util/json"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/kustomize/api/krusty"
	"sigs.k8s.io/kustomize/api/provider"
	"sigs.k8s.io/kustomize/api/resmap"
	"sigs.k8s.io/kustomize/api/resource"
	kusttypes "sigs.k8s.io/kustomize/api/types"
	"sigs.k8s.io/kustomize/kyaml/filesys"
	kyaml "sigs.k8s.io/kustomize/kyaml/yaml"

	"github.com/go-kure/kure/internal/kustomizeschema"
	"github.com/go-kure/kure/pkg/errors"
	kio "github.com/go-kure/kure/pkg/io"
	"github.com/go-kure/kure/pkg/stack/layout"
)

// treeBuilds builds Flux Kustomizations of one layout tree as
// kustomize-controller v1.10.1 builds them (go-kure/kure#1094): Flux's
// generator writes the Kustomization's patches, components, name prefix and
// suffix and target namespace into the kustomization.yaml of its spec.path
// (internal/controller/kustomization_controller.go:799-803), and kustomize
// builds that directory with Flux's options (:850, fluxcd/pkg/kustomize
// v1.44.0 kustomize_generator.go:661-711). The tree is written once, on the
// first build, by WriteToDisk into a temporary directory that close removes;
// a spec.path is a directory of that tree, as the source of the tree's
// Kustomizations holds it.
//
// The definitions of kustomize's schema are checked twice per tree, not per
// build (go-kure/kure#1166): before the first build, and by finish once the
// builds are done, so a definition added between two builds refuses the tree
// too. A definition added and removed again between the checks is not seen.
// That holds for the tree newBuiltViews reads, which calls finish. The tree
// laterPatchRefusal builds only names a patch in a refusal that already stands,
// and never calls finish: a build of it that is not read is not the error the
// refusal compares with, so the refusal stays as it was. The scope of each kind
// a build loads or makes is checked in that build (builtInScopes).
type treeBuilds struct {
	root    *layout.ManifestLayout
	dir     string
	err     error
	written bool

	// definitionsChecked is whether the first build checked the definitions
	// of kustomize's schema, and definitionsErr what it found.
	definitionsChecked bool
	definitionsErr     error

	// ran holds the key of each Kustomization a build ran for, in order, once:
	// the builds finish names when it refuses the tree.
	ran []string
}

func newTreeBuilds(root *layout.ManifestLayout) *treeBuilds {
	return &treeBuilds{root: root}
}

// close removes the directory the tree was written into, if any.
func (b *treeBuilds) close() {
	if b.dir != "" {
		_ = os.RemoveAll(b.dir)
		b.dir = ""
	}
}

// tree writes the tree on first use and returns the directory it is in.
func (b *treeBuilds) tree() (string, error) {
	if b.written {
		return b.dir, b.err
	}
	b.written = true
	dir, err := os.MkdirTemp("", "kure-flux-build-")
	if err != nil {
		b.err = errors.Wrap(err, "make a directory to build the tree in")
		return "", b.err
	}
	b.dir = dir
	if err := b.root.WriteToDisk(dir); err != nil {
		b.err = errors.Wrap(err, "the tree cannot be written, so what its Flux Kustomizations apply cannot be built")
	}
	return b.dir, b.err
}

// fluxBuildMu holds one build at a time: kustomize-controller's builds take
// one lock too (kustomize_generator.go:647-648, :685-687), and a build here
// writes the kustomization.yaml of a directory another build may read.
var fluxBuildMu sync.Mutex

// build returns the objects k's build makes, in the order kustomize emits
// them, each as the unstructured object the build holds. It is
// kustomize-controller's build, kustomize with fluxcd/pkg/kustomize's Build
// options under one lock, but for SOPS decryption, which reads keys from the
// cluster, for that Build's reset of kustomize's global OpenAPI schema
// around the build (kustomize_generator.go:706-707), and for any fetch: an
// integration never reaches the network (go-kure/kure#1168). The reset
// writes the schema that every other kustomize caller in the process reads
// without a lock, so two integrations, or one beside any other use of
// kustomize, would race. It matters only where the schema is not kustomize's
// built-in one: the build is not read, with an unreadBuild, when another use
// of kustomize in the process set the schema or added or changed definitions
// of it (builtInDefinitions, once per tree, and finish, which refuses the tree
// with an unreadBuild naming the builds: go-kure/kure#1166), or when the build reads a kustomization file that sets
// openapi (a component a layout's extra files write may). Nor is a build read
// that reads a file naming a remote reference, a Git repository or an http(s)
// URL kustomize-controller fetches, or a file kure cannot check for one. buildGuard refuses both kinds of file
// before kustomize reads its fields. Nor is a build read that loads, as a
// kustomization, a file that may merge into a Secret (buildGuard.merged), when
// the Kustomization sets spec.decryption or this binary links a kustomize
// other than the audited one (mergeUnread): the merge and the hash of the
// merged Secret's name run inside the build, so otherwise the name is the one
// Flux builds (go-kure/kure#1181). Nor is a build read, when the Kustomization
// sets spec.decryption (decrypts), that reads a file holding a SOPS marker, or
// one it cannot read: Flux decrypts such a file, and what the build names or
// replaces is over what it decrypts to, so no object of the build is read
// (go-kure/kure#1178, #1223). That is every build kure runs: a Kustomization
// with a transform (transformsBuild) or a substitution over a directory that
// generates a ConfigMap (buildsWithKustomize). Like the controller it refuses a built object
// without an apiVersion, kind or name (kustomization_controller.go:855-859).
func (b *treeBuilds) build(k *kustv1.Kustomization) ([]client.Object, error) {
	tree, err := b.tree()
	if err != nil {
		return nil, err
	}
	dir := filepath.Join(tree, filepath.FromSlash(path.Clean(k.Spec.Path)))
	if rel, err := filepath.Rel(tree, dir); err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return nil, errors.Errorf("spec.path %q is outside the tree", k.Spec.Path)
	}
	content, err := runtime.DefaultUnstructuredConverter.ToUnstructured(k)
	if err != nil {
		return nil, errors.Wrap(err, "convert the Kustomization to unstructured")
	}
	kustomizeschema.Parse()
	fluxBuildMu.Lock()
	defer fluxBuildMu.Unlock()
	if err := builtInVersion(); err != nil {
		return nil, unreadBuild{err}
	}
	if err := b.builtInDefinitions(); err != nil {
		return nil, unreadBuild{err}
	}
	if key := crKey(k.Namespace, k.Name); !slices.Contains(b.ran, key) {
		b.ran = append(b.ran, key)
	}
	manifest, kfile, _, err := fluxkustomize.NewGenerator(tree, unstructured.Unstructured{Object: content}).GenerateManifest(dir)
	if err != nil {
		return nil, errors.Wrap(err, "generate the kustomization.yaml of its spec.path")
	}
	restore, err := replaceFile(kfile, manifest)
	if err != nil {
		return nil, err
	}
	defer restore()
	fsys, err := securefs.MakeFsOnDiskSecure(tree)
	if err != nil {
		return nil, errors.Wrap(err, "open the tree")
	}
	guard := newBuildGuard(fsys, tree)
	guard.decrypting = decrypts(k)
	rm, err := kustomizeBuild(guard, dir)
	if guard.unread != nil {
		return nil, unreadBuild{guard.unread}
	}
	if err != nil {
		return nil, errors.Wrap(err, "kustomize build failed")
	}
	if file, ok := guard.merged(); ok {
		if why := mergeUnread(k, readBuildInfo); why != "" {
			return nil, unreadBuild{errors.Errorf("its build loads %s, which may merge into a Secret (a secretGenerator entry with behavior merge, or a generators entry), and %s: kure cannot tell under which name Flux builds the merged Secret", guard.rel(file), why)}
		}
	}
	if err := builtInScopes(rm, guard.kinds); err != nil {
		return nil, unreadBuild{err}
	}
	objs := make([]client.Object, 0, rm.Size())
	for _, res := range rm.Resources() {
		if res.GetName() == "" || res.GetKind() == "" || res.GetApiVersion() == "" {
			return nil, errors.Errorf("failed to decode Kubernetes apiVersion, kind and name from: %v", res.String())
		}
		m, err := jsonContent(res)
		if err != nil {
			return nil, errors.Wrap(err, "read a built object")
		}
		objs = append(objs, &unstructured.Unstructured{Object: m})
	}
	return objs, nil
}

// builtInVersion is nil when kustomize's schema is its default built-in one,
// else why a build is not read: kustomize-controller builds with that schema
// alone.
func builtInVersion() error {
	if v, ok := kustomizeschema.BuiltIn(); !ok {
		return errors.Errorf("kustomize's OpenAPI schema in this process is %q, not its built-in one: another use of kustomize set it, and kustomize-controller builds with the built-in schema, so kure cannot build it as Flux does", v)
	}
	return nil
}

// builtInDefinitions checks the definitions of kustomize's schema once per
// tree, on the first build, and returns that result for every build after it.
// One check costs about 17 ms, and about 110 ms under -race, whose cost is the
// number of reflect operations in the hash (BenchmarkDefinitions in
// internal/kustomizeschema, measured on a 20-thread host), so it is not
// repeated per build.
func (b *treeBuilds) builtInDefinitions() error {
	if !b.definitionsChecked {
		b.definitionsChecked = true
		b.definitionsErr = checkDefinitions("before its first build")
		if b.definitionsErr == nil {
			afterFirstDefinitionsCheck()
		}
	}
	return b.definitionsErr
}

// afterFirstDefinitionsCheck runs once per tree, after the first check of the
// definitions passed. Nothing runs there but a test, which adds a definition
// to see finish refuse the tree.
var afterFirstDefinitionsCheck = func() {}

// finish checks, once the tree's builds are done, that the version and the
// definitions of kustomize's schema are still the built-in ones, and refuses
// the tree if not, with an unreadBuild naming the Kustomizations whose builds
// ran: a definition another use of kustomize added after the first build would
// have changed the builds after it, and the first check did not see it. A
// tree that built nothing, or that the first check already refused, has
// nothing more to refuse. It holds fluxBuildMu, as build does: another tree's
// build may be working on the schema, and kyaml reads it without a lock of its
// own. No caller holds the lock.
func (b *treeBuilds) finish() error {
	if b.definitionsChecked && b.definitionsErr == nil {
		fluxBuildMu.Lock()
		defer fluxBuildMu.Unlock()
		keys := strings.Join(b.ran, ", ")
		if err := builtInVersion(); err != nil {
			return unreadBuild{errors.Wrapf(err, "the schema changed while the tree's builds ran, so none of what they build is read (Flux Kustomizations built: %s)", keys)}
		}
		if err := checkDefinitions("while its builds ran"); err != nil {
			return unreadBuild{errors.Wrapf(err, "none of what the tree's builds make is read (Flux Kustomizations built: %s)", keys)}
		}
	}
	return nil
}

// checkDefinitions is nil when the definitions of kustomize's schema are the
// built-in ones. Another use of kustomize in the process may have added or
// changed some (kyaml's functions that add a schema or definitions, or a write
// through the schema it returns): that leaves the version alone but can change how a field
// merges, so a verdict either way, and kustomize-controller builds with the
// built-in definitions alone. when says at which point of the tree's builds
// the check ran.
func checkDefinitions(when string) error {
	if _, ok := kustomizeschema.Definitions(); !ok {
		return errors.Errorf("the definitions of kustomize's OpenAPI schema in this process are not its built-in ones: another use of kustomize added or changed some %s, and kustomize-controller builds with the built-in definitions, so kure cannot build it as Flux does", when)
	}
	return nil
}

// builtInScopes is nil when kyaml answers the scope of each kind the build
// loaded, and of each kind rm holds, as its built-in schema does. The
// definitions do not show a schema added with paths only: kyaml records from
// the paths of each schema added which kinds are cluster-scoped, and
// kustomize's namespace filter and name references decide on that answer, so a
// kind such a schema names is built without the namespace a Kustomization
// sets, where kustomize-controller's build gives it. The table cannot be
// listed, so each kind is asked, under the lock the build holds
// (go-kure/kure#1166). kustomize reads the scope of a kind as it loads the
// objects, before an overlay may delete them, so the kinds of the objects the
// build ends with are not all it asked about: loaded holds the kinds of every
// file and inline patch the build read (buildGuard.loadedKinds, go-kure/kure#1235).
// A kind only a generator made and an overlay deleted is in neither, and is
// not asked: a generator makes a ConfigMap or a Secret.
func builtInScopes(rm resmap.ResMap, loaded []kindKey) error {
	seen := map[kindKey]bool{}
	ask := func(key kindKey) error {
		if seen[key] {
			return nil
		}
		seen[key] = true
		if !kustomizeschema.ScopeIsBuiltIn(key.apiVersion, key.kind) {
			return errors.Errorf("kyaml's scope of %s %s is not its built-in one: another use of kustomize added a schema with a path for it, and kustomize-controller builds with the built-in schema, so kure cannot build it as Flux does", key.apiVersion, key.kind)
		}
		return nil
	}
	for _, key := range loaded {
		if err := ask(key); err != nil {
			return err
		}
	}
	for _, res := range rm.Resources() {
		if err := ask(kindKey{res.GetApiVersion(), res.GetKind()}); err != nil {
			return err
		}
	}
	return nil
}

// unreadBuild is a build kure does not read, not one that fails: Flux may
// build and apply it, but kure cannot build it as Flux does.
type unreadBuild struct{ error }

// kustomizeBuild builds dir as fluxcd/pkg/kustomize v1.44.0's Build does
// after its schema reset (kustomize_generator.go:682-710): every load
// restriction lifted, plugins disabled, and a kustomize panic returned as an
// error.
func kustomizeBuild(fsys filesys.FileSystem, dir string) (rm resmap.ResMap, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = errors.Errorf("recovered from kustomize build panic: %v", r)
		}
	}()
	return krusty.MakeKustomizer(&krusty.Options{
		LoadRestrictions: kusttypes.LoadRestrictionsNone,
		PluginConfig:     kusttypes.DisabledPluginConfig(),
	}).Run(fsys, dir)
}

// replaceFile writes content to name and returns what puts back the file as
// it was, or removes it when there was none.
func replaceFile(name string, content []byte) (func(), error) {
	before, err := os.ReadFile(name)
	existed := err == nil
	if err != nil && !os.IsNotExist(err) {
		return nil, errors.Wrapf(err, "read %s", name)
	}
	if err := os.WriteFile(name, content, 0o644); err != nil {
		return nil, errors.Wrapf(err, "write %s", name)
	}
	return func() {
		if existed {
			_ = os.WriteFile(name, before, 0o644) //nolint:gosec // G703: name is a file of build's own temporary tree, which build checks spec.path stays in
		} else {
			_ = os.Remove(name)
		}
	}, nil
}

// substituted is one object of a build after k's postBuild substitution:
// the object, whether its namespace or name holds a variable whose value
// only the cluster knows (unknownIdentity), whether the object as written,
// before the substitution, holds "$" or "ENC[" (varies, writtenVaries), and,
// under a substituteFrom, the labels and annotations that say whether the
// apply skips it, as written (writtenLabels, writtenAnnotations;
// skipAsWritten).
type substituted struct {
	obj                               client.Object
	unknownIdentity                   bool
	varies                            bool
	writtenLabels, writtenAnnotations writtenSkip
}

// substituteBuild runs k's postBuild substitution over objs, the objects its
// build makes, as kustomize-controller runs it on each
// (kustomization_controller.go:876-881; fluxcd/pkg/kustomize
// kustomize_varsub.go:114-173): spec.postBuild.substitute, the strategy
// Always only where spec.postBuild.substituteStrategy says so, not strict,
// and Flux's opt-out (kustomize.toolkit.fluxcd.io/substitute: disabled, as a
// label or an annotation, compared exactly) leaving an object as built. It
// runs offline, in dry-run mode, which reads no cluster: a variable
// spec.postBuild.substituteFrom may set is unknown. With a substituteFrom,
// every variable an object references and spec.postBuild.substitute does not
// set is unknown, a default (${var:=default}) included, since the cluster
// may set it:
//
//   - in a Flux Kustomization, or in any object's apiVersion or kind (the
//     object may then be a Flux Kustomization), it is refused, naming the
//     variable: what that Kustomization waits for cannot be read
//     (go-kure/kure#1094, Q2); so is an apiVersion or kind referencing a
//     variable inline sets to more than a name, on an object referencing one
//     it does not, which an inline alias or open quote may move there
//     (refuseUnknownType);
//   - in another object's namespace or name it leaves that object's identity
//     unknown (unknownIdentity); so does a variable elsewhere in the object
//     that an inline YAML anchor and alias carries into its namespace or
//     name, which identityMoves sees by substituting the object again with
//     the variable bound to each of two values and comparing the identity;
//   - in any key at an object's top level, or in an inline value with a line
//     break YAML reads that the object references, it is refused: either may
//     change what the object is at apply (refuseMovedStructure); in any key
//     of its metadata, which may become its labels or annotations, no skip
//     is read from them;
//   - whether the apply skips another object, which kustomize-controller
//     decides on the substituted object (kustomization_controller.go:876-891,
//     :913-927), is read from its kustomize.toolkit.fluxcd.io/ssa and
//     kustomize.toolkit.fluxcd.io/reconcile labels and annotations as
//     written, as main reads them, never as substituted: a skip holds only
//     where the substitution leaves it as written, none beside a key
//     holding a $ (skipAsWritten), and none on an object referencing any
//     variable inline leaves unset, whose text may change around a skip at
//     apply, whatever the cluster's value (a substring of an inline quote
//     with a cluster-set length, say).
//
// objs are as the tree's writers write them to the files Flux reads: built
// from those files, or read through writtenObject (heldBuild). Without a
// postBuild objs is returned as it is.
func substituteBuild(ctx context.Context, k *kustv1.Kustomization, objs []client.Object) ([]substituted, error) {
	out := make([]substituted, 0, len(objs))
	if k.Spec.PostBuild == nil {
		for _, obj := range objs {
			out = append(out, substituted{obj: obj})
		}
		return out, nil
	}
	kust, err := runtime.DefaultUnstructuredConverter.ToUnstructured(k)
	if err != nil {
		return nil, errors.Wrap(err, "convert the Kustomization to unstructured")
	}
	// Flux removes every newline from an inline value before it substitutes
	// (kustomize_varsub.go:155), so the checks read the values it uses.
	inline := make(map[string]string, len(k.Spec.PostBuild.Substitute))
	for name, value := range k.Spec.PostBuild.Substitute {
		inline[name] = strings.ReplaceAll(value, "\n", "")
	}
	fromCluster := len(k.Spec.PostBuild.SubstituteFrom) > 0
	always := k.GetSubstituteStrategy() == kustv1.SubstituteStrategyAlways
	substituteWith := func(kust map[string]any, res *resource.Resource) (*resource.Resource, error) {
		return fluxkustomize.SubstituteVariables(ctx, nil, unstructured.Unstructured{Object: kust}, res,
			fluxkustomize.SubstituteWithDryRun(true), fluxkustomize.SubstituteWithAlways(always))
	}
	substitute := func(res *resource.Resource) (*resource.Resource, error) { return substituteWith(kust, res) }
	kustomizeschema.Parse()
	rf := provider.NewDefaultDepProvider().GetResourceFactory()
	for _, obj := range objs {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		content, err := writtenContent(obj)
		if err != nil {
			return nil, err
		}
		res, err := rf.FromMap(content)
		if err != nil {
			return nil, errors.Wrapf(err, "read %s %q", obj.GetObjectKind().GroupVersionKind().Kind, obj.GetName())
		}
		if res.GetLabels()[substituteOptOut] == fluxkustomize.DisabledValue || res.GetAnnotations()[substituteOptOut] == fluxkustomize.DisabledValue {
			out = append(out, substituted{obj: obj})
			continue
		}
		varies, err := writtenVaries(content)
		if err != nil {
			return nil, err
		}
		unknownIdentity := false
		var writtenLabels, writtenAnnotations writtenSkip
		var written *resource.Resource
		var objectVars []string
		if fromCluster {
			if err := refuseUnknownType(k, res, inline); err != nil {
				return nil, err
			}
			// The substitution rewrites res in place
			// (kustomize_varsub.go:165).
			written = res.DeepCopy()
			metadataKeyVar, err := refuseMovedStructure(k, written, inline)
			if err != nil {
				return nil, err
			}
			// An object referencing no variable inline leaves unset applies
			// as substituted here, since inline values override the
			// cluster's (kustomize_varsub.go:145-156), but for an escape $$
			// the apply may turn into $ where this run substitutes nothing,
			// which moves no entry; any other object may change at apply
			// around a skip, so none is read from it.
			text, err := written.AsYAML()
			if err != nil {
				return nil, errors.Wrap(err, "read the object")
			}
			if objectVars, err = unknownVars(string(text), inline); err != nil {
				return nil, err
			}
			if metadataKeyVar || len(objectVars) > 0 {
				writtenLabels, writtenAnnotations = writtenSkip{read: true}, writtenSkip{read: true}
			} else {
				writtenLabels, writtenAnnotations = skipAsWritten(written.GetLabels()), skipAsWritten(written.GetAnnotations())
			}
		}
		res, err = substitute(res)
		if err != nil {
			return nil, errors.Wrapf(err, "Flux Kustomization %q (spec.path %q): post build failed for %s %q", k.Name, k.Spec.Path, obj.GetObjectKind().GroupVersionKind().Kind, obj.GetName())
		}
		if fromCluster {
			if unknownIdentity, err = refuseUnknownVars(k, written, res, inline); err != nil {
				return nil, err
			}
			if !unknownIdentity && len(objectVars) > 0 && !isFluxKustomizationType(res.GetApiVersion(), res.GetKind()) {
				if unknownIdentity, err = identityMoves(substituteWith, kust, written, res, objectVars); err != nil {
					return nil, errors.Wrapf(err, "Flux Kustomization %q (spec.path %q): probe the identity of %s %q", k.Name, k.Spec.Path, obj.GetObjectKind().GroupVersionKind().Kind, obj.GetName())
				}
			}
		}
		m, err := jsonContent(res)
		if err != nil {
			return nil, errors.Wrap(err, "read a substituted object")
		}
		out = append(out, substituted{obj: &unstructured.Unstructured{Object: m}, unknownIdentity: unknownIdentity, varies: varies,
			writtenLabels: writtenLabels, writtenAnnotations: writtenAnnotations})
	}
	return out, nil
}

// skipKeys are the label and annotation keys whose value says whether the
// apply skips an object (skipsApply).
var skipKeys = []string{"kustomize.toolkit.fluxcd.io/ssa", "kustomize.toolkit.fluxcd.io/reconcile"}

// writtenSkip is, under a substituteFrom, what an object's labels or
// annotations say, as written, before substitution, about whether the apply
// skips it, as main reads them: read marks it so, and values holds each skip
// key with its value as written, none beside a key holding a $
// (skipAsWritten).
type writtenSkip struct {
	read   bool
	values map[string]string
}

// over returns metadata, the substituted labels or annotations, where w is
// read with each skip key kept only where the substitution leaves it as
// written: a skip is read as written, and the substitution may only take one
// away, never add or change one.
func (w writtenSkip) over(metadata map[string]string) map[string]string {
	if !w.read {
		return metadata
	}
	out := maps.Clone(metadata)
	for _, key := range skipKeys {
		if value, ok := w.values[key]; !ok || out[key] != value {
			delete(out, key)
		}
	}
	return out
}

// skipAsWritten returns, under a substituteFrom, how metadata, an object's
// labels or annotations as written, says whether the apply skips it, as main
// reads it: each skip key with its value as written, never as substituted,
// since a variable may take any value the cluster sets and an inline value
// may carry YAML that moves one the cluster sets into a skip
// (go-kure/kure#1094). A value an inline variable sets is not read either;
// that errs towards a certain writer, and so towards refusing. A key holding
// a $ may become a skip key at apply and meet a written one, so no skip is
// read beside one.
func skipAsWritten(metadata map[string]string) writtenSkip {
	w := writtenSkip{read: true}
	for key := range metadata {
		if strings.Contains(key, "$") {
			return w
		}
	}
	for _, key := range skipKeys {
		if value, ok := metadata[key]; ok {
			if w.values == nil {
				w.values = map[string]string{}
			}
			w.values[key] = value
		}
	}
	return w
}

// refuseUnknownType applies substituteBuild's rule for a variable written's
// apiVersion or kind references and inline does not set, under k's
// substituteFrom: an error naming it, since the object may then be a Flux
// Kustomization. So it is for an apiVersion or kind referencing variables
// that inline sets, whose text as Flux substitutes it with inline's values
// (defaults, replacements and the text around them included) is more than a
// name (plainToken), where the object references a variable inline does not
// set anywhere: that text may carry YAML, an alias of an anchor on a value the
// cluster sets, or an open quote, that moves that value into the apiVersion
// or kind at apply.
func refuseUnknownType(k *kustv1.Kustomization, written *resource.Resource, inline map[string]string) error {
	text, err := written.AsYAML()
	if err != nil {
		return errors.Wrap(err, "read the object")
	}
	objectVars, err := unknownVars(string(text), inline)
	if err != nil {
		return err
	}
	for _, f := range []struct{ where, value string }{{"its apiVersion", written.GetApiVersion()}, {"its kind", written.GetKind()}} {
		vars, err := unknownVars(f.value, inline)
		if err != nil {
			return err
		}
		if len(vars) > 0 {
			return refuseUnknown(k, written, f.where, vars)
		}
		if len(objectVars) == 0 {
			continue
		}
		set, err := referencedVars(f.value, inline)
		if err != nil {
			return err
		}
		if len(set) == 0 {
			continue
		}
		// As Flux evaluates it, not strict (kustomize_varsub.go:236-242).
		expanded, err := envsubst.Eval(f.value, func(name string) (string, bool) {
			return inline[name], true
		})
		if err != nil {
			return errors.Wrap(err, "parse the variables")
		}
		if !plainToken(expanded) {
			return errors.Errorf("Flux Kustomization %q (spec.path %q) substitutes with spec.postBuild.substituteFrom, and %s %q of its build references %s in %s, which spec.postBuild.substitute makes %q, more than a name, and %s elsewhere, which it does not set: YAML in that text (an alias, an open quote) may move a value the cluster sets into %s at apply, so the object may be a Flux Kustomization and what it waits for cannot be read from the tree; make %s a name, or write it without a variable",
				k.Name, k.Spec.Path, written.GetKind(), written.GetName(), quoteAll(set), f.where, expanded, quoteAll(objectVars), f.where, f.where)
		}
	}
	return nil
}

// plainToken reports whether a substituted text is a name: letters, digits,
// '.', '/', '_' and '-' only, bare or wholly inside one pair of single or
// double quotes. Such a text is one complete YAML scalar: it holds no alias,
// anchor, tag, flow or block indicator, escape, line break or unclosed quote,
// so it cannot reach past the field it is substituted into.
func plainToken(v string) bool {
	if len(v) >= 2 && (v[0] == '\'' || v[0] == '"') && v[len(v)-1] == v[0] {
		v = v[1 : len(v)-1]
	}
	for _, r := range v {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', strings.ContainsRune("./_-", r):
		default:
			return false
		}
	}
	return true
}

// yamlBreaks are the line breaks YAML reads (go.yaml.in/yaml/v2 v2.4.4
// yamlprivateh.go:102-107) but Flux keeps in a value, removing only "\n"
// (kustomize_varsub.go:155, :199, :210).
const yamlBreaks = "\r\u0085\u2028\u2029"

// refuseMovedStructure applies substituteBuild's rules for what may move an
// object's structure at apply, under k's substituteFrom, to written, an
// object as written: an error where it references a variable inline sets to
// a value holding a line break YAML reads, which may put any text, a value
// the cluster sets included, at any place in the object; an error where a key
// at its top level references a variable, which may become its apiVersion,
// kind or metadata at apply; and whether a key of its metadata references a
// variable, which may become its labels or annotations at apply, so that no
// skip is read from them. Its name and namespace are still read as
// substituted, which errs towards a certain writer, and so towards refusing.
func refuseMovedStructure(k *kustv1.Kustomization, written *resource.Resource, inline map[string]string) (bool, error) {
	text, err := written.AsYAML()
	if err != nil {
		return false, errors.Wrap(err, "read the object")
	}
	vars, err := referencedVars(string(text), inline)
	if err != nil {
		return false, err
	}
	var broken []string
	for _, name := range vars {
		if v, ok := inline[name]; ok && strings.ContainsAny(v, yamlBreaks) {
			broken = append(broken, name)
		}
	}
	if len(broken) > 0 {
		return false, errors.Errorf("Flux Kustomization %q (spec.path %q) substitutes with spec.postBuild.substituteFrom, and %s %q of its build references %s, which spec.postBuild.substitute sets to a value holding a line break Flux keeps (a carriage return, U+0085, U+2028 or U+2029): YAML reads it as a new line, which may move a value the cluster sets anywhere in the object, so what the object is cannot be read from the tree; remove the line break",
			k.Name, k.Spec.Path, written.GetKind(), written.GetName(), quoteAll(broken))
	}
	m, err := written.Map()
	if err != nil {
		return false, errors.Wrap(err, "read the object")
	}
	for _, key := range slices.Sorted(maps.Keys(m)) {
		vars, err := referencedVars(key, inline)
		if err != nil {
			return false, err
		}
		if len(vars) > 0 {
			return false, errors.Errorf("Flux Kustomization %q (spec.path %q) substitutes with spec.postBuild.substituteFrom, and %s %q of its build has a key at its top level, %q, that references %s: Flux substitutes keys too, so it may become the object's apiVersion, kind or metadata, and what the object is cannot be read from the tree; write the key without a variable",
				k.Name, k.Spec.Path, written.GetKind(), written.GetName(), key, quoteAll(vars))
		}
	}
	metadata, _ := m["metadata"].(map[string]any)
	for key := range metadata {
		vars, err := referencedVars(key, inline)
		if err != nil {
			return false, err
		}
		if len(vars) > 0 {
			return true, nil
		}
	}
	return false, nil
}

// referencedVars lists, in order and once each, the variables text
// references, those in a default included, used or not: envsubst evaluates
// each default before it reads the variable (fluxcd/pkg/envsubst v1.9.0
// template.go:113-132). An escaped one ($${var}) is none
// (parse/scan.go:214-221).
func referencedVars(text string, inline map[string]string) ([]string, error) {
	var vars []string
	_, err := envsubst.Eval(text, func(name string) (string, bool) {
		if !slices.Contains(vars, name) {
			vars = append(vars, name)
		}
		return inline[name], true
	})
	if err != nil {
		return nil, errors.Wrap(err, "parse the variables")
	}
	return vars, nil
}

// refuseUnknownVars applies substituteBuild's rule for the variables
// written, an object as written, references and inline does not set, under
// k's substituteFrom, once refuseUnknownType has passed it: an error for one
// in a Flux Kustomization, by the type applied, the object substituted and
// parsed as Flux parses it (kustomize_varsub.go:236-247), so a type an inline
// value makes is read as Flux reads it, quoted or not; and whether one is in
// the namespace or the name.
func refuseUnknownVars(k *kustv1.Kustomization, written, applied *resource.Resource, inline map[string]string) (bool, error) {
	if isFluxKustomizationType(applied.GetApiVersion(), applied.GetKind()) {
		text, err := written.AsYAML()
		if err != nil {
			return false, errors.Wrap(err, "read the object")
		}
		vars, err := unknownVars(string(text), inline)
		if err != nil {
			return false, err
		}
		if len(vars) > 0 {
			return false, refuseUnknown(k, written, "the Kustomization", vars)
		}
		return false, nil
	}
	for _, s := range []string{written.GetNamespace(), written.GetName()} {
		vars, err := unknownVars(s, inline)
		if err != nil {
			return false, err
		}
		if len(vars) > 0 {
			return true, nil
		}
	}
	return false, nil
}

// probeSentinels are the two values identityMoves binds to the variables the
// cluster may set, each variable with its index after the value, so that the
// variables differ from each other and a form that cancels two of them
// (${A/${B}/x}, say) does not hide a move. The two differ from each other at
// every position they share and in length, so no substring form of a
// variable (${VAR:0:1}, say) leaves both equal to what the offline
// substitution made, whatever default it reads.
var probeSentinels = [2]string{"kPb9-Q", "xe2_Zw7Lc"}

// identityMoves reports whether the namespace or the name of written, an
// object as written, moves when the variables vars, which it references and
// the cluster may set, take a value: it substitutes written again with vars
// bound, each to a value of its own, to each of probeSentinels, through a copy
// of kust, and compares the
// result with baseline, the object as the offline substitution made it. A
// name and a namespace that reference no such variable cannot move, so
// refuseUnknownVars has already read them. One that an inline YAML anchor and
// alias carries a cluster value into through another field moves, which no
// scan of the two fields sees (go-kure/kure#1176).
//
// It only ever reports a move it has seen, so a probe miss (an identity the
// cluster moves with a value that neither sentinel is, a substring past the
// sentinels' length, say) leaves the identity certain: the existing reading,
// which can refuse a tree Flux converges and never admits a deadlock.
func identityMoves(substitute func(kust map[string]any, res *resource.Resource) (*resource.Resource, error), kust map[string]any, written, baseline *resource.Resource, vars []string) (bool, error) {
	for _, sentinel := range probeSentinels {
		probe := runtime.DeepCopyJSON(kust)
		bound, _, err := unstructured.NestedMap(probe, "spec", "postBuild", "substitute")
		if err != nil {
			return false, errors.Wrap(err, "read spec.postBuild.substitute")
		}
		if bound == nil {
			bound = make(map[string]any, len(vars))
		}
		for i, name := range vars {
			bound[name] = sentinel + strconv.Itoa(i)
		}
		if err := unstructured.SetNestedMap(probe, bound, "spec", "postBuild", "substitute"); err != nil {
			return false, errors.Wrap(err, "bind the variables")
		}
		got, err := substitute(probe, written.DeepCopy())
		if err != nil {
			return false, err
		}
		if got.GetNamespace() != baseline.GetNamespace() || got.GetName() != baseline.GetName() {
			return true, nil
		}
	}
	return false, nil
}

// refuseUnknown is the error for vars, variables where in written, an object
// of k's build, references, which k's spec.postBuild.substitute does not set.
func refuseUnknown(k *kustv1.Kustomization, written *resource.Resource, where string, vars []string) error {
	return errors.Errorf("Flux Kustomization %q (spec.path %q) substitutes with spec.postBuild.substituteFrom, and %s %q of its build references %s in %s, which spec.postBuild.substitute does not set: its value is read from the cluster, so what the object waits for cannot be read from the tree; set %s in spec.postBuild.substitute",
		k.Name, k.Spec.Path, written.GetKind(), written.GetName(), quoteAll(vars), where, strings.Join(vars, ", "))
}

// unknownVars lists, in order and once each, the variables text references
// that inline does not set, as Flux's envsubst parses it (fluxcd/pkg/envsubst
// v1.9.0 template.go:50-80, :132-157): an escaped one ($${var}) is none.
func unknownVars(text string, inline map[string]string) ([]string, error) {
	var vars []string
	_, err := envsubst.Eval(text, func(name string) (string, bool) {
		v, ok := inline[name]
		if !ok && !slices.Contains(vars, name) {
			vars = append(vars, name)
		}
		return v, true
	})
	if err != nil {
		return nil, errors.Wrap(err, "parse the variables")
	}
	return vars, nil
}

// isFluxKustomizationType reports whether apiVersion and kind are a Flux
// Kustomization's, of any version.
func isFluxKustomizationType(apiVersion, kind string) bool {
	return kind == "Kustomization" && apiGroup(apiVersion) == kustv1.GroupVersion.Group
}

// writtenObject returns obj as the tree's writers write it to its file and
// kustomize reads it back: encoded as layout.WriteToDisk encodes it
// (kio.EncodeObjectsToYAML, which strips server fields, the
// kubectl.kubernetes.io/last-applied-configuration annotation, a null
// creationTimestamp and an empty status, nested template metadata included),
// and parsed with kyaml, the parser kustomize reads a resource file with. A
// field the writers strip never reaches Flux, so nothing reads it.
func writtenObject(obj client.Object) (client.Object, error) {
	data, err := kio.EncodeObjectsToYAML([]*client.Object{&obj})
	if err != nil {
		return nil, errors.Wrapf(err, "write %s %q", obj.GetObjectKind().GroupVersionKind().Kind, obj.GetName())
	}
	node, err := kyaml.Parse(string(data))
	if err != nil {
		return nil, errors.Wrapf(err, "read %s %q as written", obj.GetObjectKind().GroupVersionKind().Kind, obj.GetName())
	}
	text, err := node.MarshalJSON()
	if err != nil {
		return nil, errors.Wrapf(err, "read %s %q as written", obj.GetObjectKind().GroupVersionKind().Kind, obj.GetName())
	}
	var content map[string]any
	if err := utiljson.Unmarshal(text, &content); err != nil {
		return nil, errors.Wrapf(err, "read %s %q as written", obj.GetObjectKind().GroupVersionKind().Kind, obj.GetName())
	}
	return &unstructured.Unstructured{Object: content}, nil
}

// jsonContent returns res's content as JSON decodes it, a number as an int64
// or a float64, the form every unstructured object kure reads holds. res.Map()
// is not that form: the YAML decoder behind it holds a number as a Go int,
// on which runtime.DeepCopyJSON, and so writtenContent, panics
// (go-kure/kure#1199).
func jsonContent(res *resource.Resource) (map[string]any, error) {
	text, err := res.MarshalJSON()
	if err != nil {
		return nil, err
	}
	var content map[string]any
	if err := utiljson.Unmarshal(text, &content); err != nil {
		return nil, err
	}
	return content, nil
}

// writtenContent returns obj as the writers write it: an unstructured
// object's map, a typed one's JSON. Both are copies. The map is copied
// through its JSON, not with runtime.DeepCopyJSON: a caller may build an
// unstructured object, or a List's item, with any Go value json marshals,
// a plain int say, on which DeepCopyJSON panics (go-kure/kure#1199).
func writtenContent(obj client.Object) (map[string]any, error) {
	if u, ok := obj.(*unstructured.Unstructured); ok {
		data, err := json.Marshal(u.Object)
		if err != nil {
			return nil, errors.Wrapf(err, "marshal %s %q", u.GetKind(), u.GetName())
		}
		var content map[string]any
		if err := utiljson.Unmarshal(data, &content); err != nil {
			return nil, errors.Wrapf(err, "decode %s %q", u.GetKind(), u.GetName())
		}
		return content, nil
	}
	data, err := json.Marshal(obj)
	if err != nil {
		return nil, errors.Wrapf(err, "marshal %s %q", obj.GetObjectKind().GroupVersionKind().Kind, obj.GetName())
	}
	var content map[string]any
	if err := json.Unmarshal(data, &content); err != nil {
		return nil, errors.Wrapf(err, "decode %s %q", obj.GetObjectKind().GroupVersionKind().Kind, obj.GetName())
	}
	return content, nil
}

// writtenVaries reports whether content, an object as written, holds "$" or
// "ENC[" anywhere, a key included (unresolved): its apply may then change any
// of it, its marks too. Flux substitutes the object's text before it parses
// it, keys included, and strips only "\n" from a value, so a value with a
// bare "\r" may add a key (fluxcd/pkg/kustomize v1.44.0
// kustomize_varsub.go:155, :199, :210, :236-247); kustomize-controller
// decrypts a whole SOPS document (internal/decryptor/decryptor.go:678-701).
func writtenVaries(content map[string]any) (bool, error) {
	data, err := json.Marshal(content)
	if err != nil {
		return false, errors.Wrap(err, "marshal an object as written")
	}
	return unresolved(string(data)), nil
}

// quoteAll quotes each of names and joins them.
func quoteAll(names []string) string {
	q := make([]string, len(names))
	for i, n := range names {
		q[i] = `"` + n + `"`
	}
	return strings.Join(q, ", ")
}
