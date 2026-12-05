package fluxcd

import (
	"context"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Masterminds/semver/v3"
	fluxv1 "github.com/controlplaneio-fluxcd/flux-operator/api/v1"
	"github.com/fluxcd/flux2/v2/pkg/manifestgen/install"
	kustv1 "github.com/fluxcd/kustomize-controller/api/v1"
	"github.com/fluxcd/pkg/apis/kustomize"
	"github.com/fluxcd/pkg/apis/meta"
	sourcev1 "github.com/fluxcd/source-controller/api/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/validation"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/go-kure/kure/pkg/errors"
	kio "github.com/go-kure/kure/pkg/io"
	pubfluxcd "github.com/go-kure/kure/pkg/kubernetes/fluxcd"
	"github.com/go-kure/kure/pkg/stack"
	"github.com/go-kure/kure/pkg/stack/layout"
)

// BootstrapGenerator implements the workflow.BootstrapGenerator interface for Flux.
// It handles the generation of bootstrap resources for setting up Flux.
type BootstrapGenerator struct {
	// DefaultNamespace is the namespace where bootstrap resources are created
	DefaultNamespace string
	// DefaultInterval is the default reconciliation interval
	DefaultInterval time.Duration
	// BootstrapName is the name given to the gotk bootstrap Kustomization. It
	// is not derived from the root node. [stack.BootstrapConfig.SyncName]
	// takes precedence when it is set with a SourceURL: it then names the
	// Kustomization and its source in both modes. Leaving it empty means the
	// default, not a nameless object — see [BootstrapGenerator.bootstrapName].
	//
	// It does not name the FluxInstance. That object's metadata.name is fixed
	// at [FluxInstanceName] by the flux-operator CRD, which admits no other
	// value; it used to take this field, so any bundle whose BootstrapName was
	// not "flux" — the default included — was rejected at apply
	// (go-kure/kure#847).
	BootstrapName string
}

// bootstrapName is the name the bootstrap Kustomization is given. An empty
// BootstrapName resolves to [DefaultBootstrapName] rather than emitting an
// object with no metadata.name.
//
// The field is new: before it, the name was the literal that
// DefaultBootstrapName now holds, so it could not be absent. A caller that
// builds a BootstrapGenerator as a struct literal instead of through
// NewBootstrapGenerator would otherwise have started emitting invalid YAML
// merely because a field appeared. DefaultNamespace and DefaultInterval carry
// the same hazard, but they carried it before this change too and resolving
// them here would alter existing behaviour rather than preserve it.
func (bg *BootstrapGenerator) bootstrapName() string {
	if bg.BootstrapName == "" {
		return DefaultBootstrapName
	}
	return bg.BootstrapName
}

// NewBootstrapGenerator creates a FluxCD bootstrap generator seeded with the
// exported defaults ([DefaultNamespace], [DefaultInterval],
// [DefaultBootstrapName]). Assign the fields afterwards to override any of them.
func NewBootstrapGenerator() *BootstrapGenerator {
	return &BootstrapGenerator{
		DefaultNamespace: DefaultNamespace,
		DefaultInterval:  DefaultInterval,
		BootstrapName:    DefaultBootstrapName,
	}
}

// GenerateBootstrap creates bootstrap resources for setting up Flux.
// When FluxMode is empty, flux-operator is used as the default.
//
// rules are the layout rules the tree is written with: both modes point Flux
// at the top directory of the tree a walk with them writes for rootNode
// (bootstrapDir). They are validated first, as a walk validates them, so
// invalid rules are an error whatever config is, a nil or disabled one
// included. The directory itself is asked for only where it is used, so the
// root node's name is checked as a directory name only where it becomes a
// path (validateRootName).
//
// GenerateBootstrap cannot be stopped: GenerateBootstrapContext is the same
// call with a context.
func (bg *BootstrapGenerator) GenerateBootstrap(config *stack.BootstrapConfig, rootNode *stack.Node, rules layout.LayoutRules) ([]client.Object, error) {
	return bg.GenerateBootstrapContext(context.Background(), config, rootNode, rules)
}

// GenerateBootstrapContext is GenerateBootstrap that a caller can stop with
// ctx. ctx is checked at entry and again before the step that builds the
// resources, which is the slow one in gotk mode (it builds and parses the
// vendored Flux bundle); it is handed to nothing, so that step, once started,
// runs to its end. A done ctx ends the call with no objects and ctx.Err(),
// which matches errors.Is. With context.Background() the result is
// GenerateBootstrap's.
func (bg *BootstrapGenerator) GenerateBootstrapContext(ctx context.Context, config *stack.BootstrapConfig, rootNode *stack.Node, rules layout.LayoutRules) ([]client.Object, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := rules.Validate(); err != nil {
		return nil, err
	}
	if config == nil || !config.Enabled {
		return nil, nil
	}

	mode := config.FluxMode
	if mode == "" {
		mode = DefaultFluxMode
	}

	switch mode {
	case DefaultFluxMode:
		if err := validateSyncRootName(config, rootNode, rules); err != nil {
			return nil, err
		}
		dir, err := syncDir(config, rootNode, rules)
		if err != nil {
			return nil, err
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		return reportedAfter(ctx)(bg.generateFluxOperatorBootstrap(config, dir))
	case ModeGotk:
		// The bootstrap Kustomization's spec.path is built with or without
		// a SourceURL.
		if err := validateRootName(rootNode, rules); err != nil {
			return nil, err
		}
		if err := validateRootSourceName(config, rootNode); err != nil {
			return nil, err
		}
		dir, err := bootstrapDir(rootNode, rules)
		if err != nil {
			return nil, err
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		return reportedAfter(ctx)(bg.generateGotkBootstrap(config, rootNode, dir))
	default:
		return nil, errors.NewValidationError("fluxMode", config.FluxMode, "BootstrapConfig",
			bg.SupportedBootstrapModes())
	}
}

// reportedAfter returns a function that passes the result of a step that cannot
// be interrupted through, except that a ctx that went done while it ran
// replaces a success by ctx.Err(): the caller asked to stop, and is told so
// when the step ends.
func reportedAfter(ctx context.Context) func([]client.Object, error) ([]client.Object, error) {
	return func(objs []client.Object, err error) ([]client.Object, error) {
		if err != nil {
			return objs, err
		}
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, ctxErr
		}
		return objs, nil
	}
}

// SupportedBootstrapModes returns the bootstrap modes supported by this generator.
// [DefaultFluxMode] is the primary (recommended) mode; [ModeGotk] is the legacy
// one. This is the single list: GenerateBootstrap's validation error reports it
// rather than restating the modes.
func (bg *BootstrapGenerator) SupportedBootstrapModes() []string {
	return []string{DefaultFluxMode, ModeGotk}
}

// generateGotkBootstrap generates bootstrap resources using the standard Flux
// toolkit. dir is the directory the bootstrap Kustomization applies
// (bootstrapDir).
func (bg *BootstrapGenerator) generateGotkBootstrap(config *stack.BootstrapConfig, rootNode *stack.Node, dir string) ([]client.Object, error) {
	if err := validateSourceAccess(config, gotkSourceName(config, rootNode)); err != nil {
		return nil, err
	}
	if err := validateSourceSemVer(config, gotkSourceName(config, rootNode)); err != nil {
		return nil, err
	}
	if err := validateBootstrapLabels(config, gotkSourceName(config, rootNode)); err != nil {
		return nil, err
	}
	// Variant is the FluxInstance's, and gotk mode builds none: refuse it
	// rather than drop it.
	if config.Variant != "" {
		return nil, errors.ResourceValidationError("BootstrapConfig", gotkSourceName(config, rootNode), "variant",
			"variant applies to flux-operator mode only: gotk mode builds no FluxInstance to write it to", nil)
	}

	var resources []client.Object

	// Generate core Flux components
	gotkResources, err := bg.generateGotkComponents(config)
	if err != nil {
		return nil, errors.ResourceValidationError("BootstrapConfig", "gotk", "components",
			"failed to generate gotk components", err)
	}
	resources = append(resources, gotkResources...)

	// Generate flux-system Kustomization. Its interval is the generator's,
	// held to what Flux takes like every Kustomization interval.
	if err := checkDefaultInterval("BootstrapGenerator", bg.DefaultInterval); err != nil {
		return nil, err
	}
	fluxSystemKust := bg.generateFluxSystemKustomization(config, rootNode, dir)
	resources = append(resources, fluxSystemKust)

	// Generate source for the root node based on SourceKind. An absent
	// SourceURL means the caller supplies the source itself, so no source is
	// emitted; it is not a request for a placeholder.
	if config.SourceURL != "" {
		source, err := bg.generateSource(config, rootNode)
		if err != nil {
			return nil, err
		}
		resources = append(resources, source)
	}

	return resources, nil
}

// generateFluxOperatorBootstrap generates bootstrap resources using the Flux Operator.
//
// Output order (also a valid apply order):
//  1. Flux Operator install bundle — Namespace, CRDs, RBAC, ServiceAccount,
//     Service, controller Deployment (from the embedded upstream install.yaml,
//     see FluxOperatorInstallObjects / FluxOperatorVersion).
//  2. FluxInstance CR — configured from BootstrapConfig.
//
// Prior to kure v0.1.0-rc.5 only the FluxInstance was emitted, which
// required every caller to provide the Flux Operator install bundle
// separately. Emitting the full set here makes the generator self-sufficient
// so callers can return a
// single apply-ready bundle.
//
// dir is the directory the FluxInstance's sync applies (bootstrapDir).
func (bg *BootstrapGenerator) generateFluxOperatorBootstrap(config *stack.BootstrapConfig, dir string) ([]client.Object, error) {
	installObjs, err := FluxOperatorInstallObjects()
	if err != nil {
		return nil, errors.ResourceValidationError("BootstrapConfig", "flux-operator", "install",
			"failed to load vendored flux-operator install bundle", err)
	}

	fluxInstance, err := bg.generateFluxInstance(config, dir)
	if err != nil {
		return nil, err
	}

	resources := make([]client.Object, 0, len(installObjs)+1)
	resources = append(resources, installObjs...)
	resources = append(resources, fluxInstance)
	return resources, nil
}

// generateGotkComponents generates the standard Flux toolkit components.
func (bg *BootstrapGenerator) generateGotkComponents(config *stack.BootstrapConfig) ([]client.Object, error) {
	// Create install options with defaults
	opts := install.MakeDefaultOptions()

	// Place the components in the same namespace as the rest of the bundle. The
	// root Kustomization and the root source already use bg.DefaultNamespace, so
	// leaving this at the upstream default splits a non-default bundle: the
	// controllers' Deployments, ServiceAccounts, Services, NetworkPolicies and
	// ResourceQuota stay in flux-system while the objects that rely on them land
	// elsewhere. WatchAllNamespaces defaults to true, so the split still
	// reconciles -- until someone narrows the controllers, at which point it goes
	// quiet with no error. Setting the option is enough for the cluster-scoped
	// objects too: install.Generate derives the emitted Namespace's name and the
	// ClusterRoleBinding names and subjects from it.
	//
	// The guard is not cosmetic. install.Generate uses this option as the emitted
	// Namespace's *name*, so assigning it unconditionally makes a struct-literal
	// generator (DefaultNamespace zero) fail the whole bundle with "missing
	// metadata.name in object {{v1 Namespace}}" rather than merely produce an
	// unnamespaced one. Such a generator is already inconsistent -- the root
	// Kustomization and source take the same empty value and emit no namespace at
	// all -- but that is a package-wide question about struct-literal
	// construction, and turning it into a hard error here is not the fix for it.
	if bg.DefaultNamespace != "" {
		opts.Namespace = bg.DefaultNamespace
	}

	// Build from the vendored GotkVersion bundle unless FluxVersion asks for a
	// different release. install.Generate skips its download whenever it is
	// given a manifests base, so the default path makes no network call and
	// its output depends only on kure's version (go-kure/kure#794). Any other
	// FluxVersion ("latest" included) keeps the upstream fetch as an explicit
	// opt-in.
	manifestsBase, cleanup, err := gotkManifestsBase(config.FluxVersion)
	if err != nil {
		return nil, errors.ResourceValidationError("BootstrapConfig", "gotk", "install",
			"failed to prepare Flux installation manifests", err)
	}
	defer cleanup()
	if manifestsBase != "" {
		opts.Version = GotkVersion
	} else {
		opts.Version = config.FluxVersion
	}

	// Set registry if specified
	if config.Registry != "" {
		opts.Registry = config.Registry
	}

	// Set image pull secret if specified
	if config.ImagePullSecret != "" {
		opts.ImagePullSecret = config.ImagePullSecret
	}

	// Set components if specified
	if len(config.Components) > 0 {
		opts.Components = config.Components
	}

	// Generate manifests
	content, err := install.Generate(opts, manifestsBase)
	if err != nil {
		return nil, errors.ResourceValidationError("BootstrapConfig", "gotk", "install",
			"failed to generate Flux installation manifests", err)
	}

	// Parse the generated manifests
	objects, err := kio.ParseYAML([]byte(content.Content))
	if err != nil {
		return nil, errors.NewParseError("gotk manifests", "failed to parse generated manifests", 0, 0, err)
	}

	return objects, nil
}

// rootName returns the root node's name, or "" when there is no root node or it
// is unnamed. A nil root node is legitimate — the caller may be bootstrapping
// before any node exists — so every site that reads the name goes through here
// rather than dereferencing. The bootstrap Kustomization's spec.path previously
// dereferenced it directly, one line below a nil-guarded call, and panicked.
func rootName(rootNode *stack.Node) string {
	if rootNode == nil {
		return ""
	}
	return rootNode.Name
}

// bootstrapDir returns the directory both bootstrap modes point Flux at,
// relative to the root of the source: the top directory of the tree a walk
// with rules writes for rootNode (layout.TopDirectory, which the walk takes
// its own top from). That is the cluster directory when the rules have a
// ClusterName; without one the root node's name, "cluster" for an unnamed root
// node, and "." — the root of the source — when there is no root node. Invalid
// rules are the error layout.TopDirectory returns for them.
//
// A rooted directory (a ClusterName such as "/prod") comes back from
// layout.TopDirectory without its leading slash, which is where the writers
// put it: they resolve it under the directory they write to.
//
// Each mode spells that one directory its own way. The gotk bootstrap
// Kustomization's spec.path is the directory itself with no "./" prefix, and
// "." for the root of the source, as layout.ManifestLayout.FullRepoPath
// spells every other spec.path the package writes. The FluxInstance's
// sync.path is [DefaultSyncPath] followed by the directory (syncPath).
//
// The directory used to be the root node's name whatever the rules were
// (go-kure/kure#979): the bootstrap was given the root node and not the rules,
// so under a ClusterName, and for an unnamed root node without one, Flux was
// pointed at a directory the walk did not write. Before that the gotk path was
// "manifests/<root>", a prefix no writer of the package produces, while the
// FluxInstance named "./<root>": two directories for one root.
func bootstrapDir(rootNode *stack.Node, rules layout.LayoutRules) (string, error) {
	return layout.TopDirectory(rootNode, rules)
}

// syncDir returns the directory a FluxInstance's sync applies (bootstrapDir),
// and "" when config builds no sync. Without a SourceURL the directory goes
// nowhere (generateFluxInstance), so it is not asked for: layout.TopDirectory
// refuses a root node name that is no directory name, and such a name stays
// accepted where no path is built from it (validateSyncRootName).
func syncDir(config *stack.BootstrapConfig, rootNode *stack.Node, rules layout.LayoutRules) (string, error) {
	if config == nil || config.SourceURL == "" {
		return "", nil
	}
	return bootstrapDir(rootNode, rules)
}

// syncPath spells the directory bootstrapDir returns as a FluxInstance
// sync.path: [DefaultSyncPath] alone for the root of the source, followed by
// the directory otherwise.
func syncPath(dir string) string {
	if dir == "." {
		return DefaultSyncPath
	}
	return DefaultSyncPath + dir
}

// sourceName returns the name a generated GitRepository or OCIRepository
// carries: the root node's name when it has one, [DefaultSourceName] otherwise.
// The bootstrap Kustomization's sourceRef must resolve through this same
// function: it previously hardcoded [DefaultSourceName] while the source object
// took the root node's name, so a named root node produced a Kustomization
// pointing at a source that was never emitted.
func sourceName(rootNode *stack.Node) string {
	if name := rootName(rootNode); name != "" {
		return name
	}
	return DefaultSourceName
}

// syncNamesGotkRoot reports whether [stack.BootstrapConfig.SyncName] names the
// gotk bootstrap source and Kustomization: when it is set and a source is
// emitted (SourceURL), as flux-operator names its sync objects
// (go-kure/kure#1089). The root node's name then names no object.
func syncNamesGotkRoot(config *stack.BootstrapConfig) bool {
	return config.SyncName != "" && config.SourceURL != ""
}

// gotkSourceName is the name of the gotk bootstrap source, and so of the
// bootstrap Kustomization's sourceRef: [stack.BootstrapConfig.SyncName] when
// [syncNamesGotkRoot]; [sourceName] otherwise.
func gotkSourceName(config *stack.BootstrapConfig, rootNode *stack.Node) string {
	if syncNamesGotkRoot(config) {
		return config.SyncName
	}
	return sourceName(rootNode)
}

// gotkKustomizationName is the name of the gotk bootstrap Kustomization:
// [stack.BootstrapConfig.SyncName] when [syncNamesGotkRoot], so both modes
// name the root alike; [BootstrapName] otherwise.
func (bg *BootstrapGenerator) gotkKustomizationName(config *stack.BootstrapConfig) string {
	if syncNamesGotkRoot(config) {
		return config.SyncName
	}
	return bg.bootstrapName()
}

// validateRootName checks the root node's name where it is about to become a
// path segment: of the gotk bootstrap Kustomization's spec.path and of the
// FluxInstance's sync.path. The bootstrap entry points take a node, not a
// cluster, so stack.ValidateCluster has not checked it. No root node and an
// unnamed root are valid: neither adds a segment. Nor does any root node under
// rules with a ClusterName, where the path is the cluster directory
// (bootstrapDir) and the name goes nowhere in it.
func validateRootName(rootNode *stack.Node, rules layout.LayoutRules) error {
	name := rootName(rootNode)
	if name == "" || rules.ClusterName != "" {
		return nil
	}
	if err := stack.ValidateDirectoryName(name); err != nil {
		return errors.ResourceValidationError("Node", name, "name", err.Error(), nil)
	}
	return nil
}

// validateRootSourceName checks the root node's name where it becomes an
// object name. In gotk mode a named root names the generated GitRepository or
// OCIRepository and the bootstrap Kustomization's sourceRef (sourceName), so
// the name has to be a DNS-1123 subdomain. No root node and an unnamed root
// take [DefaultSourceName]. When [syncNamesGotkRoot], SyncName names the
// source and the bootstrap Kustomization instead, so SyncName is the name
// checked, as a Flux Kustomization name ([stack.ValidateKustomizationName]);
// the root name is then checked only as a directory, by validateRootName.
func validateRootSourceName(config *stack.BootstrapConfig, rootNode *stack.Node) error {
	if syncNamesGotkRoot(config) {
		if err := stack.ValidateKustomizationName(config.SyncName); err != nil {
			return errors.ResourceValidationError("BootstrapConfig", config.SyncName, "syncName", err.Error(), nil)
		}
		return nil
	}
	name := rootName(rootNode)
	if name == "" {
		return nil
	}
	if problems := validation.IsDNS1123Subdomain(name); len(problems) > 0 {
		return errors.ResourceValidationError("Node", name, "name",
			fmt.Sprintf("%q is not a valid name for the bootstrap source: %s", name, strings.Join(problems, "; ")), nil)
	}
	return nil
}

// validateSyncRootName checks the root node's name for a FluxInstance. The
// name is used only in sync.path, and generateFluxInstance builds a sync only
// when config has a SourceURL: without one the name goes nowhere and is not
// checked. A nil config builds no FluxInstance at all, so it is accepted here
// and the caller need not test for it first.
func validateSyncRootName(config *stack.BootstrapConfig, rootNode *stack.Node, rules layout.LayoutRules) error {
	if config == nil || config.SourceURL == "" {
		return nil
	}
	return validateRootName(rootNode, rules)
}

// resolvedSourceKind returns the kind of source object bootstrap will emit for
// config, and therefore the kind every reference to it must name. A
// GitRepository only when SourceKind says so; an OCIRepository for every other
// value, the empty string included ([DefaultSourceKind]).
//
// This is the sourceName problem in the other field. The three sites that need
// the kind — the source object, the bootstrap Kustomization's sourceRef, and the
// FluxInstance sync block — each decided it independently, and the sourceRef
// used the opposite test ("is it OCIRepository?" rather than "is it
// GitRepository?"). The two agreed only when SourceKind named one of them
// exactly; an empty or unrecognised kind emitted an OCIRepository beneath a
// sourceRef pointing at a GitRepository of the same name, which does not exist.
func resolvedSourceKind(config *stack.BootstrapConfig) string {
	if config != nil && config.SourceKind == "GitRepository" {
		return "GitRepository"
	}
	return DefaultSourceKind
}

// resolvedSyncRef returns the FluxInstance spec.sync.ref that, for an OCI tag,
// an empty ref or a Git branch name, selects the same revision the gotk source
// would. flux-operator renders sync.ref as the
// source's ref.tag for an OCIRepository and as ref.name — a full Git
// reference such as refs/heads/main — for a GitRepository, while the gotk path
// reads SourceRef as an OCI tag (with [DefaultSourceRef] for an empty one) or a
// Git branch. Passing SourceRef through verbatim therefore emitted an empty
// OCI tag where gotk uses DefaultSourceRef, and a bare branch name where Flux
// needs a full reference.
//
// A Git SourceRef that already starts with refs/ is kept, so tags and other
// references stay reachable in flux-operator mode. That case has no gotk
// equivalent: generateGitSource puts any Git SourceRef into ref.branch. An
// empty Git SourceRef stays empty, as it leaves the gotk GitRepository's
// reference unset.
func resolvedSyncRef(config *stack.BootstrapConfig) string {
	ref := config.SourceRef
	if resolvedSourceKind(config) == "GitRepository" {
		if ref == "" || strings.HasPrefix(ref, "refs/") {
			return ref
		}
		return "refs/heads/" + ref
	}
	if ref == "" {
		return DefaultSourceRef
	}
	return ref
}

// ociSourceProviders are the providers an OCIRepository source authenticates
// with: the OCIRepository CRD's enum (source-controller
// api/v1/ocirepository_types.go), which is also what the FluxInstance CRD
// admits for an OCIRepository sync.
var ociSourceProviders = []string{
	sourcev1.GenericOCIProvider,
	sourcev1.AmazonOCIProvider,
	sourcev1.AzureOCIProvider,
	sourcev1.GoogleOCIProvider,
}

// validateSourceAccess refuses source access options that would not reach a
// source: any of them without SourceURL, where no source is generated, or with
// a GitRepository source, which they are not defined for; a SourceProvider
// an OCIRepository does not take; and a SourceVerify validateSourceVerify
// refuses. name is the object the error is about. Both
// modes call it before building anything, so GenerateFluxInstance refuses what
// GenerateBootstrap refuses.
func validateSourceAccess(config *stack.BootstrapConfig, name string) error {
	var set []string
	if config.SourceSecretRef != "" {
		set = append(set, "sourceSecretRef")
	}
	if config.SourceProvider != "" {
		set = append(set, "sourceProvider")
	}
	if config.SourceInsecure {
		set = append(set, "sourceInsecure")
	}
	if config.SourceVerify != nil {
		set = append(set, "sourceVerify")
	}
	if len(set) == 0 {
		return nil
	}
	fields := strings.Join(set, ", ")
	if config.SourceURL == "" {
		return errors.ResourceValidationError("BootstrapConfig", name, fields,
			"source access options need sourceURL: without it no source is generated for them to apply to", nil)
	}
	if kind := resolvedSourceKind(config); kind != "OCIRepository" {
		return errors.ResourceValidationError("BootstrapConfig", name, fields,
			fmt.Sprintf("source access options apply to an OCIRepository source only, not a %s", kind), nil)
	}
	if config.SourceProvider != "" && !slices.Contains(ociSourceProviders, config.SourceProvider) {
		return errors.NewValidationError("sourceProvider", config.SourceProvider, "BootstrapConfig", ociSourceProviders)
	}
	return validateSourceVerify(config.SourceVerify, name)
}

// ociVerifyProviders are the signature providers an OCIRepository verifies
// with: the OCIRepository CRD's enum for spec.verify.provider
// (source-controller api/v1/ociverification_types.go), which declares no
// constants for them. The first is the CRD's default.
var ociVerifyProviders = []string{"cosign", "notation"}

// validateSourceVerify refuses a SourceVerify the source would not admit or
// could not use: a provider outside ociVerifyProviders, keyless cosign with no
// identity match, and an identity match whose issuer or subject is empty or not
// a Go regular expression. Keyless cosign is cosign without a SecretRef;
// source-controller hands its identity matches to cosign as they are, and
// cosign checks the signer's identity only when there is at least one, so
// without one any signer passes. The CRD requires issuer and subject without a
// minimum length, so an empty pattern, which matches every identity, would pass
// admission. kure refuses both, as either would verify nothing about the
// signer. A bad pattern would fail only once the source is reconciled. A
// pattern holding a character yamlUnsafe reports is refused as well: written
// literally it would not reach the source as written. No other rule across
// fields is checked. nil is no verification.
func validateSourceVerify(v *stack.SourceVerification, name string) error {
	if v == nil {
		return nil
	}
	if v.Provider != "" && !slices.Contains(ociVerifyProviders, v.Provider) {
		return errors.ResourceValidationError("BootstrapConfig", name, "sourceVerify.provider",
			fmt.Sprintf("%q is not a provider an OCIRepository verifies with: use one of %s",
				v.Provider, strings.Join(ociVerifyProviders, ", ")), nil)
	}
	if (v.Provider == "" || v.Provider == "cosign") && v.SecretRef == "" && len(v.MatchOIDCIdentity) == 0 {
		return errors.ResourceValidationError("BootstrapConfig", name, "sourceVerify.matchOIDCIdentity",
			"keyless cosign verification needs an identity match: without one, or a secretRef with the trusted keys, it accepts every signer", nil)
	}
	for i, m := range v.MatchOIDCIdentity {
		for _, p := range []struct{ field, pattern string }{{"issuer", m.Issuer}, {"subject", m.Subject}} {
			field := fmt.Sprintf("sourceVerify.matchOIDCIdentity[%d].%s", i, p.field)
			if p.pattern == "" {
				return errors.ResourceValidationError("BootstrapConfig", name, field,
					"an identity match needs a pattern: an empty one matches every signer", nil)
			}
			if _, err := regexp.Compile(p.pattern); err != nil {
				return errors.ResourceValidationError("BootstrapConfig", name, field,
					fmt.Sprintf("%q is not a Go regular expression", p.pattern), err)
			}
			if at := strings.IndexFunc(p.pattern, yamlUnsafe); at >= 0 {
				r, _ := utf8.DecodeRuneInString(p.pattern[at:])
				return errors.ResourceValidationError("BootstrapConfig", name, field,
					fmt.Sprintf("%q holds %U, which Flux's build does not keep as written; write it as the regular-expression escape \\x{%x}", p.pattern, r, r), nil)
			}
		}
	}
	return nil
}

// yamlUnsafe reports a character that sigs.k8s.io/yaml does not keep in a
// string: it marshals through JSON, which writes DEL, the C1 controls
// (U+0080 to U+009F) and the noncharacters U+FFFE and U+FFFF literally, and
// reads that JSON back as YAML 1.1, which folds NEL (U+0085) into a space as a
// line break and refuses the others. Other characters, C0 controls included,
// come back as written. kure's own output keeps such a character, but Flux's
// builds write every object with kustomize's AsYaml, which is that marshal:
// flux-operator's, which applies the verify patch, and kustomize-controller's,
// which applies the gotk sync source where the caller writes it into the tree
// the bootstrap Kustomization applies. A pattern holding one would come out
// changed or fail the build there
// (TestBootstrapSourceVerify_OperatorBuildRefuses).
func yamlUnsafe(r rune) bool {
	return (r >= 0x7f && r <= 0x9f) || r == 0xfffe || r == 0xffff
}

// sourceVerification converts SourceVerify to the source's spec.verify: an
// empty provider becomes the CRD's default, as the upstream field has no
// omitempty and an empty provider fails the enum; an empty Secret name sets no
// reference. nil when SourceVerify is unset.
func sourceVerification(config *stack.BootstrapConfig) *sourcev1.OCIRepositoryVerification {
	v := config.SourceVerify
	if v == nil {
		return nil
	}
	out := &sourcev1.OCIRepositoryVerification{Provider: v.Provider}
	if out.Provider == "" {
		out.Provider = ociVerifyProviders[0]
	}
	if v.SecretRef != "" {
		out.SecretRef = &meta.LocalObjectReference{Name: v.SecretRef}
	}
	for _, m := range v.MatchOIDCIdentity {
		out.MatchOIDCIdentity = append(out.MatchOIDCIdentity, sourcev1.OIDCIdentityMatch{Issuer: m.Issuer, Subject: m.Subject})
	}
	if v.TrustedRootSecretRef != "" {
		out.TrustedRootSecretRef = &meta.LocalObjectReference{Name: v.TrustedRootSecretRef}
	}
	return out
}

// syncObjectName is the name flux-operator gives the source and the
// Kustomization it generates for the sync: sync.name, or the FluxInstance's
// namespace when sync.name is empty.
func (bg *BootstrapGenerator) syncObjectName(config *stack.BootstrapConfig) string {
	if config.SyncName != "" {
		return config.SyncName
	}
	return bg.DefaultNamespace
}

// syncSourceTarget selects the source flux-operator generates for the sync
// (syncObjectName), for a FluxInstance kustomize patch: an OCIRepository or a
// GitRepository, the kind resolvedSourceKind names. The operator applies
// spec.kustomize patches to every object it builds, the sync source included.
// The OCI-only options (insecure, semver, verify) are refused with a
// GitRepository source, so their patches always select an OCIRepository.
func (bg *BootstrapGenerator) syncSourceTarget(config *stack.BootstrapConfig) *kustomize.Selector {
	return &kustomize.Selector{
		Group: sourcev1.GroupVersion.Group,
		Kind:  resolvedSourceKind(config),
		Name:  bg.syncObjectName(config),
	}
}

// syncKustomizationTarget selects the Kustomization flux-operator generates
// for the sync (syncObjectName), for a FluxInstance kustomize patch.
func (bg *BootstrapGenerator) syncKustomizationTarget(config *stack.BootstrapConfig) *kustomize.Selector {
	return &kustomize.Selector{
		Group: kustv1.GroupVersion.Group,
		Kind:  kustv1.KustomizationKind,
		Name:  bg.syncObjectName(config),
	}
}

// syncPrunePatch returns the FluxInstance kustomize patch that sets
// spec.prune on the Kustomization flux-operator generates for the sync to
// prune. The sync has no field for it, and the operator renders that
// Kustomization with prune: true whatever the FluxInstance says (flux-operator
// v0.64.0 internal/builder/templates.go:511). The patch is emitted only for an
// explicit BootstrapConfig.Prune: unset keeps the operator's prune: true
// (go-kure/kure#1088).
func (bg *BootstrapGenerator) syncPrunePatch(config *stack.BootstrapConfig, prune bool) kustomize.Patch {
	return kustomize.Patch{
		Patch:  fmt.Sprintf("- op: add\n  path: /spec/prune\n  value: %t\n", prune),
		Target: bg.syncKustomizationTarget(config),
	}
}

// controllerLabelKeys are the label keys a Flux controller stamps on the
// bootstrap source and Kustomization, overwriting any value
// BootstrapConfig.Labels gives them, with the controller that stamps each.
// They are exact keys, not prefixes: other keys under the same prefixes are
// not stamped. BootstrapConfig.Labels refuses every one in both modes, so a
// config means the same in either.
//
//   - app.kubernetes.io/managed-by, instance, version and part-of:
//     flux-operator's LabelTransformer (flux-operator v0.64.0
//     internal/builder/templates.go:407-419, labelsTmpl) sets them with
//     create: true on every object it builds, the sync source and
//     Kustomization included. The builder's kustomization lists that
//     transformer under transformers: (:24-26) and the FluxInstance's
//     spec.kustomize patches under patches: (:56, :164), and kustomize runs the
//     transformers: entries after its builtin patches, so the transformer has
//     the last word (TestBootstrapLabels_OperatorTransformerRunsLast).
//   - fluxcd.controlplane.io/name and namespace: flux-operator's owner labels.
//     After the build its FluxInstance reconciler has the ssa resource manager
//     set owner labels on every object it applies (internal/controller/fluxinstance_controller.go:490-494,
//     group fluxcd.controlplane.io from api/v1/groupversion_info.go:17), which
//     sets <group>/name and <group>/namespace unconditionally (fluxcd/pkg/ssa
//     v0.83.0 manager.go:66-77) and selects stale objects for garbage
//     collection by them (fluxinstance_controller.go:577).
//   - kustomize.toolkit.fluxcd.io/name and namespace: kustomize-controller's
//     owner labels, set the same way on every object a Kustomization applies
//     (kustomize-controller v1.10.1 internal/controller/kustomization_controller.go:485-489,
//     garbage collection :1504). They reach the gotk source and Kustomization
//     when the consumer writes them into the tree the bootstrap Kustomization
//     applies, the usual self-managed Flux bootstrap; kure returns the objects
//     and does not decide where they are written.
//
// The owner labels are set after any build, so no ordering decides them; they
// are refused rather than tested by ordering.
var controllerLabelKeys = []struct{ key, stampedBy string }{
	{"app.kubernetes.io/managed-by", "flux-operator's LabelTransformer"},
	{"app.kubernetes.io/instance", "flux-operator's LabelTransformer"},
	{"app.kubernetes.io/version", "flux-operator's LabelTransformer"},
	{"app.kubernetes.io/part-of", "flux-operator's LabelTransformer"},
	{"fluxcd.controlplane.io/name", "flux-operator's owner labels"},
	{"fluxcd.controlplane.io/namespace", "flux-operator's owner labels"},
	{"kustomize.toolkit.fluxcd.io/name", "kustomize-controller's owner labels"},
	{"kustomize.toolkit.fluxcd.io/namespace", "kustomize-controller's owner labels"},
}

// controllerLabelStamper returns the controller that stamps key
// (controllerLabelKeys), and "" for a key no Flux controller stamps.
func controllerLabelStamper(key string) string {
	for _, k := range controllerLabelKeys {
		if k.key == key {
			return k.stampedBy
		}
	}
	return ""
}

// controllerLabelList names every key of controllerLabelKeys with the
// controller that stamps it, for an error.
func controllerLabelList() string {
	parts := make([]string, len(controllerLabelKeys))
	for i, k := range controllerLabelKeys {
		parts[i] = k.key + " (" + k.stampedBy + ")"
	}
	return strings.Join(parts, ", ")
}

// validateBootstrapLabels refuses a BootstrapConfig.Labels the bootstrap
// source and Kustomization could not carry as given: a key a Flux controller
// stamps (controllerLabelKeys), a key that is not a qualified name and a value
// that is not a label value, as the API server checks them. Keys are checked
// in sorted order, so the refusal is the same on every run. It runs with or
// without SourceURL, in both modes. name is the object the error is about.
func validateBootstrapLabels(config *stack.BootstrapConfig, name string) error {
	for _, key := range slices.Sorted(maps.Keys(config.Labels)) {
		value := config.Labels[key]
		if stamper := controllerLabelStamper(key); stamper != "" {
			return errors.ResourceValidationError("BootstrapConfig", name, "labels",
				fmt.Sprintf("label %q is stamped on the bootstrap objects by %s, overwriting any value set here; "+
					"the keys Flux controllers stamp, refused in both modes, are %s", key, stamper, controllerLabelList()), nil)
		}
		if problems := validation.IsQualifiedName(key); len(problems) > 0 {
			return errors.ResourceValidationError("BootstrapConfig", name, "labels",
				fmt.Sprintf("label key %q is not a valid label key: %s", key, strings.Join(problems, "; ")), nil)
		}
		if problems := validation.IsValidLabelValue(value); len(problems) > 0 {
			return errors.ResourceValidationError("BootstrapConfig", name, "labels",
				fmt.Sprintf("label %q has value %q, which is not a valid label value: %s", key, value, strings.Join(problems, "; ")), nil)
		}
	}
	return nil
}

// bootstrapLabels returns the labels the bootstrap source and Kustomization
// carry: a copy of BootstrapConfig.Labels, so the emitted objects share no map
// with the config, when there are any and SourceURL is set; nil otherwise,
// which leaves metadata.labels out.
func bootstrapLabels(config *stack.BootstrapConfig) map[string]string {
	if config.SourceURL == "" || len(config.Labels) == 0 {
		return nil
	}
	return maps.Clone(config.Labels)
}

// syncLabelsPatches returns the FluxInstance kustomize patches that add
// metadata.labels (bootstrapLabels) to the source and the Kustomization
// flux-operator generates for the sync, in that order. The sync has no field
// for labels, and the operator's sync template writes none
// (internal/builder/templates.go:425-480), so each patch adds the whole map;
// the operator's LabelTransformer, and after the build its owner labels, then
// add their own keys to it (controllerLabelKeys). The body is written with
// pkg/io, which keeps every string as written: a value such as "true" or
// "1.0" stays a string.
func (bg *BootstrapGenerator) syncLabelsPatches(config *stack.BootstrapConfig) ([]kustomize.Patch, error) {
	var body kio.Buffer
	err := body.Marshal([]map[string]any{{
		"op":    "add",
		"path":  "/metadata/labels",
		"value": bootstrapLabels(config),
	}})
	if err != nil {
		return nil, errors.Wrap(err, "marshal the sync labels patch")
	}
	return []kustomize.Patch{
		{Patch: body.String(), Target: bg.syncSourceTarget(config)},
		{Patch: body.String(), Target: bg.syncKustomizationTarget(config)},
	}, nil
}

// syncInsecurePatch returns the FluxInstance kustomize patch that sets
// spec.insecure on the sync's OCIRepository (syncSourceTarget). The sync has no
// field for it.
func (bg *BootstrapGenerator) syncInsecurePatch(config *stack.BootstrapConfig) kustomize.Patch {
	return kustomize.Patch{
		Patch:  "- op: add\n  path: /spec/insecure\n  value: true\n",
		Target: bg.syncSourceTarget(config),
	}
}

// validateSourceSemVer refuses a SourceSemVer that would not select the
// source's revision: without SourceURL, where no source is generated; with a
// GitRepository source, which takes no semver range here; with a SourceRef,
// an explicit tag that would compete with the range; and a range that does not
// parse, which source-controller would reject only once the source is
// reconciled. name is the object the error is about. Both modes call it before
// building anything, as they call validateSourceAccess.
func validateSourceSemVer(config *stack.BootstrapConfig, name string) error {
	if config.SourceSemVer == "" {
		return nil
	}
	if config.SourceURL == "" {
		return errors.ResourceValidationError("BootstrapConfig", name, "sourceSemVer",
			"sourceSemVer needs sourceURL: without it no source is generated for it to apply to", nil)
	}
	if kind := resolvedSourceKind(config); kind != "OCIRepository" {
		return errors.ResourceValidationError("BootstrapConfig", name, "sourceSemVer",
			fmt.Sprintf("sourceSemVer applies to an OCIRepository source only, not a %s", kind), nil)
	}
	if config.SourceRef != "" {
		return errors.ResourceValidationError("BootstrapConfig", name, "sourceSemVer, sourceRef",
			"sourceSemVer and sourceRef both choose the OCI tag; set one of them", nil)
	}
	// source-controller parses ref.semver with the same library
	// (ocirepository_controller.go, semver.NewConstraint).
	if _, err := semver.NewConstraint(config.SourceSemVer); err != nil {
		return errors.ResourceValidationError("BootstrapConfig", name, "sourceSemVer",
			fmt.Sprintf("sourceSemVer %q is not a semver range", config.SourceSemVer), err)
	}
	return nil
}

// syncSemVerPatch returns the FluxInstance kustomize patch that replaces
// spec.ref on the sync's OCIRepository (syncSourceTarget) with ref.semver. The
// sync's ref is a tag only, rendered unquoted, so the range cannot go there: it
// stays the default tag, which the field requires and the patch replaces
// whole. The range is double-quoted, as unquoted a range such as ">=1.0.0" or
// "*" is YAML syntax; Go's quoting is YAML's for the characters a range that
// validateSourceSemVer admits can hold.
func (bg *BootstrapGenerator) syncSemVerPatch(config *stack.BootstrapConfig) kustomize.Patch {
	return kustomize.Patch{
		Patch:  "- op: replace\n  path: /spec/ref\n  value:\n    semver: " + strconv.Quote(config.SourceSemVer) + "\n",
		Target: bg.syncSourceTarget(config),
	}
}

// syncVerifyPatch returns the FluxInstance kustomize patch that adds
// spec.verify (sourceVerification) to the sync's OCIRepository
// (syncSourceTarget). The sync has no field for it, and the operator's
// template writes no spec.verify, so the patch adds it rather than replacing.
// The body is written with pkg/io, which keeps every string as written. Its
// patterns hold no character yamlUnsafe reports (validateSourceVerify), which
// the operator's build would change or fail on.
func (bg *BootstrapGenerator) syncVerifyPatch(config *stack.BootstrapConfig) (kustomize.Patch, error) {
	var body kio.Buffer
	err := body.Marshal([]map[string]any{{
		"op":    "add",
		"path":  "/spec/verify",
		"value": sourceVerification(config),
	}})
	if err != nil {
		return kustomize.Patch{}, errors.Wrap(err, "marshal the sync source's verify patch")
	}
	return kustomize.Patch{Patch: body.String(), Target: bg.syncSourceTarget(config)}, nil
}

// generateFluxSystemKustomization creates a Kustomization for the flux-system.
// Its spec.path is dir, the directory bootstrapDir names, "." for the root of
// the source. Its name is gotkKustomizationName, and its sourceRef names the
// source generateSource emits (gotkSourceName). Its labels are bootstrapLabels:
// none without SourceURL.
func (bg *BootstrapGenerator) generateFluxSystemKustomization(config *stack.BootstrapConfig, rootNode *stack.Node, dir string) client.Object {
	kust := &kustv1.Kustomization{
		TypeMeta: metav1.TypeMeta{
			APIVersion: kustv1.GroupVersion.String(),
			Kind:       "Kustomization",
		},
		ObjectMeta: metav1.ObjectMeta{
			Name:      bg.gotkKustomizationName(config),
			Namespace: bg.DefaultNamespace,
			Labels:    bootstrapLabels(config),
		},
		Spec: kustv1.KustomizationSpec{
			Interval: metav1.Duration{Duration: bg.DefaultInterval},
			Path:     dir,
			Prune:    pruneValue(config.Prune),
			SourceRef: kustv1.CrossNamespaceSourceReference{
				Kind: resolvedSourceKind(config),
				Name: gotkSourceName(config, rootNode),
			},
		},
	}

	return kust
}

// generateSource creates a source resource of the kind [resolvedSourceKind]
// names, so that the object emitted here and every reference to it elsewhere
// cannot disagree about what was created.
func (bg *BootstrapGenerator) generateSource(config *stack.BootstrapConfig, rootNode *stack.Node) (client.Object, error) {
	if resolvedSourceKind(config) == "GitRepository" {
		return bg.generateGitSource(config, rootNode)
	}
	return bg.generateOCISource(config, rootNode)
}

// generateGitSource creates a GitRepository source for bootstrap from config.
func (bg *BootstrapGenerator) generateGitSource(config *stack.BootstrapConfig, rootNode *stack.Node) (client.Object, error) {
	if config.SourceURL == "" {
		return nil, errors.ResourceValidationError("BootstrapConfig", gotkSourceName(config, rootNode), "sourceURL",
			"a GitRepository source requires sourceURL; there is no default repository", nil)
	}
	if err := checkDefaultInterval("BootstrapGenerator", bg.DefaultInterval); err != nil {
		return nil, err
	}

	gr := pubfluxcd.CreateGitRepository(gotkSourceName(config, rootNode), bg.DefaultNamespace)
	gr.Labels = bootstrapLabels(config)
	gr.Spec.URL = config.SourceURL
	gr.Spec.Interval = metav1.Duration{Duration: bg.DefaultInterval}

	if config.SourceRef != "" {
		pubfluxcd.SetGitRepositoryReference(gr, &sourcev1.GitRepositoryRef{Branch: config.SourceRef})
	}

	return gr, nil
}

// generateOCISource creates an OCI source for bootstrap from config.
func (bg *BootstrapGenerator) generateOCISource(config *stack.BootstrapConfig, rootNode *stack.Node) (client.Object, error) {
	if config.SourceURL == "" {
		return nil, errors.ResourceValidationError("BootstrapConfig", gotkSourceName(config, rootNode), "sourceURL",
			"an OCIRepository source requires sourceURL; there is no default registry", nil)
	}
	if err := checkDefaultInterval("BootstrapGenerator", bg.DefaultInterval); err != nil {
		return nil, err
	}

	// A SourceSemVer comes without a SourceRef (validateSourceSemVer), so the
	// range is the whole ref.
	ref := &sourcev1.OCIRepositoryRef{SemVer: config.SourceSemVer}
	if config.SourceSemVer == "" {
		ref.Tag = config.SourceRef
		if ref.Tag == "" {
			ref.Tag = DefaultSourceRef
		}
	}

	or := pubfluxcd.CreateOCIRepository(gotkSourceName(config, rootNode), bg.DefaultNamespace)
	or.Labels = bootstrapLabels(config)
	or.Spec.URL = config.SourceURL
	or.Spec.Interval = &metav1.Duration{Duration: bg.DefaultInterval}
	pubfluxcd.SetOCIRepositoryReference(or, ref)
	if config.SourceSecretRef != "" {
		pubfluxcd.SetOCIRepositorySecretRef(or, &meta.LocalObjectReference{Name: config.SourceSecretRef})
	}
	or.Spec.Provider = config.SourceProvider
	or.Spec.Insecure = config.SourceInsecure
	if config.SourceVerify != nil {
		pubfluxcd.SetOCIRepositoryVerify(or, sourceVerification(config))
	}

	return or, nil
}

// GenerateFluxInstance returns only the FluxInstance CR configured for
// the given bootstrap settings, without the full Flux Operator install bundle.
// Returns (nil, nil) when config is nil. Unlike GenerateBootstrap, this method
// does not check config.Enabled — the caller is responsible for that gate.
// An empty FluxVersion or Registry is an error, as on the bootstrap path.
//
// rules are the layout rules the tree is written with, as in
// GenerateBootstrap: the sync.path is the top directory of that tree, and
// invalid rules are an error whatever config is, nil included. The directory
// is asked for only when a sync is built (syncDir).
//
// GenerateFluxInstance cannot be stopped: GenerateFluxInstanceContext is the
// same call with a context.
func (bg *BootstrapGenerator) GenerateFluxInstance(config *stack.BootstrapConfig, rootNode *stack.Node, rules layout.LayoutRules) (*fluxv1.FluxInstance, error) {
	return bg.GenerateFluxInstanceContext(context.Background(), config, rootNode, rules)
}

// GenerateFluxInstanceContext is GenerateFluxInstance that a caller can stop
// with ctx, checked at entry only: the call builds one object and has no slow
// step. A done ctx ends it with no object and ctx.Err().
func (bg *BootstrapGenerator) GenerateFluxInstanceContext(ctx context.Context, config *stack.BootstrapConfig, rootNode *stack.Node, rules layout.LayoutRules) (*fluxv1.FluxInstance, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := rules.Validate(); err != nil {
		return nil, err
	}
	if err := validateSyncRootName(config, rootNode, rules); err != nil {
		return nil, err
	}
	if config == nil {
		return nil, nil
	}
	dir, err := syncDir(config, rootNode, rules)
	if err != nil {
		return nil, err
	}
	obj, err := bg.generateFluxInstance(config, dir)
	if err != nil {
		return nil, err
	}
	fi, ok := obj.(*fluxv1.FluxInstance)
	if !ok {
		return nil, errors.Errorf("internal error: generateFluxInstance returned unexpected type %T", obj)
	}
	return fi, nil
}

// requireDistribution returns an error naming each of FluxVersion and Registry
// that config leaves empty. Both go verbatim into the FluxInstance's
// spec.distribution, and a FluxInstance with an empty version or registry
// cannot work; it used to be written anyway, as `version: ""` and
// `registry: ""`. No default is filled in: the caller supplies both.
//
// This is flux-operator mode only. gotk mode reads the same two fields, and
// there an empty FluxVersion means the vendored release and an empty Registry
// the upstream one.
func requireDistribution(config *stack.BootstrapConfig) error {
	var keys, fields []string
	if config.FluxVersion == "" {
		keys, fields = append(keys, "fluxVersion"), append(fields, "FluxVersion")
	}
	if config.Registry == "" {
		keys, fields = append(keys, "registry"), append(fields, "Registry")
	}
	if len(fields) == 0 {
		return nil
	}
	return errors.ResourceValidationError("BootstrapConfig", FluxInstanceName, strings.Join(keys, ", "),
		fmt.Sprintf("flux-operator mode requires %s for the FluxInstance distribution; there is no default",
			strings.Join(fields, " and ")), nil)
}

// distributionVariants are the values the FluxInstance CRD admits for
// spec.distribution.variant. flux-operator exports no constants for them.
var distributionVariants = []string{
	"upstream-alpine",
	"enterprise-alpine",
	"enterprise-distroless",
	"enterprise-distroless-fips",
}

// validateDistributionVariant refuses a Variant the FluxInstance CRD would not
// admit. Empty is no variant. The message names the values to use instead.
func validateDistributionVariant(variant string) error {
	if variant == "" || slices.Contains(distributionVariants, variant) {
		return nil
	}
	return errors.ResourceValidationError("BootstrapConfig", FluxInstanceName, "variant",
		fmt.Sprintf("%q is not a Flux distribution variant: use one of %s",
			variant, strings.Join(distributionVariants, ", ")), nil)
}

// generateFluxInstance creates a FluxInstance for flux-operator mode. It is the
// one place both entry points build it, so the distribution check lives here.
// dir is the directory its sync applies (bootstrapDir).
func (bg *BootstrapGenerator) generateFluxInstance(config *stack.BootstrapConfig, dir string) (client.Object, error) {
	if err := requireDistribution(config); err != nil {
		return nil, err
	}
	if err := validateDistributionVariant(config.Variant); err != nil {
		return nil, err
	}
	if err := validateSourceAccess(config, FluxInstanceName); err != nil {
		return nil, err
	}
	if err := validateSourceSemVer(config, FluxInstanceName); err != nil {
		return nil, err
	}
	if err := validateBootstrapLabels(config, FluxInstanceName); err != nil {
		return nil, err
	}

	// ImagePullSecret is the controller images' pull secret, the one gotk mode
	// passes to its install options; empty leaves the field out.
	spec := fluxv1.FluxInstanceSpec{
		Distribution: fluxv1.Distribution{
			Version:         config.FluxVersion,
			Registry:        config.Registry,
			Variant:         config.Variant,
			ImagePullSecret: config.ImagePullSecret,
		},
	}

	// Add components if specified
	for _, comp := range config.Components {
		spec.Components = append(spec.Components, fluxv1.Component(comp))
	}

	// Add sync configuration if source is provided. Its interval is the
	// generator's, held to what Flux takes (checkDefaultInterval).
	if config.SourceURL != "" {
		if err := checkDefaultInterval("BootstrapGenerator", bg.DefaultInterval); err != nil {
			return nil, err
		}
		spec.Sync = &fluxv1.Sync{
			Name:     config.SyncName,
			Kind:     resolvedSourceKind(config),
			URL:      config.SourceURL,
			Ref:      resolvedSyncRef(config),
			Path:     syncPath(dir),
			Interval: &metav1.Duration{Duration: bg.DefaultInterval},
		}
		spec.Sync.PullSecret = config.SourceSecretRef
		spec.Sync.Provider = config.SourceProvider
		var patches []kustomize.Patch
		if config.SourceInsecure {
			patches = append(patches, bg.syncInsecurePatch(config))
		}
		if config.SourceSemVer != "" {
			patches = append(patches, bg.syncSemVerPatch(config))
		}
		if config.SourceVerify != nil {
			p, err := bg.syncVerifyPatch(config)
			if err != nil {
				return nil, err
			}
			patches = append(patches, p)
		}
		if config.Prune != nil {
			patches = append(patches, bg.syncPrunePatch(config, *config.Prune))
		}
		if len(config.Labels) > 0 {
			ps, err := bg.syncLabelsPatches(config)
			if err != nil {
				return nil, err
			}
			patches = append(patches, ps...)
		}
		if len(patches) > 0 {
			spec.Kustomize = &fluxv1.Kustomize{Patches: patches}
		}
	}

	// The name is not bg.bootstrapName(): the CRD accepts only FluxInstanceName
	// and rejects anything else at admission.
	fi := pubfluxcd.CreateFluxInstance(FluxInstanceName, bg.DefaultNamespace)
	fi.Spec = spec
	return fi, nil
}
