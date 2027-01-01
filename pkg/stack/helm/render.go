package helm

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	stderrors "errors"
	"fmt"
	"maps"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/Masterminds/semver/v3"
	chartpkg "helm.sh/helm/v4/pkg/chart"
	"helm.sh/helm/v4/pkg/chart/common"
	"helm.sh/helm/v4/pkg/chart/common/util"
	"helm.sh/helm/v4/pkg/chart/loader"
	v2chart "helm.sh/helm/v4/pkg/chart/v2"
	v2util "helm.sh/helm/v4/pkg/chart/v2/util"
	"helm.sh/helm/v4/pkg/engine"
	"helm.sh/helm/v4/pkg/getter"
	"helm.sh/helm/v4/pkg/registry"
	releaseutil "helm.sh/helm/v4/pkg/release/v1/util"
	repov1 "helm.sh/helm/v4/pkg/repo/v1"
	"sigs.k8s.io/yaml"

	"github.com/go-kure/kure/pkg/errors"
)

// renderOptions holds the release identity used to render a chart, the
// digest an OCI chart is pinned to, and whether an OCI chart renders at its
// digest-qualified version. It is kure's own type rather than Helm's
// common.ReleaseOptions so that the public RenderOption signature stays
// independent of Helm's package layout (the release-options type already
// moved once, from v3 chartutil to v4 common).
type renderOptions struct {
	releaseName   string
	namespace     string
	digest        string
	digestSet     bool
	digestVersion bool
	// kubeVersion is WithKubeVersion's string; empty means none was given.
	kubeVersion string
	source      ContentSource
	// urlCheck (WithURLCheck) and addressCheck (WithAddressCheck) are the
	// caller's checks; gate puts the fetch's requests to them, and is nil
	// when neither was given.
	urlCheck     func(*url.URL) error
	addressCheck func(string, netip.AddrPort) error
	gate         *requestGate
	// ctx is the caller's context (WithContext); nil means no context was
	// given, and context.Background() is used where one is needed.
	ctx context.Context
}

// context returns the render's context, never nil.
func (ro renderOptions) context() context.Context {
	if ro.ctx == nil {
		return context.Background()
	}
	return ro.ctx
}

// stopped returns the context's own error when err is a request stopped by the
// render's context, and err otherwise. A request stopped in flight fails with
// an error of Helm's or the transport's making that wraps context.Canceled
// (the transport cancels it) or context.DeadlineExceeded, and it is the
// caller's own cancel or deadline that the caller must get back, as errors.Is
// reads it. Any other error, a failed validation of the pull or a blob with
// trailing data say, is returned as it is, even when the context is done.
func (ro renderOptions) stopped(err error) error {
	if err == nil {
		return nil
	}
	if ctxErr := ro.context().Err(); ctxErr != nil &&
		(stderrors.Is(err, context.Canceled) || stderrors.Is(err, context.DeadlineExceeded)) {
		return ctxErr
	}
	return err
}

// RenderOption customizes how a chart is rendered: the release identity, the
// Kubernetes version it renders for, the digest an OCI chart must match, or the
// version an OCI chart renders at.
// Without options, rendering uses release "release" in namespace "default" —
// the defaults renderChart always used prior to this option's introduction.
type RenderOption func(*renderOptions)

// digestPattern is the one digest form WithDigest accepts: sha256, lowercase
// hex, as an OCI registry reports a manifest digest.
var digestPattern = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

// newRegistryClient creates the client a chart is pulled with. It is a variable
// so tests can point it at a plain-HTTP registry served in-process. opts are
// what pullClient sets: the render's HTTP client, when it has one, such as a
// recording one, and the authorizer.
var newRegistryClient = func(opts ...registry.ClientOption) (*registry.Client, error) {
	return registry.NewClient(opts...)
}

// WithContext lets the caller stop the render with ctx. A done ctx makes
// RenderChart return an error that matches ctx.Err() under errors.Is, except
// that an error of the render's own, a failed validation of the pull say, is
// returned as it is, and so is the refusal of an address check that a dial still
// under way had met (WithAddressCheck).
//
// ctx is checked before the render starts and between its steps: before the
// chart is looked up, before the index of an HTTP repository is fetched, before
// the chart is pulled or downloaded, and before it is rendered.
// RenderChartFromArchive checks it before it loads the archive. It is
// handed to the content source (WithContentSource), and to every request of an
// OCI registry pull, which a cancel therefore stops in flight. Two steps are
// not interrupted once started: the download of a chart from an HTTP
// repository, because Helm's HTTP getter takes no context (nor does the pull
// of an oci:// archive its index names), and the rendering of the templates,
// an in-process call. Without WithContext the render cannot
// be stopped, and the content source gets context.Background().
func WithContext(ctx context.Context) RenderOption {
	return func(o *renderOptions) { o.ctx = ctx }
}

// WithURLCheck lets the caller refuse requests. check is asked about the URL of
// every HTTP request a chart fetch makes, before it is sent. The first error it
// returns stops the render: no request is allowed after it, though one allowed
// before it may still be sent, and RenderChart returns an error that names the
// host and wraps that error. For an HTTP repository the check covers the index,
// the archive the index names (an oci:// one included) and their redirects. For
// an OCI chart it covers the registry, its token service and blob redirects.
// check gets a copy of the URL. One render does not call it concurrently. It may
// be asked about a URL more than once, and may not be asked again when Go's
// transport resends a request it allowed. A nil check is no check.
//
// The check does not cover:
//   - The IP address a host name resolves to; see WithAddressCheck.
//   - A proxy set in the environment. check sees the target URL.
//   - A Docker credential helper. It is a separate program, and its requests
//     are its own.
//   - A chart served from a content source (WithContentSource). No request is
//     made, so the caller still checks Content.Hosts.
//   - RenderChartFromArchive, which makes no request.
func WithURLCheck(check func(u *url.URL) error) RenderOption {
	return func(o *renderOptions) { o.urlCheck = check }
}

// requestGate puts each request of one render to the caller's checks. It keeps
// the first refusal and refuses every request after it, so that no retry gets
// past a refusal.
type requestGate struct {
	urlCheck     func(*url.URL) error
	addressCheck func(string, netip.AddrPort) error
	mu           sync.Mutex
	refusal      error
	ended        bool // the render's outcome is settled
	// dials are the dials under way, in the order they began, each as the
	// variable it keeps the first refusal it met in. A request that ends first,
	// at its deadline say, returns its own error and not the dial's, which goes
	// on, so the refusal a dial met is read from here and not from its result.
	dials []*error
}

// ask returns nil when the request to u may be sent. The URL check gets a clone
// of u, so it cannot change the request.
func (g *requestGate) ask(u *url.URL) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.refusal == nil && g.urlCheck != nil {
		g.refusal = errors.Wrapf(g.urlCheck(u.Clone()), "request to host %s refused", u.Host)
	}
	return g.refusal
}

// unlessRefused returns the outcome of a fetch and render, or the refusal when
// a check refused a request of it. The fetch may report another error then: a
// parallel pull's, or the context's.
func (ro renderOptions) unlessRefused(out []byte, err error) ([]byte, error) {
	if ro.gate != nil {
		if refusal := ro.gate.end(err != nil); refusal != nil {
			return nil, refusal
		}
	}
	return out, err
}

// end returns the refusal the gate keeps, or nil, and closes the gate to dials:
// one Go's transport still has pending calls no address check. For a render that
// failed it returns, where the gate keeps none, the refusal of the first dial
// still under way that met one: that dial has reached no address, and the
// render's error is of the request that ended before it did.
func (g *requestGate) end(failed bool) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.ended = true
	if g.refusal == nil && failed {
		for _, met := range g.dials {
			if *met != nil {
				return *met
			}
		}
	}
	return g.refusal
}

// checksAddresses reports whether the render dials through an address check.
func (ro renderOptions) checksAddresses() bool {
	return ro.gate != nil && ro.gate.addressCheck != nil
}

// checkURL returns the refusal of a request to u, or nil.
func (ro renderOptions) checkURL(u *url.URL) error {
	if ro.gate == nil {
		return nil
	}
	return ro.gate.ask(u)
}

// checkedRegistryTransport is a registry client's own transport with the URL
// check and host recording below its retries, so a retry passes the check's gate
// again, dialling through the address check when there is one. closeIdle closes
// the connections it left idle.
func (ro renderOptions) checkedRegistryTransport(hosts *hostSet) (rt http.RoundTripper, closeIdle func()) {
	t := registry.NewTransport(false)
	if ro.checksAddresses() {
		t.Base = ro.gate.guardedTransport(t.Base)
	}
	closeIdle = (&http.Client{Transport: t.Base}).CloseIdleConnections
	t.Base = &recordingTransport{hosts: hosts, check: ro.checkURL, base: t.Base}
	return t, closeIdle
}

// WithReleaseName sets the release name used during rendering (e.g. for
// {{ .Release.Name }} and the generated resource name helpers).
func WithReleaseName(name string) RenderOption {
	return func(o *renderOptions) { o.releaseName = name }
}

// WithNamespace sets the release namespace used during rendering (e.g. for
// {{ .Release.Namespace }}).
func WithNamespace(namespace string) RenderOption {
	return func(o *renderOptions) { o.namespace = namespace }
}

// WithKubeVersion renders for a Kubernetes version, read as `helm template
// --kube-version` reads it, and refuses a chart whose Chart.yaml kubeVersion it
// does not fit, with a *KubeVersionError. Without this option, or with "", that
// constraint is not judged. A version such as 1.35 counts as 1.35.0, so give
// the patch level if you know it.
func WithKubeVersion(version string) RenderOption {
	return func(o *renderOptions) { o.kubeVersion = version }
}

// capabilities returns what the templates see as .Capabilities: Helm's default
// ones, in a copy holding WithKubeVersion's version when one was given.
func (ro renderOptions) capabilities() (*common.Capabilities, error) {
	if ro.kubeVersion == "" {
		return common.DefaultCapabilities, nil
	}
	v, err := common.ParseKubeVersion(ro.kubeVersion)
	if err != nil {
		return nil, errors.Wrapf(err, "invalid Kubernetes version %q", ro.kubeVersion)
	}
	// DefaultCapabilities is shared by the process.
	caps := common.DefaultCapabilities.Copy()
	caps.KubeVersion = *v
	return caps, nil
}

// KubeVersionError is the refusal of a chart whose Chart.yaml kubeVersion does
// not fit the version WithKubeVersion gave. A constraint Helm cannot read fits
// no version, so it is refused the same way. Find it with errors.As.
type KubeVersionError struct {
	// Constraint is the chart's kubeVersion, as Chart.yaml has it.
	Constraint string
	// Version is the Kubernetes version the render was for, as Helm writes it:
	// "1.35" is "v1.35".
	Version string
}

// Error names the constraint and the version, in the words of Helm's install.
func (e *KubeVersionError) Error() string {
	return fmt.Sprintf("chart requires kubeVersion: %s which is incompatible with Kubernetes %s", e.Constraint, e.Version)
}

// checkKubeVersion refuses a chart whose Chart.yaml kubeVersion v does not fit,
// with the test and the words of Helm's install, which judges the chart it
// installs and none of its subcharts.
func checkKubeVersion(chrt chartpkg.Charter, v common.KubeVersion) error {
	// The accessor reads a v2 and a v3 chart; Helm's v3 type is internal.
	acc, err := chartpkg.NewAccessor(chrt)
	if err != nil {
		return errors.Wrap(err, "read chart metadata")
	}
	constraint, _ := acc.MetadataAsMap()["KubeVersion"].(string)
	if constraint != "" && !v2util.IsCompatibleRange(constraint, v.String()) {
		return &KubeVersionError{Constraint: constraint, Version: v.Version}
	}
	return nil
}

// WithDigest pins an OCI chart to a manifest digest: "sha256:" followed by 64
// lowercase hex characters. RenderChart renders the manifest with that digest
// and nothing else. It still pulls chartURL:version. When the manifest it
// received has another digest and is an OCI image index listing an image
// manifest with digest, RenderChart pulls that child on its own, by digest,
// and renders it: this selects one chart out of a multi-chart index. The tag
// then only finds the index; the content is fixed by digest. Any other
// difference is an error naming both digests, returned before rendering
// anything, as is a digest the index lists as anything but an image manifest
// and a selected child that is itself an index, names a subject or names a
// manifest as its config or a layer. A malformed digest, the empty string
// included, is refused before any pull. HTTP repositories have no manifest
// digest, so RenderChart refuses this option for them.
func WithDigest(digest string) RenderOption {
	return func(o *renderOptions) { o.digest, o.digestSet = digest, true }
}

// WithDigestVersion renders an OCI chart at the version Flux's helm-controller
// installs it as from an OCIRepository source: the chart's semver version with
// its build metadata replaced by the first 12 hex characters of the pulled
// manifest's digest, so "0.33.0" renders as "0.33.0+3f1c5a9e0b7d". Templates
// that print .Chart.Version, such as the conventional helm.sh/chart label,
// then match the release helm-controller makes. The digest is the one the pull
// received, checked against WithDigest first when both are given. A chart
// version that is not semver, a semver tag ("_" read as "+") naming another
// version than the chart's, or a chart that is not a Helm v2 API chart
// (apiVersion v1 or v2), is refused, as helm-controller refuses to install
// them. HTTP repositories have no manifest digest, so RenderChart refuses this
// option for them. A root that reaches more than one manifest is refused
// before any chart is loaded (see RenderChart), so the version is not computed
// for a chart picked among several. A child WithDigest selects from an image
// index is versioned from its own digest, and a semver tag must name that
// child's chart version. The single child of an index naming one image
// manifest, rendered without WithDigest selecting it, is versioned from the
// index digest the tag resolved to.
func WithDigestVersion() RenderOption {
	return func(o *renderOptions) { o.digestVersion = true }
}

// RenderChart pulls a Helm chart and renders it client-side (equivalent to `helm template`),
// returning multi-doc YAML.
//
// The documents come in Helm's install order by kind, so a Namespace comes
// before the objects in it; a kind that order does not list comes after the
// listed ones, by kind name; within one kind the order is that of the template
// file names, then the place in the file. The text of a document is what its
// template wrote. A template file with a document that does not read as a YAML
// mapping (a syntax error, a list, a plain value) is kept whole and goes last.
// Files in the chart's crds/ directory are not part of the result, although
// `helm install` creates them.
//
// OCI registries: chartURL must start with "oci://". Authentication asks Helm's
// credential store (its registry config and the helpers that config names, or,
// when the config holds no authentication, the platform's default helper if one
// is installed), then the local Docker credential store (~/.docker/config.json)
// for a host the first returns no credential for. A token realm on a private or
// shared address is refused, unless its host name is the registry's own, with a
// *TokenRealmError.
//
// HTTP repositories: chartURL must start with "http://" or "https://", with the
// chart name as the last path segment (e.g. "https://charts.example.com/myapp").
// Only public unauthenticated repositories are supported; basic auth, client TLS,
// and other credential mechanisms are not. An index of such a repository may
// name an oci:// archive: RenderChart pulls it by the reference in that URL,
// with or without a check option, and refuses it on the same grounds as an
// oci:// chart URL (below).
//
// version is the chart version tag (e.g. "1.16.5").
// values are merged on top of the chart's default values.
// Dependencies of a chart with apiVersion v1 or v2 are processed as Helm's
// install processes them: a subchart that its condition or tags disable is not
// rendered, and aliases and import-values apply.
// opts customizes the release identity (name, namespace); see WithReleaseName
// and WithNamespace. Without opts, rendering uses release "release" in
// namespace "default". WithKubeVersion renders for a given Kubernetes version
// instead of the Helm library's default one. WithDigest pins an OCI chart to a
// manifest digest;
// WithDigestVersion renders it at its digest-qualified version;
// WithContentSource serves a chart from a caller's store instead of the
// network, and hands that store each chart fetched; WithURLCheck lets the
// caller refuse a request of a fetch by its URL, and WithAddressCheck a
// connection of one by its IP address.
//
// An OCI reference that resolves to an image index is rendered only when the
// index names exactly one image manifest, whether or not the index carries
// its optional mediaType field, or when WithDigest names one of the image
// manifests it lists, which is then pulled and rendered on its own. Any other
// index is refused with an error naming the reference, before any chart is
// loaded, with or without WithDigest or WithDigestVersion: one naming several
// manifests, one holding a nested index, and one holding a chart manifest
// beside a manifest that is no chart. A root manifest naming a subject, index
// or not, a root naming a manifest as its config or a layer, a root holding
// both an image manifest's config, layers or media type and an index's
// manifests list, and an index listing its single image manifest without a
// digest, are refused the same way. The single child of an index naming one
// image manifest is pulled on its own, by the digest the index lists, and
// rendered from that pull, after the checks a child WithDigest selects
// passes: one more pull of a child the tag's pull has already fetched.
// Reference a chart pushed as a single manifest instead, or pin the child to
// render with WithDigest.
func RenderChart(chartURL, version string, values map[string]any, opts ...RenderOption) ([]byte, error) {
	var ro renderOptions
	for _, opt := range opts {
		opt(&ro)
	}
	if err := ro.context().Err(); err != nil {
		return nil, err
	}
	if ro.urlCheck != nil || ro.addressCheck != nil {
		ro.gate = &requestGate{urlCheck: ro.urlCheck, addressCheck: ro.addressCheck}
	}
	if ro.digestSet && !digestPattern.MatchString(ro.digest) {
		return nil, errors.Errorf("invalid chart digest %q: must be sha256: followed by 64 lowercase hex characters", ro.digest)
	}
	// An unreadable Kubernetes version is refused before anything is fetched.
	if _, err := ro.capabilities(); err != nil {
		return nil, err
	}
	switch {
	case strings.HasPrefix(chartURL, "oci://"):
		return ro.unlessRefused(renderOCI(chartURL, version, values, ro, opts...))
	case strings.HasPrefix(chartURL, "http://"), strings.HasPrefix(chartURL, "https://"):
		if ro.digestSet {
			return nil, errors.Errorf("chart digest pinning is not supported for HTTP repository %q: only OCI charts have a manifest digest", chartURL)
		}
		if ro.digestVersion {
			return nil, errors.Errorf("chart digest version is not supported for HTTP repository %q: only OCI charts have a manifest digest", chartURL)
		}
		return ro.unlessRefused(renderHTTP(chartURL, version, values, ro, opts...))
	default:
		return nil, errors.Errorf("unsupported chart URL %q: must start with oci://, http://, or https://", chartURL)
	}
}

func renderOCI(chartURL, version string, values map[string]any, ro renderOptions, opts ...RenderOption) ([]byte, error) {
	key := ContentKey{Kind: "chart", URL: chartURL, Version: version, Digest: ro.digest}
	if ro.asksSourceForOCI() {
		if c, ok := ro.lookup(key); ok {
			if chrt, ok := ociHit(c, version, ro); ok {
				return renderChart(chrt, values, opts...)
			}
		}
	}
	var hosts *hostSet
	var hc *http.Client
	if ro.source != nil || ro.ctx != nil || ro.gate != nil {
		// Helm's Pull takes no context, so the caller's rides on every request
		// the client sends, and the URL check and host recording sit below it.
		var rt http.RoundTripper = registry.NewTransport(false)
		if ro.source != nil || ro.gate != nil {
			hosts = &hostSet{}
			var closeIdle func()
			rt, closeIdle = ro.checkedRegistryTransport(hosts)
			defer closeIdle()
		}
		if ro.ctx != nil {
			rt = &contextTransport{ctx: ro.ctx, base: rt}
		}
		hc = &http.Client{Transport: rt}
	}
	if err := ro.context().Err(); err != nil {
		return nil, err
	}
	client, err := pullClient(hc)
	if err != nil {
		return nil, errors.Wrap(err, "create registry client")
	}
	result, err := pullChart(client, chartURL+":"+version)
	if err != nil {
		return nil, ro.stopped(errors.Wrapf(err, "pull chart %s:%s", chartURL, version))
	}
	// result.Manifest.Digest is the digest of the manifest bytes received:
	// the registry client verifies the content against it while pulling.
	versionDigest := result.Manifest.Digest
	if ro.digestSet && result.Manifest.Digest != ro.digest {
		result, err = pullIndexChild(client, chartURL, version, result, ro.digest)
		if err != nil {
			return nil, ro.stopped(err)
		}
		versionDigest = result.Manifest.Digest
	} else {
		result, err = checkedPull(client, chartURL, version, result)
		if err != nil {
			return nil, ro.stopped(err)
		}
	}
	chrt, err := loader.LoadArchive(bytes.NewReader(result.Chart.Data))
	if err != nil {
		return nil, errors.Wrap(err, "load chart archive")
	}
	if ro.source != nil {
		ro.store(key, Content{Data: result.Chart.Data, Manifest: result.Manifest.Data, Hosts: hosts.list()})
	}
	if ro.digestVersion {
		if err := setDigestVersion(chrt, version, versionDigest); err != nil {
			return nil, errors.Wrapf(err, "chart %s:%s", chartURL, version)
		}
	}
	return renderChart(chrt, values, opts...)
}

// setDigestVersion sets the chart's version to its semver version with the
// build metadata replaced by the first 12 hex characters of digest. This is
// the computation of helm-controller v1.7.1 mutateChartWithSourceRevision
// (with parseSemverFromTag and extractDigestSubString), on the same semver
// library, so the result formats identically. Like helm-controller, it
// refuses a tag that is a semver version ("_" read as "+", the OCI tag form)
// other than the chart's, build metadata aside; a tag that is not semver is
// not compared.
func setDigestVersion(chrt chartpkg.Charter, tag, digest string) error {
	c, ok := chrt.(*v2chart.Chart)
	if !ok || c.Metadata == nil {
		return errors.New("chart digest version: only Helm v2 API charts (apiVersion v1 or v2) are supported")
	}
	ver, err := semver.NewVersion(c.Metadata.Version)
	if err != nil {
		return errors.Errorf("chart digest version: chart version %q is not semver", c.Metadata.Version)
	}
	if tagVer, err := semver.NewVersion(strings.ReplaceAll(tag, "_", "+")); err == nil && !tagVer.Equal(ver) {
		return errors.Errorf("chart digest version: tag %q does not match chart version %q", tag, c.Metadata.Version)
	}
	_, hexPart, found := strings.Cut(digest, ":")
	if !found || len(hexPart) < 12 {
		return errors.Errorf("chart digest version: invalid manifest digest %q", digest)
	}
	withDigest, err := ver.SetMetadata(hexPart[:12])
	if err != nil {
		return errors.Wrap(err, "chart digest version")
	}
	c.Metadata.Version = withDigest.String()
	return nil
}

// The OCI media types of an image index and an image manifest, as the
// image-spec defines them.
const (
	imageIndexMediaType    = "application/vnd.oci.image.index.v1+json"
	imageManifestMediaType = "application/vnd.oci.image.manifest.v1+json"
)

// checkPullRoot refuses a pulled root manifest that can reach more than one
// manifest. Helm's registry client copies every manifest under the root, a
// subject included, and keeps the last chart layer it meets, in an order that
// is not fixed, so such a root may render a different chart on each pull,
// even pinned to its digest. Refused are a root naming a subject, whatever
// its kind, a root naming a manifest as its config or a layer, whatever its
// JSON also holds, a root holding both an image manifest's config, layers or
// media type and an index's manifests list, and an OCI image index naming
// anything but a single image manifest with a digest.
// An index is recognized by its mediaType or, as that field is optional, by
// its manifests list. The index lists its children without their content, so
// a child that is no chart counts too, and a nested index is refused whatever
// it holds. For an index naming a single image manifest, the digest of that
// child is returned: the child's own content is checked once it is pulled on
// its own (pullChild). Any other root is accepted; one that is not JSON, which
// Helm's pull has already decoded, is an error.
func checkPullRoot(root []byte) (child string, err error) {
	doc, err := readManifest(root)
	if err != nil {
		return "", errors.Wrap(err, "read pulled root manifest")
	}
	if doc.Subject != nil {
		return "", subjectError("the reference's root manifest", doc)
	}
	// Checked whatever the JSON looks like: a root served as an image manifest
	// is traversed through its config and layers even if it also carries a
	// manifests list.
	if d, ok := manifestEdge(doc); ok {
		return "", manifestEdgeError("the reference's root manifest", d,
			"reference a chart pushed as a single manifest whose config and layers are blobs")
	}
	if doc.isHybrid() {
		return "", hybridError()
	}
	if !doc.isIndex() {
		return "", nil
	}
	manifests := doc.manifests()
	if len(manifests) == 1 && manifests[0].MediaType == imageManifestMediaType {
		if manifests[0].Digest == "" {
			return "", errors.New("the reference's root manifest lists its only image manifest without a digest, " +
				"so the chart Helm's registry client kept cannot be checked: reference a chart pushed as a single manifest, not as an index")
		}
		return manifests[0].Digest, nil
	}
	kinds := make([]string, 0, len(manifests))
	for _, m := range manifests {
		kinds = append(kinds, m.MediaType)
	}
	return "", errors.Errorf("the reference resolves to an OCI image index naming %d manifest(s) [%s]; "+
		"only an index naming exactly one image manifest is rendered, as Helm's registry client may render any chart under it: "+
		"reference a chart pushed as a single manifest, not as an index",
		len(manifests), strings.Join(kinds, ", "))
}

// pullIndexChild renders WithDigest's digest when the pulled root is not it:
// when root is an OCI image index listing an image manifest with that digest,
// it pulls that child on its own, by digest, and returns it. The chart Helm
// kept from the root's pull is never used: that pull copies every child and
// keeps the last chart layer it meets, in no fixed order. A root naming a
// subject, a root also holding an image manifest's config, layers or media
// type, a digest the index does not list or lists as anything but an image
// manifest, and a child that is itself an index, names a subject or names a
// manifest as its config or a layer, are refused. A root that is no index
// gives the digest mismatch error.
func pullIndexChild(client *registry.Client, chartURL, version string, root *registry.PullResult, digest string) (*registry.PullResult, error) {
	doc, err := readManifest(root.Manifest.Data)
	if err != nil {
		return nil, errors.Wrapf(err, "chart %s:%s: read pulled root manifest", chartURL, version)
	}
	if !doc.isIndex() {
		return nil, errors.Errorf("chart %s:%s: pulled manifest digest %s does not match pinned digest %s",
			chartURL, version, root.Manifest.Digest, digest)
	}
	if doc.Subject != nil {
		return nil, errors.Wrapf(subjectError("the reference's root manifest", doc), "chart %s:%s", chartURL, version)
	}
	if doc.isHybrid() {
		return nil, errors.Wrapf(hybridError(), "chart %s:%s", chartURL, version)
	}
	manifests := doc.manifests()
	i := slices.IndexFunc(manifests, func(m ociDescriptor) bool { return m.Digest == digest })
	if i < 0 {
		listed := make([]string, 0, len(manifests))
		for _, m := range manifests {
			listed = append(listed, m.Digest)
		}
		return nil, errors.Errorf("chart %s:%s: pulled manifest digest %s does not match pinned digest %s, "+
			"and that image index lists no manifest with the pinned digest [%s]",
			chartURL, version, root.Manifest.Digest, digest, strings.Join(listed, ", "))
	}
	if mt := manifests[i].MediaType; mt != imageManifestMediaType {
		return nil, errors.Errorf("chart %s:%s: pinned digest %s names a manifest of media type %s in the image index; "+
			"only an image manifest child is rendered", chartURL, version, digest, mt)
	}
	return pullChild(client, chartURL, version, digest, true)
}

// checkedPull returns the pull whose chart is rendered, given root, the pull of
// chartURL at version with no digest to select a child by: root itself, once
// checkPullRoot accepts its manifest, or for an image index naming one image
// manifest that child, pulled on its own, once checkChild accepts it. Its
// errors name chartURL and version.
func checkedPull(client *registry.Client, chartURL, version string, root *registry.PullResult) (*registry.PullResult, error) {
	child, err := checkPullRoot(root.Manifest.Data)
	if err != nil {
		return nil, errors.Wrapf(err, "chart %s:%s", chartURL, version)
	}
	if child == "" {
		return root, nil
	}
	return pullChild(client, chartURL, version, child, false)
}

// pullChild pulls the image index child digest on its own, by digest, and
// returns it once checkChild accepts its content. selected tells a child
// WithDigest selects from the single child of an index naming one image
// manifest, for the error to name it and its remedy.
func pullChild(client *registry.Client, chartURL, version, digest string, selected bool) (*registry.PullResult, error) {
	child, err := pullChart(client, chartURL+"@"+digest)
	if err != nil {
		if !strings.HasPrefix(digest, "sha256:") {
			err = errors.Wrap(err, "a child listed with a digest other than sha256 fails its own pull when the registry sends it with a known length and no Docker-Content-Digest")
		}
		return nil, errors.Wrapf(err, "chart %s:%s: pull index child %s", chartURL, version, digest)
	}
	if child.Manifest.Digest != digest {
		return nil, errors.Errorf("chart %s:%s: pulled index child digest %s does not match requested digest %s",
			chartURL, version, child.Manifest.Digest, digest)
	}
	if err := checkChild(child.Manifest.Data, digest, selected); err != nil {
		return nil, errors.Wrapf(err, "chart %s:%s", chartURL, version)
	}
	return child, nil
}

// manifestMediaTypes are the media types oras-go's copy, under Helm's pull,
// fetches as a manifest and copies on from, wherever a descriptor names one.
var manifestMediaTypes = []string{
	imageIndexMediaType,
	imageManifestMediaType,
	"application/vnd.oci.artifact.manifest.v1+json",
	"application/vnd.docker.distribution.manifest.v2+json",
	"application/vnd.docker.distribution.manifest.list.v2+json",
}

// checkChild refuses an image index child, pulled on its own, that can reach
// more than one manifest: one whose content is an image index, by its
// mediaType or a manifests list of any length, one naming a subject, and one
// whose config or a layer has a manifest media type, which Helm's pull copies
// on from as another manifest. selected is as for pullChild: a child
// WithDigest selects is named "the selected manifest" and the remedy is to
// pin another; the single child of an index is named "the index's only
// manifest" and the remedy is to reference a chart pushed as a single
// manifest.
func checkChild(data []byte, digest string, selected bool) error {
	what := "the index's only manifest " + digest
	indexRemedy := "reference a chart pushed as a single manifest, not as an index"
	edgeRemedy := "reference a chart pushed as a single manifest whose config and layers are blobs"
	if selected {
		what = "the selected manifest " + digest
		indexRemedy = "pin an image manifest"
		edgeRemedy = "pin a chart manifest whose config and layers are blobs"
	}
	doc, err := readManifest(data)
	if err != nil {
		return errors.Wrapf(err, "read %s", what)
	}
	if doc.Subject != nil {
		return subjectError(what, doc)
	}
	if doc.isIndex() {
		return errors.Errorf("%s is itself an image index, which Helm's registry client may render any chart under: %s",
			what, indexRemedy)
	}
	if d, ok := manifestEdge(doc); ok {
		return manifestEdgeError(what, d, edgeRemedy)
	}
	return nil
}

// manifestEdge returns the first of doc's config and layers whose media type
// is a manifest media type, which Helm's pull copies on from as another
// manifest.
func manifestEdge(doc manifestDoc) (ociDescriptor, bool) {
	for _, d := range append([]ociDescriptor{doc.Config}, doc.Layers...) {
		if slices.Contains(manifestMediaTypes, d.MediaType) {
			return d, true
		}
	}
	return ociDescriptor{}, false
}

// manifestEdgeError refuses what, a manifest naming d, a manifest, as its
// config or a layer.
func manifestEdgeError(what string, d ociDescriptor, remedy string) error {
	return errors.Errorf("%s names %s of manifest media type %s as its config or a layer, "+
		"which Helm's registry client pulls too, so it may render the chart under either: %s",
		what, d.Digest, d.MediaType, remedy)
}

// manifestDoc is what RenderChart reads of a pulled manifest: its media type,
// its subject, for an image manifest its config and layers and, for an image
// index, the manifests it lists.
type manifestDoc struct {
	MediaType string `json:"mediaType"`
	Subject   *struct {
		MediaType string `json:"mediaType"`
		Digest    string `json:"digest"`
	} `json:"subject"`
	Config    ociDescriptor    `json:"config"`
	Layers    []ociDescriptor  `json:"layers"`
	Manifests *[]ociDescriptor `json:"manifests"`
}

// ociDescriptor is what RenderChart reads of an OCI descriptor.
type ociDescriptor struct {
	MediaType string `json:"mediaType"`
	Digest    string `json:"digest"`
}

func readManifest(data []byte) (manifestDoc, error) {
	var doc manifestDoc
	err := json.Unmarshal(data, &doc)
	return doc, err
}

// isIndex reports an OCI image index, recognized by its mediaType or, as that
// field is optional, by its manifests list.
func (d manifestDoc) isIndex() bool {
	return d.MediaType == imageIndexMediaType || d.Manifests != nil
}

// isHybrid reports a manifest whose JSON holds both an index's manifests
// list and an image manifest's config, layers or mediaType. Helm's registry
// client reads it as the media type the registry serves it under, so the
// chart it keeps and the child the list names may differ.
func (d manifestDoc) isHybrid() bool {
	return d.Manifests != nil &&
		(d.MediaType == imageManifestMediaType || d.Config != (ociDescriptor{}) || len(d.Layers) > 0)
}

// hybridError refuses a root manifest isHybrid reports.
func hybridError() error {
	return errors.New("the reference's root manifest holds both an image manifest's config, layers or media type " +
		"and an index's manifests list, so the chart Helm's registry client kept may not be the one its list names: " +
		"reference a chart pushed as a single manifest or as an index, not as both")
}

func (d manifestDoc) manifests() []ociDescriptor {
	if d.Manifests == nil {
		return nil
	}
	return *d.Manifests
}

// subjectError refuses what, a manifest naming a subject.
func subjectError(what string, d manifestDoc) error {
	return errors.Errorf("%s names a subject (%s %s), which Helm's registry client pulls too, "+
		"so it may render the chart under either: reference a chart pushed as a single manifest without a subject",
		what, d.Subject.MediaType, d.Subject.Digest)
}

func renderHTTP(chartURL, version string, values map[string]any, ro renderOptions, opts ...RenderOption) ([]byte, error) {
	last := strings.LastIndex(chartURL, "/")
	if last <= 0 {
		return nil, errors.Errorf("invalid HTTP chart URL %q: expected https://repo-base/chart-name", chartURL)
	}
	repoURL, chartName := chartURL[:last], chartURL[last+1:]
	if chartName == "" {
		return nil, errors.Errorf("invalid HTTP chart URL %q: missing chart name after last /", chartURL)
	}

	if err := ro.context().Err(); err != nil {
		return nil, err
	}
	key := ContentKey{Kind: "chart", URL: repoURL, Chart: chartName, Version: version}
	getters := getter.Getters()
	var hosts *hostSet
	if ro.source != nil {
		if c, ok := ro.lookup(key); ok {
			if chrt, err := loader.LoadArchive(bytes.NewReader(c.Data)); err == nil {
				return renderChart(chrt, values, opts...)
			}
		}
	}
	if ro.source != nil || ro.gate != nil {
		// The HTTP getter sends the index, the archive and every redirect
		// through this transport.
		hosts = &hostSet{}
		transport := recordingHTTPTransport(hosts, ro.checkURL)
		defer transport.CloseIdleConnections()
		if ro.checksAddresses() {
			// The transport's own default dialer is the zero net.Dialer.
			transport.DialContext = ro.gate.dialContext(net.Dialer{})
		}
		getters = getter.Getters(getter.WithTransport(transport), getter.WithTimeout(getterTimeout))
	}
	// A source that waits for the context returns its error from Lookup, which
	// lookup reads as a miss. The index request below takes no context, so a
	// stop is read here, before anything is fetched.
	if err := ro.context().Err(); err != nil {
		return nil, err
	}
	archiveURL, err := repov1.FindChartInRepoURL(repoURL, chartName, getters,
		repov1.WithChartVersion(version))
	if err != nil {
		return nil, errors.Wrapf(err, "find chart %s/%s@%s", repoURL, chartName, version)
	}

	if err := ro.context().Err(); err != nil {
		return nil, err
	}
	parsed, err := url.Parse(archiveURL)
	if err != nil {
		return nil, errors.Wrapf(err, "parse archive URL %q", archiveURL)
	}
	var data []byte
	if parsed.Scheme == registry.OCIScheme {
		data, err = pullOCIArchive(archiveURL, hosts, ro)
	} else {
		data, err = getArchive(getters, parsed.Scheme, archiveURL)
	}
	if err != nil {
		return nil, err
	}
	chrt, err := loader.LoadArchive(bytes.NewReader(data))
	if err != nil {
		return nil, errors.Wrap(err, "load chart archive")
	}
	if ro.source != nil {
		ro.store(key, Content{Data: data, Hosts: hosts.list()})
	}
	return renderChart(chrt, values, opts...)
}

// getArchive downloads archiveURL with the getter for its scheme.
func getArchive(getters getter.Providers, scheme, archiveURL string) ([]byte, error) {
	g, err := getters.ByScheme(scheme)
	if err != nil {
		return nil, errors.Wrapf(err, "no getter for scheme %q", scheme)
	}
	buf, err := g.Get(archiveURL)
	if err != nil {
		return nil, errors.Wrapf(err, "download chart %s", archiveURL)
	}
	return buf.Bytes(), nil
}

// pullOCIArchive pulls the oci:// archive an HTTP repository's index names and
// returns its chart archive. Helm's OCI getter returns only the chart layer, so
// the root manifest it pulled could not be checked: the archive is pulled with
// kure's own registry client instead, and goes through the checks an oci://
// chart URL gets (checkedPull). hosts is the set a content source or a request
// check records into, or nil when the render has neither.
func pullOCIArchive(archiveURL string, hosts *hostSet, ro renderOptions) ([]byte, error) {
	rt := http.RoundTripper(registry.NewTransport(false))
	if hosts != nil {
		var closeIdle func()
		rt, closeIdle = ro.checkedRegistryTransport(hosts)
		defer closeIdle()
	}
	client, err := pullClient(archiveClient(rt))
	if err != nil {
		return nil, errors.Wrap(err, "create registry client")
	}
	// The reference is the one Helm's OCI getter pulled: the URL without its
	// scheme, the render passing it no version.
	ref := strings.TrimPrefix(archiveURL, registry.OCIScheme+"://")
	result, err := pullChart(client, ref)
	if err != nil {
		return nil, errors.Wrapf(err, "download chart %s", archiveURL)
	}
	repo, version := splitOCIRef(ref)
	result, err = checkedPull(client, registry.OCIScheme+"://"+repo, version, result)
	if err != nil {
		return nil, err
	}
	return result.Chart.Data, nil
}

// getterTimeout is the request timeout of the HTTP getter that fetches an index
// and an archive, Helm's own. Only tests change it, to end a fetch that stalls.
var getterTimeout = getter.DefaultHTTPTimeout * time.Second

// archiveClient is the HTTP client an oci:// archive is pulled with: rt, and
// the request timeout Helm's OCI getter applies to its own client.
func archiveClient(rt http.RoundTripper) *http.Client {
	return &http.Client{Transport: rt, Timeout: getter.DefaultHTTPTimeout * time.Second}
}

// splitOCIRef splits an OCI reference without its scheme into its repository
// and its version: the tag, or the digest of a reference that has no tag. The
// version is empty for a reference with neither, or with only an empty one.
func splitOCIRef(ref string) (repo, version string) {
	repo = ref
	if i := strings.LastIndex(repo, "@"); i >= 0 {
		repo, version = repo[:i], repo[i+1:]
	}
	// A colon with a slash after it belongs to a registry host's port, not a tag.
	if i := strings.LastIndex(repo, ":"); i >= 0 && !strings.Contains(repo[i:], "/") {
		if tag := repo[i+1:]; tag != "" {
			version = tag
		}
		repo = repo[:i]
	}
	return repo, version
}

// renderChart renders an already-loaded chart with the given values.
// Kept as a separate function so tests can render without OCI connectivity.
func renderChart(chrt chartpkg.Charter, values map[string]any, opts ...RenderOption) ([]byte, error) {
	ro := renderOptions{
		releaseName: "release",
		namespace:   "default",
	}
	for _, opt := range opts {
		opt(&ro)
	}
	if err := ro.context().Err(); err != nil {
		return nil, err
	}
	caps, err := ro.capabilities()
	if err != nil {
		return nil, err
	}
	// Helm's install runs this on the caller's values before it builds the render
	// values: it drops disabled subcharts and applies aliases and import-values.
	// It changes the chart, so every render loads its own.
	if c, ok := chrt.(*v2chart.Chart); ok {
		if err := v2util.ProcessDependencies(c, values); err != nil {
			return nil, errors.Wrap(err, "process chart dependencies")
		}
	}
	renderVals, err := util.ToRenderValues(chrt, values, common.ReleaseOptions{
		Name:      ro.releaseName,
		Namespace: ro.namespace,
		IsInstall: true,
		Revision:  1, // the first install, as Helm numbers it
	}, caps)
	if err != nil {
		return nil, errors.Wrap(err, "build render values")
	}
	if ro.kubeVersion != "" {
		if err := checkKubeVersion(chrt, caps.KubeVersion); err != nil {
			return nil, err
		}
	}
	rendered, err := engine.Render(chrt, renderVals)
	if err != nil {
		return nil, errors.Wrap(err, "render templates")
	}
	// The rendering is an in-process call that cannot be stopped, so a
	// context that went done during it is reported once it ends.
	if err := ro.context().Err(); err != nil {
		return nil, err
	}
	return assembleManifests(rendered), nil
}

// assembleManifests joins rendered template strings into multi-doc YAML, their
// documents in Helm's install order by kind. It skips Helm partial templates
// (basename starting with "_"), NOTES.txt and empty output. The sort is stable
// over file names taken in order, so the output is the same on every call.
func assembleManifests(rendered map[string]string) []byte {
	var blocks []manifestBlock
	for _, name := range slices.Sorted(maps.Keys(rendered)) {
		if strings.HasPrefix(filepath.Base(name), "_") {
			continue
		}
		if filepath.Base(name) == "NOTES.txt" {
			continue // skip Helm info file — not a Kubernetes manifest
		}
		blocks = append(blocks, splitTemplate(rendered[name])...)
	}
	// Helm's rule: the kind's place in InstallOrder, a kind that is not listed
	// after every listed one, and unlisted kinds by name. A file that was kept
	// whole goes behind all of them, so that a broken document never stands
	// before an object a streaming reader could still read.
	slices.SortStableFunc(blocks, func(a, b manifestBlock) int {
		return cmp.Or(
			cmp.Compare(installPlace(a), installPlace(b)),
			strings.Compare(a.kind, b.kind),
		)
	})
	var buf bytes.Buffer
	for i, block := range blocks {
		if i > 0 {
			// Only add the newline a block does not end in: one more would
			// change the value of a "|+" scalar at its end.
			if !bytes.HasSuffix(buf.Bytes(), []byte("\n")) {
				buf.WriteByte('\n')
			}
			buf.WriteString("---\n")
		}
		buf.WriteString(block.text)
	}
	return buf.Bytes()
}

// manifestBlock is one piece of a template's output: its text as the template
// wrote it, and its kind, empty when it names none. unreadable marks a whole
// file that was not cut.
type manifestBlock struct {
	kind       string
	text       string
	unreadable bool
}

// splitTemplate cuts the output of one template file into its documents where
// Helm's install cuts it. A file with a piece that does not decode as a mapping
// stays one unreadable block, so that a wrong cut never moves part of a text.
// An empty mapping, null or a lone comment decodes, and has no kind either.
func splitTemplate(content string) []manifestBlock {
	docs := releaseutil.SplitManifests(content)
	keys := slices.Collect(maps.Keys(docs))
	sort.Sort(releaseutil.BySplitManifestsOrder(keys))
	blocks := make([]manifestBlock, 0, len(keys))
	for _, key := range keys {
		var head struct {
			Kind string `json:"kind"`
		}
		if err := yaml.Unmarshal([]byte(docs[key]), &head); err != nil {
			return []manifestBlock{{text: strings.TrimLeftFunc(content, unicode.IsSpace), unreadable: true}}
		}
		blocks = append(blocks, manifestBlock{kind: head.Kind, text: docs[key]})
	}
	return blocks
}

// installPlace is the place of a block's kind in Helm's InstallOrder; a kind
// that is not listed takes the place after the last one, and an unreadable
// block the place after that.
func installPlace(block manifestBlock) int {
	if block.unreadable {
		return len(releaseutil.InstallOrder) + 1
	}
	if i := slices.Index(releaseutil.InstallOrder, block.kind); i >= 0 {
		return i
	}
	return len(releaseutil.InstallOrder)
}
