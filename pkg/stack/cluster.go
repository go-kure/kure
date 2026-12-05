package stack

import (
	"k8s.io/apimachinery/pkg/runtime/schema"
)

// Cluster describes a cluster configuration.
// A cluster configuration is a set of configurations that are packaged in one
// or more package units.
//
// # Dual Access Pattern
//
// Cluster exposes its fields (Name, Node, GitOps) as exported struct fields
// and also provides getter/setter methods (GetName/SetName, GetNode/SetNode,
// GetGitOps/SetGitOps). The getters and setters are thin wrappers that do not
// add validation; both access paths read and write the same underlying fields.
//
// This dual access pattern exists intentionally:
//
//   - Exported fields allow direct, concise access that is idiomatic in Go,
//     particularly useful in tests, internal code, and YAML
//     serialization/deserialization (struct tags operate on exported fields).
//   - Getter/setter methods provide an encapsulated API surface for library
//     consumers who may prefer method-based access or who want
//     to program against a future interface without depending on concrete
//     field layout.
//
// # Guidance for New Code
//
// Within the kure codebase (tests, internal packages, CLI commands), prefer
// direct field access for brevity:
//
//	c.Name = "prod"
//	fmt.Println(c.Node)
//
// When writing code that consumes the stack package as an external library,
// prefer the getter/setter methods so that any future validation or
// indirection can be introduced without breaking callers:
//
//	c.SetName("prod")
//	node := c.GetNode()
type Cluster struct {
	Name   string        `yaml:"name"`
	Node   *Node         `yaml:"node,omitempty"`
	GitOps *GitOpsConfig `yaml:"gitops,omitempty"`
}

// GitOpsConfig defines the GitOps tool configuration for the cluster
type GitOpsConfig struct {
	Type      string           `yaml:"type"` // "flux" or "argocd"
	Bootstrap *BootstrapConfig `yaml:"bootstrap,omitempty"`
}

// BootstrapConfig defines the bootstrap configuration for GitOps tools
type BootstrapConfig struct {
	// Common fields
	Enabled bool `yaml:"enabled"`

	// Flux-specific
	FluxMode string `yaml:"fluxMode,omitempty"` // "flux-operator" (default) or "gotk" (legacy)
	// FluxVersion selects the Flux release. In gotk mode, empty or the vendored
	// fluxcd.GotkVersion builds offline from the bundle kure ships; any other
	// value downloads manifests at generation time: the named release for a
	// "vX.Y.Z" value, and the latest release for anything else ("latest", or a
	// version without its "v"), as upstream flux2 resolves it. In
	// flux-operator mode it is the FluxInstance
	// distribution version, and required: an empty value is an error.
	FluxVersion string   `yaml:"fluxVersion,omitempty"`
	Components  []string `yaml:"components,omitempty"`
	// Registry is the container registry the Flux images are pulled from. In
	// gotk mode empty means the upstream registry. In flux-operator mode it is
	// the FluxInstance distribution registry, and required: an empty value is an
	// error, and no default is filled in. It does not move the flux-operator
	// Deployment's own image; see ImagePullSecret.
	Registry string `yaml:"registry,omitempty"`
	// Variant is the flavor of the Flux distribution stored in Registry. In
	// flux-operator mode it is the FluxInstance distribution variant: one of
	// upstream-alpine, enterprise-alpine, enterprise-distroless and
	// enterprise-distroless-fips, any other value being an error, and empty
	// leaves the field out. Flux Operator documents it as required when
	// Registry is a third-party registry, such as a mirror; kure does not
	// enforce that. gotk mode builds no FluxInstance, so there GenerateBootstrap
	// refuses any value.
	Variant string `yaml:"variant,omitempty"`
	// ImagePullSecret names the Kubernetes Secret used to pull the Flux
	// controller images, in both modes: in gotk mode it is the install
	// option that adds the secret to every controller Deployment, in
	// flux-operator mode the FluxInstance distribution's imagePullSecret.
	// Empty sets none. It is for the controller images only, not a
	// credential for the sync source.
	//
	// In flux-operator mode neither Registry nor ImagePullSecret reaches the
	// flux-operator Deployment in the vendored install bundle: its image is
	// pulled as upstream ships it, from its own registry and with no pull
	// secret.
	ImagePullSecret string `yaml:"imagePullSecret,omitempty"`

	// Source configuration
	SourceKind string `yaml:"sourceKind,omitempty"` // "GitRepository" or "OCIRepository"
	SourceURL  string `yaml:"sourceURL,omitempty"`  // OCI/Git repository URL
	SourceRef  string `yaml:"sourceRef,omitempty"`  // Tag/branch/ref

	// SourceSemVer selects the OCI tag by a semver range, such as ">=1.0.0
	// <2.0.0", instead of the fixed tag SourceRef names: ref.semver on the gotk
	// OCIRepository. A FluxInstance sync takes only a tag, so in flux-operator
	// mode it is a spec.kustomize patch replacing spec.ref on the OCIRepository
	// the operator generates for the sync. It applies to an OCIRepository
	// source only, and only with SourceURL set; it is an error with a
	// GitRepository source, without SourceURL, with a SourceRef (the range and
	// an explicit tag cannot both choose the revision) and when it does not
	// parse as a range. Empty leaves the ref to SourceRef as before.
	SourceSemVer string `yaml:"sourceSemVer,omitempty"`

	// Source access. These options apply to an OCIRepository source only, and
	// only with SourceURL set; any of them with a GitRepository source or
	// without SourceURL is an error. Unset, the source is generated as before.
	//
	// SourceSecretRef names the Secret, of type kubernetes.io/dockerconfigjson,
	// holding the registry credentials for the source: spec.secretRef on the
	// gotk OCIRepository, spec.sync.pullSecret on the FluxInstance. It is not
	// ImagePullSecret, which is for the Flux controller images.
	SourceSecretRef string `yaml:"sourceSecretRef,omitempty"`
	// SourceProvider is the OIDC provider the source authenticates with: one
	// of generic, aws, azure and gcp. spec.provider on the gotk OCIRepository,
	// spec.sync.provider on the FluxInstance.
	SourceProvider string `yaml:"sourceProvider,omitempty"`
	// SourceInsecure lets the source pull from a plain-HTTP registry:
	// spec.insecure on the gotk OCIRepository. A FluxInstance sync has no such
	// field, so in flux-operator mode it is a spec.kustomize patch setting
	// spec.insecure on the OCIRepository the operator generates for the sync.
	SourceInsecure bool `yaml:"sourceInsecure,omitempty"`
	// SourceVerify, when set, makes the source verify the OCI artifact's
	// signature before Flux applies it: spec.verify on the gotk OCIRepository.
	// A FluxInstance sync has no such field, so in flux-operator mode it is a
	// spec.kustomize patch adding spec.verify to the OCIRepository the
	// operator generates for the sync. Its provider must be cosign or
	// notation, and each identity's issuer and subject non-empty Go regular
	// expressions holding no DEL, C1 control or noncharacter U+FFFE or U+FFFF
	// literally (an escape such as \x{85} matches one); anything else is an
	// error.
	SourceVerify *SourceVerification `yaml:"sourceVerify,omitempty"`

	// SyncName names the bootstrap source and Kustomization in both modes: in
	// flux-operator mode the ones the FluxInstance sync creates
	// (spec.sync.name), in gotk mode the OCIRepository or GitRepository and the
	// Kustomization kure emits, whose sourceRef follows. It has no effect
	// without SourceURL, because no source is emitted then in either mode.
	// Empty keeps each mode's names: the operator names both after the
	// FluxInstance's namespace; gotk names the source after the root node and
	// the Kustomization after the generator's BootstrapName. The CRD caps it
	// at 63 characters and makes it immutable once set, so changing it means
	// recreating the FluxInstance; in gotk mode it means new objects under the
	// new name, and the gotk generator refuses a value that is not a valid Flux
	// Kustomization name (ValidateKustomizationName).
	SyncName string `yaml:"syncName,omitempty"`

	// Prune controls garbage collection on the bootstrap Kustomization. Set,
	// it reaches that Kustomization in both modes: spec.prune in gotk mode,
	// a spec.kustomize patch setting spec.prune on the sync Kustomization
	// the operator generates in flux-operator mode (go-kure/kure#1088).
	// Unset keeps each mode's default. In gotk mode that is prune: false: the
	// upstream field is required with no omitempty, so it cannot be left out
	// of the YAML, and an unset input is not a request for destructive
	// garbage collection. In flux-operator mode it is the operator's
	// prune: true.
	Prune *bool `yaml:"prune,omitempty"`

	// Labels are set on the bootstrap source and Kustomization in both modes:
	// metadata.labels on the OCIRepository or GitRepository and the
	// Kustomization kure emits in gotk mode, and in flux-operator mode two
	// spec.kustomize patches adding metadata.labels to the source and the
	// Kustomization the operator generates for the sync. Like SyncName it has
	// no effect without SourceURL, because no source is emitted then in either
	// mode; the gotk Kustomization emitted without one carries no labels.
	// Empty or nil keeps the output as before. The map is copied, not
	// shared.
	//
	// Every key must be a qualified name and every value a label value, as
	// Kubernetes takes them, and the keys a Flux controller stamps on these
	// objects, overwriting a value set here, are refused in both modes:
	//   - app.kubernetes.io/managed-by, app.kubernetes.io/instance,
	//     app.kubernetes.io/version and app.kubernetes.io/part-of, which
	//     flux-operator's LabelTransformer sets on every object it builds
	//     after the FluxInstance patches;
	//   - fluxcd.controlplane.io/name and fluxcd.controlplane.io/namespace,
	//     flux-operator's owner labels on every object it applies;
	//   - kustomize.toolkit.fluxcd.io/name and
	//     kustomize.toolkit.fluxcd.io/namespace, kustomize-controller's owner
	//     labels on every object a Kustomization applies, the gotk source and
	//     Kustomization included when they are written into the tree the
	//     bootstrap Kustomization applies.
	//
	// Anything else is an error, with or without SourceURL.
	Labels map[string]string `yaml:"labels,omitempty"`

	// ArgoCD-specific (mock for now)
	ArgoCDVersion   string `yaml:"argoCDVersion,omitempty"`
	ArgoCDNamespace string `yaml:"argoCDNamespace,omitempty"`
}

// SourceVerification is source-controller's OCIRepositoryVerification in
// kure's own type, so this package takes no Flux API dependency. Provider is
// cosign, the default when empty, or notation. SecretRef and
// TrustedRootSecretRef name Secrets in the source's namespace, holding the
// trusted public keys and a Sigstore trusted_root.json; empty sets neither.
// Cosign without SecretRef is keyless and needs at least one
// MatchOIDCIdentity: with none it would accept every signer.
type SourceVerification struct {
	Provider             string              `yaml:"provider,omitempty"`
	SecretRef            string              `yaml:"secretRef,omitempty"`
	MatchOIDCIdentity    []OIDCIdentityMatch `yaml:"matchOIDCIdentity,omitempty"`
	TrustedRootSecretRef string              `yaml:"trustedRootSecretRef,omitempty"`
}

// OIDCIdentityMatch matches a keyless cosign signature's certificate: Issuer
// and Subject are Go regular expressions, both required. A signature is
// verified when any one match in the list holds.
type OIDCIdentityMatch struct {
	Issuer  string `yaml:"issuer"`
	Subject string `yaml:"subject"`
}

// Node represents a hierarchic structure holding all deployment bundles
// each tree has a list of children, which can be a deployment, or a subtree
// It could match a kubernetes cluster's full configuration, or it could be just
// a part of that, when parts are e.g. packaged in different OCI artifacts
// Tree's with a common PackageRef are packaged together
type Node struct {
	// Name identifies the application set.
	Name string `yaml:"name"`
	// ParentPath is the hierarchical path to the parent node (e.g., "cluster/infrastructure")
	// Empty for root nodes. This avoids circular references while maintaining hierarchy.
	ParentPath string `yaml:"parentPath,omitempty"`
	// Children list child bundles
	Children []*Node `yaml:"children,omitempty"`
	// PackageRef identifies in which package the tree of resources get bundled together
	// If undefined, the PackageRef of the parent is inherited
	PackageRef *schema.GroupVersionKind `yaml:"packageref,omitempty"`
	// Bundle holds the applications that get deployed on this level
	Bundle *Bundle `yaml:"bundle,omitempty"`
	// KustomizationName names the node's own Flux Kustomization. A node has
	// one only under the layout rule FluxPlacement FluxIntegratedPerLayout,
	// and only when its directory renders no bundle: a group of nodes, or a
	// node above its bundle's own directory (BundleGrouping GroupByName).
	// Empty means the derived name, the node's directory path with "/"
	// replaced by "-" and "-node" appended. Set on any other node (one whose
	// directory renders its bundle, one NodeGrouping GroupFlat merges into
	// its parent, the node whose directory is the top of the written tree)
	// or under another placement, the field is refused, not ignored; so are
	// DependsOn and NamedDependsOn. The name in effect, set or derived, must
	// be one Flux can reconcile (ValidateKustomizationName): the Flux
	// workflow refuses any other where it creates the Kustomization and does
	// not shorten a derived name, so one that is too long is fixed by
	// setting this field.
	//
	// The layout walker copies this field and NamedDependsOn onto the node's
	// layout, and the Kustomization is built from the layout. Set them before
	// the walk: a name or an entry the node has and its layout does not
	// carry is refused, not ignored.
	KustomizationName string `yaml:"kustomizationName,omitempty"`
	// DependsOn lists nodes whose Kustomizations must be ready before this
	// node's is applied. Each is written into spec.dependsOn under the
	// target's Kustomization name in effect: its KustomizationName, or the
	// derived name. A target without a Kustomization of its own is refused.
	DependsOn []*Node `yaml:"-"`
	// NamedDependsOn lists Kustomizations this node's depends on, by name.
	// The names are written into spec.dependsOn as given, after DependsOn.
	// An entry is a caller-supplied reference: it need not belong to a node
	// of this cluster, and its value is not checked. An empty or a repeated
	// entry is refused (ValidateCluster), and so is an entry that names the
	// Kustomization of a node in DependsOn.
	NamedDependsOn []string `yaml:"namedDependsOn,omitempty"`

	// Internal fields for runtime hierarchy navigation (not serialized)
	parent  *Node            `yaml:"-"` // Runtime parent reference for efficient traversal
	pathMap map[string]*Node `yaml:"-"` // Runtime path lookup map (shared across tree)
}

// NewCluster creates a Cluster with the provided metadata.
func NewCluster(name string, tree *Node) *Cluster {
	return &Cluster{Name: name, Node: tree}
}

// GetName Helper getters.
func (c *Cluster) GetName() string          { return c.Name }
func (c *Cluster) GetNode() *Node           { return c.Node }
func (c *Cluster) GetGitOps() *GitOpsConfig { return c.GitOps }

// SetName Setters for metadata fields.
func (c *Cluster) SetName(n string)          { c.Name = n }
func (c *Cluster) SetNode(t *Node)           { c.Node = t }
func (c *Cluster) SetGitOps(g *GitOpsConfig) { c.GitOps = g }

func (n *Node) GetName() string                         { return n.Name }
func (n *Node) GetParent() *Node                        { return n.parent }
func (n *Node) GetParentPath() string                   { return n.ParentPath }
func (n *Node) GetChildren() []*Node                    { return n.Children }
func (n *Node) GetPackageRef() *schema.GroupVersionKind { return n.PackageRef }
func (n *Node) GetBundle() *Bundle                      { return n.Bundle }

func (n *Node) SetName(name string)                        { n.Name = name }
func (n *Node) SetParentPath(path string)                  { n.ParentPath = path }
func (n *Node) SetChildren(children []*Node)               { n.Children = children }
func (n *Node) SetPackageRef(ref *schema.GroupVersionKind) { n.PackageRef = ref }
func (n *Node) SetBundle(bundle *Bundle)                   { n.Bundle = bundle }

// SetParent sets the parent node and updates the ParentPath accordingly.
// This method maintains both the serializable path and runtime reference.
func (n *Node) SetParent(parent *Node) {
	n.parent = parent
	if parent == nil {
		n.ParentPath = ""
	} else {
		n.ParentPath = parent.GetPath()
	}
}

// GetPath returns the full hierarchical path of this node.
func (n *Node) GetPath() string {
	if n.ParentPath == "" {
		return n.Name
	}
	return n.ParentPath + "/" + n.Name
}

// InitializePathMap builds the runtime path lookup map for efficient hierarchy navigation.
// This should be called on the root node after the tree structure is complete.
func (n *Node) InitializePathMap() {
	pathMap := make(map[string]*Node)
	n.buildPathMap(pathMap, "")
	n.setPathMapRecursive(pathMap)
}

// buildPathMap recursively builds the path to node mapping.
func (n *Node) buildPathMap(pathMap map[string]*Node, parentPath string) {
	currentPath := n.Name
	if parentPath != "" {
		currentPath = parentPath + "/" + n.Name
	}

	pathMap[currentPath] = n

	for _, child := range n.Children {
		child.buildPathMap(pathMap, currentPath)
	}
}

// setPathMapRecursive sets the path map reference on all nodes in the tree.
func (n *Node) setPathMapRecursive(pathMap map[string]*Node) {
	n.pathMap = pathMap

	// Set parent runtime reference from path
	if n.ParentPath != "" {
		if parent, exists := pathMap[n.ParentPath]; exists {
			n.parent = parent
		}
	}

	for _, child := range n.Children {
		child.setPathMapRecursive(pathMap)
	}
}
