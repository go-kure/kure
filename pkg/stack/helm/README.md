# pkg/stack/helm

Client-side Helm chart rendering and hook-phase splitting for GitOps deployment.

## Overview

This package provides two utilities:

- **`RenderChart`** — pulls a Helm chart from an OCI registry or HTTP Helm repository and renders its
  templates locally (equivalent to `helm template`), returning multi-document YAML.
- **`SplitByHookWeight`** — groups rendered Helm manifests by hook phase and weight
  for ordered FluxCD Kustomization generation.

No Kubernetes cluster connection is required.

Each Go block on this page, except the two marked as excerpts, is the body of an `Example`
function in `example_test.go`: it imports this package as `helm`,
`github.com/go-kure/kure/pkg/io`, and `fmt`. `go test` runs the `SplitByHookWeight` example and
checks its output; it compiles the `RenderChart` examples without running them, because they
pull a chart from a registry.

## RenderChart

**OCI registry:**

<!-- doc-example: pkg/stack/helm ExampleRenderChart -->
```go
manifests, err := helm.RenderChart(
    "oci://registry.example.com/charts/cilium", // OCI chart URL
    "1.16.5", // chart version
    map[string]any{ // value overrides (merged on top of chart defaults)
        "kubeProxyReplacement": true,
        "ipam": map[string]any{
            "mode": "kubernetes",
        },
    },
)
if err != nil {
    panic(err)
}
// manifests is multi-doc YAML suitable for kubectl apply -f -
fmt.Print(string(manifests))
```
<!-- doc-example:end -->

**HTTP/HTTPS repository (public only):**

<!-- doc-example: pkg/stack/helm ExampleRenderChart_http -->
```go
manifests, err := helm.RenderChart(
    "https://charts.bitnami.com/bitnami/redis", // repo base URL + chart name
    "19.0.0",
    map[string]any{"replicaCount": 3},
)
if err != nil {
    panic(err)
}
fmt.Print(string(manifests))
```
<!-- doc-example:end -->

The chart name is the last path segment; the rest is the repository base URL.
HTTP repositories must be publicly accessible — basic auth, client TLS, and
other credential mechanisms are not supported.

**Release identity (optional):**

By default rendering uses release name `"release"` in namespace `"default"`.
Pass `RenderOption`s to override either:

<!-- doc-example: pkg/stack/helm ExampleWithReleaseName -->
```go
values := map[string]any{"kubeProxyReplacement": true}

manifests, err := helm.RenderChart(
    "oci://registry.example.com/charts/cilium",
    "1.16.5",
    values,
    helm.WithReleaseName("my-cilium"),
    helm.WithNamespace("kube-system"),
)
if err != nil {
    panic(err)
}
fmt.Print(string(manifests))
```
<!-- doc-example:end -->

**Kubernetes version (optional):**

A render has no cluster to ask, so `.Capabilities.KubeVersion` is the Helm library's default one.
`WithKubeVersion` names the version to render for, in the forms `helm template --kube-version` reads
(`1.35`, `v1.35.2`); anything it cannot read is an error before a chart is fetched. The rest of
`.Capabilities`, `APIVersions` included, stays the Helm library's.

<!-- doc-example: pkg/stack/helm ExampleWithKubeVersion -->
```go
manifests, err := helm.RenderChart(
    "oci://registry.example.com/charts/cilium",
    "1.16.5",
    nil,
    // the version of the cluster the manifests are for
    helm.WithKubeVersion("1.35.2"),
)
if err != nil {
    panic(err)
}
fmt.Print(string(manifests))
```
<!-- doc-example:end -->

With a version given, the chart's `kubeVersion` constraint in Chart.yaml is judged, as `helm install`
judges it: a chart the version does not fit is refused, and the error names the constraint and the
version. That refusal is a `*helm.KubeVersionError` holding both, which `errors.As` finds, so a caller
can tell it from a chart that could not be fetched or rendered. A constraint Helm cannot read fits no
version, so it is refused the same way. Subcharts' constraints are not judged.
Without the option no constraint is judged. A version such as `1.35` counts as `1.35.0`, so give the
patch level if you know it. Helm itself installs no chart with `apiVersion: v3`; kure renders one and
judges its constraint the same way.

**Digest pinning (OCI only, optional):**

`WithDigest` pins an OCI chart to a manifest digest: `RenderChart` renders the manifest with that
digest and nothing else. It still pulls `chartURL:version`, then compares the digest of the
manifest it received with the pinned one. When they differ and the received manifest is an OCI
image index listing an image manifest with the pinned digest, `RenderChart` pulls that child on its
own, by digest, and renders it: this is how one chart is rendered out of a multi-chart index. The
tag then only finds the index; the content is fixed by the digest. Any other difference is an error
naming both digests, before rendering anything, so a tag re-pushed with other content is refused
instead of rendered. The digest must be `sha256:` followed by 64 lowercase hex characters; any
other value, the empty string included, is refused before the pull. HTTP repositories have no
manifest digest, so `RenderChart` refuses `WithDigest` for them.

<!-- doc-example: pkg/stack/helm ExampleWithDigest -->
```go
manifests, err := helm.RenderChart(
    "oci://registry.example.com/charts/cilium",
    "1.16.5",
    nil,
    // the manifest digest 1.16.5 is pinned to; any other is an error
    helm.WithDigest("sha256:3f1c5a9e0b7d2468ace13579bdf02468ace13579bdf02468ace13579bdf02468"),
)
if err != nil {
    panic(err)
}
fmt.Print(string(manifests))
```
<!-- doc-example:end -->

**Digest version (OCI only, optional):**

Flux's helm-controller installs an OCI chart from an `OCIRepository` source at a version that
carries the source's digest: the chart's semver version with its build metadata replaced by the
first 12 hex characters of the manifest digest (`1.16.5` becomes `1.16.5+3f1c5a9e0b7d`).
`WithDigestVersion` renders at that same version, computed from the digest of the manifest the
pull received, so every template that prints `.Chart.Version`, such as the conventional
`helm.sh/chart` label, matches the release helm-controller makes. The version string follows
helm-controller v1.7.1's `mutateChartWithSourceRevision`. Combined with `WithDigest`, the
digest is checked first. As helm-controller refuses to install them, a chart version that is not
semver, a semver tag (with `_` read as `+`, the OCI tag form) naming another version than the
chart's, build metadata aside, and a chart that is not a Helm v2 API chart (`apiVersion: v1` or
`v2`) are refused; a tag that is not semver is not compared. HTTP repositories have no manifest
digest, so `RenderChart` refuses `WithDigestVersion` for them. A root that reaches more than one
manifest is refused before any chart is loaded (see Notes), so the version is not computed for a
chart picked among several. A child `WithDigest` selects from an image index is versioned from its
own digest, and the tag check applies to that child's chart version. The single child of an index
naming one image manifest, rendered without `WithDigest` selecting it, is versioned from the index
digest.

<!-- doc-example: pkg/stack/helm ExampleWithDigestVersion -->
```go
manifests, err := helm.RenderChart(
    "oci://registry.example.com/charts/cilium",
    "1.16.5",
    nil,
    // .Chart.Version renders as 1.16.5+<first 12 hex of the pulled digest>,
    // the version Flux's helm-controller installs the chart at
    helm.WithDigestVersion(),
)
if err != nil {
    panic(err)
}
fmt.Print(string(manifests))
```
<!-- doc-example:end -->

**URL check (optional):**

`WithURLCheck` takes a function that is asked about the URL of every HTTP request a chart fetch
makes, before it is sent. The first error it returns stops the render: no request is allowed after
it, though one allowed before it may still be sent, and `RenderChart` returns an error that names the
host and wraps that error. For an HTTP repository the check covers the index, the archive the index
names (an `oci://` one included) and their redirects. For an OCI chart it covers the registry, its
token service and blob redirects. One render does not call the function concurrently. It may be
asked about a URL more than once, and may not be asked again when Go's transport resends a request it
allowed.

The check does not cover:

- the IP address a host name resolves to (see the address check);
- a proxy set in the environment (the check sees the target URL);
- a Docker credential helper, a separate program that makes its own requests;
- a chart served from a content source, which makes no request;
- `RenderChartFromArchive`, which makes no request either.

**Address check (optional):**

`WithAddressCheck` takes a function that is asked, at dial time, about each IP address a chart
fetch attempts to connect to, together with the host name being dialled. It covers the same
requests as the URL check. A refused connection is not made. When a dial that met a refusal reaches
no address, the render stops, and the error names the host and address and wraps the function's
error. So does a render that fails for another reason while that dial is still under way, a deadline
or a cancel say: the request ended before the dial did, and the dial had reached no address. A dial
that connects clears the refusal it met, and only its own: one that another dial still under way met
stays.
`CheckPublicAddress` refuses unspecified, loopback, private, link-local,
shared, multicast and reserved addresses; a reserved range is refused whole, the few public
addresses in some of them included. In IPv6 `2d00::/8`, `2e00::/7` and `3000::/4` are reserved
ranges, and other unallocated space is not refused. To allow an internal source, return nil for it before calling `CheckPublicAddress`. To
refuse plain `http://`, use `WithURLCheck`, which also sees the archive URL a repository index
names:

<!-- doc-example: pkg/stack/helm ExampleWithAddressCheck -->
```go
// where the internal charts are served from
internal := netip.MustParsePrefix("10.20.0.0/16")

manifests, err := helm.RenderChart(
    "https://charts.example.com/myapp", "1.0.0", nil,
    helm.WithAddressCheck(func(_ string, addr netip.AddrPort) error {
        if internal.Contains(addr.Addr()) {
            return nil // allowed on purpose
        }
        return helm.CheckPublicAddress(addr.Addr())
    }),
    // refuse plain http:// on every request
    helm.WithURLCheck(func(u *url.URL) error {
        if u.Scheme != "https" {
            return errors.New("only https is allowed")
        }
        return nil
    }),
)
if err != nil {
    panic(err)
}
fmt.Print(string(manifests))
```
<!-- doc-example:end -->

What it does not cover:

- The target behind a proxy set in the environment. The function sees the proxy's address.
- A Docker credential helper. It makes its own requests.
- A chart served from a content source, and `RenderChartFromArchive`. Neither makes a request.
- An internal service on a public address. Refuse it in your own function.
- A source allowed by host name. It is reached wherever that name resolves.
- A NAT64 prefix of your own network. `CheckPublicAddress` knows `64:ff9b::/96` only.

**Content source (optional):**

`WithContentSource` lets a caller that keeps the charts it has fetched serve one again without the
network, and learn which hosts a fetch touched. `RenderChart` asks the source's `Lookup` before
any network call; on a miss it fetches as usual and hands the archive, the OCI manifest and every
host a request went to (the registry, the host of its token service when it answers with a bearer
challenge, each blob redirect, an HTTP repository's index and archive hosts, each redirect hop) to
`Store`. A failing `Lookup` is a miss and a failing `Store` is
ignored, so a source never fails a render and never changes its output: a stored copy renders
byte for byte as the fetched one. kure keeps no store and applies no host policy to a stored copy;
the caller checks `Hosts` against its own before it serves one, and decides for itself whether a
token service host counts.

A stored OCI copy is checked as a pulled child is: its manifest is no index, names no subject and
no manifest as its config or a layer; its config is a Helm chart config; it has one chart layer, whose digest is the archive's; the
archive loads; and with `WithDigest` its manifest has the pinned digest, so the pin is the trust
root. The checks of an unpinned tag's root cannot run, because the root is not stored: the source
vouches for which bytes belong to an unpinned tag. A stored copy of an HTTP repository's chart has no
manifest to check either: one stored before kure checked the `oci://` archive an index names is served as
stored. A call with `WithDigestVersion` and no
`WithDigest` is never served from the source, because a tag that resolves to an image index naming
one image manifest is versioned from the index digest, which the stored child does not carry; it
is fetched and still stored. Any failed check is a miss and the fetch runs. A URL scheme other than
`oci://`, `http://` and `https://` is refused as before and never asked of the source.

`RenderChartFromArchive` renders the bytes of a chart's `.tgz` and fetches nothing; it refuses
`WithDigest` and `WithDigestVersion`, as an archive has no manifest digest. This holds for a render
served from a source too: a chart is fetched only by a miss. Every render validates the values
against the chart's `values.schema.json`. A `$ref` that would make Helm load an `http`, `https` or
`file` document, a relative path included, fails the render with an error naming it. One within the
schema (`#/...`), or to a JSON Schema meta-schema the validator carries, is resolved.

<!-- doc-example:excerpt a source's two methods; the caller supplies the store -->
```go
out, err := helm.RenderChart(
    "oci://registry.example.com/charts/cilium", "1.16.5", nil,
    helm.WithDigest(pin),
    helm.WithContentSource(store), // store implements helm.ContentSource
)
```

## API

<!-- doc-example:excerpt the declarations from render.go, not calls -->
```go
// RenderChart pulls a Helm chart and renders it client-side, returning multi-doc YAML.
// The documents come in Helm's install order by kind (see Notes); the files of
// the chart's crds/ directory are not part of the result.
//
// OCI registries: chartURL must start with "oci://". Authentication asks Helm's
// credential store (its registry config and the helpers that config names, or,
// when the config holds no authentication, the platform's default helper if one
// is installed), then the local Docker credential store (~/.docker/config.json)
// for a host the first returns no credential for. A token realm on a private or
// shared address is refused, unless its host name is the registry's own.
//
// HTTP repositories: chartURL must start with "http://" or "https://", with the
// chart name as the last path segment (e.g. "https://charts.example.com/myapp").
// Only public unauthenticated repositories are supported. An index of such a
// repository may name an oci:// archive: RenderChart pulls it by the reference
// in that URL, with or without a check option, and refuses it on the same
// grounds as an oci:// chart URL (see Notes).
//
// version is the chart version tag (e.g. "1.16.5").
// values are merged on top of the chart's default values.
// opts customizes the release identity; see WithReleaseName and WithNamespace.
// WithKubeVersion renders for a given Kubernetes version. WithDigest pins an
// OCI chart to a manifest digest; WithDigestVersion renders it at its
// digest-qualified version.
// An OCI image index is rendered only when it names exactly one image
// manifest, or when WithDigest names one of the image manifests it lists;
// either child is pulled and rendered on its own. Any other index, a root
// naming a subject or naming a manifest as its config or a layer, and a child
// doing either or holding an index, are refused (see Notes).
func RenderChart(chartURL, version string, values map[string]any, opts ...RenderOption) ([]byte, error)

// RenderOption customizes how a chart is rendered: the release identity, the
// Kubernetes version it renders for, the digest an OCI chart must match, or the
// version an OCI chart renders at.
type RenderOption func(*renderOptions)

// WithReleaseName sets the release name used during rendering.
func WithReleaseName(name string) RenderOption

// WithNamespace sets the release namespace used during rendering.
func WithNamespace(namespace string) RenderOption

// WithKubeVersion renders for a Kubernetes version, as `helm template
// --kube-version` reads it, and refuses a chart whose Chart.yaml kubeVersion it
// does not fit, with a *KubeVersionError.
func WithKubeVersion(version string) RenderOption

// KubeVersionError is the refusal of a chart whose Chart.yaml kubeVersion does
// not fit the version WithKubeVersion gave.
type KubeVersionError struct {
	Constraint string // the chart's kubeVersion
	Version    string // the Kubernetes version, "1.35" written as "v1.35"
}

// WithURLCheck asks check about the URL of every HTTP request a chart fetch
// makes; an error refuses the request and stops the render.
func WithURLCheck(check func(u *url.URL) error) RenderOption

// WithAddressCheck asks check, at dial time, about each IP address a chart
// fetch attempts to connect to; an error refuses the connection.
func WithAddressCheck(check func(host string, addr netip.AddrPort) error) RenderOption

// CheckPublicAddress returns an error naming the class of an address it
// refuses as not public.
func CheckPublicAddress(addr netip.Addr) error

// WithDigest pins an OCI chart to a manifest digest ("sha256:" + 64 lowercase
// hex). A pulled image index listing an image manifest with that digest has
// that child pulled on its own and rendered; any other manifest with another
// digest is an error; HTTP repositories refuse the option.
func WithDigest(digest string) RenderOption

// WithDigestVersion renders an OCI chart at the version Flux's helm-controller
// installs it as: the chart's semver version with its build metadata replaced
// by the first 12 hex characters of the pulled manifest digest. Non-semver
// versions, a semver tag naming another version, non-v2 charts and HTTP
// repositories are refused. A root that reaches more than one manifest is
// refused before any chart is loaded; a child WithDigest selects is versioned
// from its own digest, the single child of a one-manifest index from the
// index digest.
func WithDigestVersion() RenderOption

// ContentKey names a chart a ContentSource is asked for: Kind "chart", the
// URL (an OCI chart URL as given, an HTTP repository URL without the chart
// name), Chart (HTTP only), Version and, for a pinned call, Digest.
type ContentKey struct {
	Kind, URL, Chart, Version, Digest string
}

// Content is a fetched chart: its archive, an OCI chart's manifest (empty for
// an HTTP chart) and every host a request went to during the fetch.
type Content struct {
	Data, Manifest []byte
	Hosts          []string
}

// ContentSource is a caller's store of fetched charts. A Lookup error is a
// miss; a Store error is ignored.
type ContentSource interface {
	Lookup(ctx context.Context, key ContentKey) (c Content, ok bool, err error)
	Store(ctx context.Context, key ContentKey, c Content) error
}

// WithContentSource serves a chart from src when it holds a copy that passes
// the checks of a fetched one, and hands src each chart it fetched.
func WithContentSource(src ContentSource) RenderOption

// WithContext lets the caller stop the render with ctx. A done ctx makes
// RenderChart return an error matching ctx.Err() under errors.Is. ctx is checked
// before the render starts and between its steps (before the index of an HTTP
// repository is fetched, too, and RenderChartFromArchive checks it before it
// loads the archive), is the context the content
// source gets, and rides on every request of an OCI registry pull, so a cancel
// stops that pull in flight. The download of a chart from an HTTP repository
// (Helm's getter takes no context, and nor does the pull of an oci:// archive
// its index names) and the rendering of the templates run to their end once
// started. A render that succeeded after its context went done
// during the templates returns ctx.Err() and no output; one whose context went
// done during the assembly of the rendered output may still return it, and one
// that failed on its own returns its own error, which need not match ctx.Err():
// the refusal of an address check that a dial still under way had met is one.
// Without it the render cannot be stopped.
func WithContext(ctx context.Context) RenderOption

// RenderChartFromArchive renders a chart archive with no network access.
func RenderChartFromArchive(archive []byte, values map[string]any, opts ...RenderOption) ([]byte, error)
```

## SplitByHookWeight

Groups a slice of rendered Helm objects by `helm.sh/hook` phase and
`helm.sh/hook-weight`, in deployment order. That is all it does: nothing in kure turns a
`HookGroup` into a Flux Kustomization, a bundle or a layout. A consumer that wants one
Kustomization per group, applied in that order, builds them from the groups itself.

It calls `GetAnnotations` on each object it is given and does not recover a panic of that
method: an object whose method panics panics the call.

`io.ParseYAML` turns the multi-doc YAML `RenderChart` returns into the `[]client.Object` this
takes. Here the `test` hook is excluded, as the table below says:

<!-- doc-example: pkg/stack/helm ExampleSplitByHookWeight -->
```go
// Multi-doc YAML as RenderChart returns it
rendered := []byte(`apiVersion: batch/v1
kind: Job
metadata:
  name: db-migrate
  annotations:
    helm.sh/hook: pre-install
    helm.sh/hook-weight: "-5"
---
apiVersion: v1
kind: ConfigMap
metadata:
  name: app-config
---
apiVersion: v1
kind: Pod
metadata:
  name: app-test
  annotations:
    helm.sh/hook: test
`)
parsed, err := io.ParseYAML(rendered) // []client.Object
if err != nil {
    panic(err)
}

groups := helm.SplitByHookWeight(parsed)
for _, g := range groups {
    // groups come in deployment order; turning each into its own FluxCD
    // Kustomization is the caller's job: kure does not convert a HookGroup
    fmt.Printf("phase=%q weight=%d resources=%d\n", g.Phase, g.Weight, len(g.Resources))
}
```
<!-- doc-example:end -->

**Phase ordering policy:**

| Phase | Order | Notes |
|---|---|---|
| `pre-install` | 0 | before main resources, on install |
| `pre-upgrade` | 1 | before main resources, on upgrade |
| `""` (non-hook) | 2 | main resources |
| `post-install` | 3 | after main resources, on install |
| `post-upgrade` | 4 | after main resources, on upgrade |
| unknown | 5+ alphabetical | unrecognised phases, included conservatively |
| `pre-delete`, `post-delete`, `pre-rollback`, `post-rollback`, `test` | — | **excluded**: no FluxCD lifecycle equivalent |

Comma-separated annotations (e.g. `"pre-install,post-install"`) are treated as
a single opaque phase string and placed in the unknown group to avoid SSA
ownership conflicts between multiple Kustomizations.

A `helm.sh/hook-weight` that is missing, or is not an integer, counts as weight 0 and raises no
error. Within a phase, groups run from the lowest weight to the highest.

<!-- doc-example:excerpt the declarations from hooks.go, not calls -->
```go
// HookGroup is a set of Helm manifests sharing the same hook phase and weight.
type HookGroup struct {
    Phase     string
    Weight    int
    Resources []client.Object
}

func SplitByHookWeight(objects []client.Object) []HookGroup
```

## Notes

- OCI authentication asks Helm's credential store first: Helm's default registry config
  (`registry/config.json` in Helm's configuration directory; `HELM_REGISTRY_CONFIG` and
  `--registry-config` are not read) and the credential helpers it names, or, when that file holds no
  authentication, the platform's default credential helper if one is installed. The local Docker
  credential store (`~/.docker/config.json`, or `config.json` under `DOCKER_CONFIG` when that is
  set) is asked only for a host for which Helm's store returns no credential. An error from Helm's
  store ends the lookup.
- A token realm, the token service a registry names when it asks for a bearer token, is refused
  when its address is loopback, link-local, private (RFC 1918, IPv6 unique-local), shared
  (100.64.0.0/10) or a cloud metadata address, unless its host name is the registry's own. No
  option allows one. The realm's name is resolved when the challenge arrives;
  `WithAddressCheck` checks the address each connection is made to.
- A refused token service comes back from `RenderChart` as a `*helm.TokenRealmError`, which
  `errors.As` finds: a realm, or a redirect of the token request, on such an address, over plain
  http for a registry contacted over https, or with a scheme other than http and https. Two
  failures near these are ordinary pull failures: a realm that cannot be read as a URL, and a 307
  or 308 redirect to another origin of a token request that carries an identity token, which the
  registry library refuses before it looks at the target. The type's own text names no address and
  no host; the library's error is below it (`errors.Unwrap`) and names the refused host, and the
  whole realm where the scheme is refused. Log that one where the host is wanted.
  `RenderChartFromArchive` pulls nothing and never returns the type.
- Dependencies of a chart with `apiVersion` `v1` or `v2` are processed as `helm template`
  processes them: a subchart that its `condition` or `tags` disable is not rendered, and
  dependency aliases and `import-values` apply.
- Two charts `helm template` refuses are not refused here: one whose archive lacks a declared
  dependency, which is left out, and one of type `library`.
- The rendered output excludes Helm partial templates (files starting with `_`),
  `NOTES.txt` and any templates that produce empty output.
- The documents come in Helm's install order by kind (`InstallOrder` in Helm's
  release utilities), so a `Namespace` comes before the objects in it. A template
  file with several documents is split, and each takes its kind's place. A line
  that starts with `---` starts a new document, also with text right behind it,
  as in `helm install`. A kind the order does not list comes after the listed
  ones, by kind name, and so does a document with no kind (first among them), one
  that holds only a comment or `null` included. Within one kind the order is that
  of the template file names, then the place in the file. A `List` is not opened.
- The text of each document is what its template wrote, comments included; only
  blank space before it is dropped, and an empty document is dropped. A template
  file with a document that does not read as a YAML mapping (a syntax error, a
  list, a plain value) is kept whole and goes last, a `Namespace` in it too.
- Files in the chart's `crds/` directory are not part of the result, although
  `helm install` creates them. A custom resource right after its definition can
  still meet an API server that does not serve it yet.
- `.Release.Revision` is 1, as on a first install.
- The `.Release.Name` defaults to `"release"` and `.Release.Namespace` to
  `"default"`; override either with `WithReleaseName`/`WithNamespace`.
- Without `WithDigest`, an OCI chart is rendered from whatever manifest the tag points to when it
  is pulled.
- Without `WithDigestVersion`, `.Chart.Version` is the version in the chart's `Chart.yaml`, which
  differs from the version helm-controller installs an OCI chart at.
- An OCI reference that resolves to an image index is rendered only when the index names exactly
  one image manifest, whether or not the index carries its optional `mediaType` field, or when
  `WithDigest` selects one of its children (below). Otherwise a root that can reach more than one
  manifest is refused with an error naming `chartURL:version`, before any chart is loaded, with or
  without `WithDigestVersion`, and with `WithDigest` pinned to the root's own digest:
  - an index naming more than one manifest;
  - an index holding a nested index, whatever that one holds;
  - an index holding one chart manifest beside a manifest that is no chart;
  - a root manifest naming a `subject`, whether it is an index or a chart manifest;
  - a root manifest naming a manifest as its config or a layer, whatever else its JSON holds;
  - a root manifest holding both an image manifest's config, layers or `mediaType` and an index's
    `manifests` list: Helm's registry client reads it as the media type the registry serves it
    under, so the chart it keeps may not be the child the list names;
  - an index listing its single image manifest without a digest.

  The rule is conservative on purpose. Helm's registry client pulls every manifest under the root,
  a subject included, and every manifest a config or layer descriptor names, and keeps whichever
  chart it meets last, in no fixed order, so such a root could render a different chart on each
  pull. The index lists its children by media type only, without their content, so kure cannot
  tell a chart child from any other. Reference a chart pushed as a single manifest, not as an
  index, or select one child with `WithDigest`.
- An `oci://` archive an HTTP repository's index names is pulled by the reference in its URL with
  kure's own registry client, not Helm's OCI getter, so its root manifest is checked as an `oci://`
  chart URL's is. With or without `WithURLCheck`, `WithAddressCheck` or `WithContentSource`, the
  archive is refused on the grounds listed above, with an error naming its `oci://` URL and its tag
  (its digest, for a URL with none), and an index naming one image manifest is rendered from that child, at the cost of the extra pull
  described below. `WithDigest` cannot select a child there: it is refused for an HTTP repository.
  The pull has the 120-second request timeout Helm's getter gave it.
- An image index naming a single image manifest renders that child pulled on its own, by the
  digest the index lists, so the chart rendered is the one checked: the child is refused, naming
  `chartURL:version`, when its content is itself an index, names a `subject` or names a manifest as
  its config or a layer. This costs one more pull: the tag's pull has already fetched the child and
  its chart archive, and the child's own pull fetches them again. That pull fails for a child
  listed with a digest other than `sha256` when the registry sends the child with a known length and no
  `Docker-Content-Digest`: Helm's registry client then computes a `sha256` digest of the child and
  refuses it against the listed one, so such an index fails with that error instead of rendering.
  `WithDigestVersion` versions the
  chart from the index digest the tag resolved to, as the reference pins the index.
- `WithDigest` with the digest of an image manifest an image index lists renders that child of a
  multi-chart index: the child is chosen from the index's own manifest list and pulled on its own,
  by digest, so the chart Helm kept from the tag's pull is never the one rendered. The selection is
  refused, naming `chartURL:version`, for a digest the index does not list, one it lists as
  anything but an image manifest (a nested index, for one), a selected child whose content is
  itself an index, names a `subject` or names a manifest as its config or a layer, an index
  root naming a `subject`, and a root that also holds an image manifest's config, layers or
  `mediaType`. The tag's pull still copies every child under the index, so an index
  whose other children cannot be pulled fails before the selection.
- With `WithDigestVersion`, a semver tag must equal the selected child's chart version, build
  metadata aside, so a child of another version is selected through a tag that is not semver.
  This follows from the tag check above; it is not a separate rule.
