package v1beta1

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strings"
	"testing"
	"unicode"

	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/intstr"
	"sigs.k8s.io/yaml"
)

// operatorRelease is the release the types and the CRD files were taken from, and
// releaseCRDDigest the digest of its crd.yaml, which the release lists. Each file
// in crds/ is one document of it, split with yq (see the README).
const (
	operatorRelease  = "v0.76.0"
	releaseCRDDigest = "9362fcf82df73584aa6d97651090be324475345e8e48495eedf810557f00af84"
)

// crdKinds lists each kind the package carries: the CRD file in crds, its
// digest (of the split file), the served version and the spec type.
var crdKinds = []struct {
	kind    string
	file    string
	sha256  string
	version string
	spec    reflect.Type
	// openInCRD is the sorted list of the paths the CRD leaves open (it
	// preserves unknown fields there, and may still list some) below which the
	// types have paths the CRD does not list: the types are typed there, as the
	// operator's are, and what those paths hold is the operator's, not the CRD's.
	openInCRD []string
	// unlisted is the sorted list of the spec's own fields the CRD does not
	// list, for a kind whose CRD leaves the spec itself open.
	unlisted []string
	// held names the paths at and below which the two are not compared, with
	// the reason.
	held map[string]string
}{
	{
		kind: "VMSingle", file: "vmsingles.crd.yaml", version: "v1beta1",
		sha256: "9a45a02b729dde8d6f3364233263d747a65ac623f6221f270d56d86691c53416",
		spec:   reflect.TypeFor[VMSingleSpec](),
		openInCRD: []string{
			"affinity", "containers[]", "dnsConfig", "extraEnvs[]", "initContainers[]", "livenessProbe", "readinessProbe",
			"scrapeClasses[].oauth2.tls_config", "securityContext", "serviceScrapeSpec", "serviceSpec.spec", "startupProbe",
			"topologySpreadConstraints[]", "volumes[]",
		},
		held: map[string]string{"vpa": "EmbeddedVPA is held as opaque JSON (vpa.go)"},
	},
	{
		kind: "VMAgent", file: "vmagents.crd.yaml", version: "v1beta1",
		sha256: "1e12552f50b640b83f7927ccd3e9c12541349f3ddc2c6ab5f8611b086251d525",
		spec:   reflect.TypeFor[VMAgentSpec](),
		openInCRD: []string{
			"affinity", "claimTemplates[].metadata", "containers[]", "dnsConfig", "extraEnvs[]", "initContainers[]",
			"livenessProbe", "readinessProbe", "remoteWrite[].oauth2.tls_config", "scrapeClasses[].oauth2.tls_config",
			"securityContext", "serviceScrapeSpec", "serviceSpec.spec", "startupProbe", "topologySpreadConstraints[]", "volumes[]",
		},
		held: map[string]string{"vpa": "EmbeddedVPA is held as opaque JSON (vpa.go)"},
	},
	{
		kind: "VMAlert", file: "vmalerts.crd.yaml", version: "v1beta1",
		sha256: "181f545536e33c2f850005f90439e5cc851a09c1fc6097bf1287e9f5c92dc4c2",
		spec:   reflect.TypeFor[VMAlertSpec](),
		openInCRD: []string{
			"affinity", "containers[]", "datasource.oauth2", "datasource.tlsConfig", "dnsConfig", "extraEnvs[]",
			"initContainers[]", "livenessProbe", "notifier.oauth2", "notifier.tlsConfig", "notifiers[].oauth2",
			"notifiers[].tlsConfig", "readinessProbe", "remoteRead.oauth2", "remoteRead.tlsConfig", "remoteWrite.oauth2",
			"remoteWrite.tlsConfig", "securityContext", "serviceScrapeSpec", "serviceSpec.spec", "startupProbe",
			"topologySpreadConstraints[]", "volumes[]",
		},
		held: map[string]string{"vpa": "EmbeddedVPA is held as opaque JSON (vpa.go)"},
	},
	{
		kind: "VMAlertmanager", file: "vmalertmanagers.crd.yaml", version: "v1beta1",
		sha256: "8b4aa4a5647a48322abfd0fb85222f27fa293c0c71a5be634671ec4ff25e7624",
		spec:   reflect.TypeFor[VMAlertmanagerSpec](),
		openInCRD: []string{
			"affinity", "claimTemplates[].metadata", "containers[]", "dnsConfig", "eventRecorder.webhookOutputs[].httpConfig.oauth2.tls_config",
			"extraEnvs[]", "initContainers[]", "livenessProbe", "readinessProbe", "securityContext", "serviceScrapeSpec",
			"serviceSpec.spec", "startupProbe", "topologySpreadConstraints[]", "volumes[]",
		},
		held: map[string]string{"vpa": "EmbeddedVPA is held as opaque JSON (vpa.go)"},
	},
	{
		kind: "VMAlertmanagerConfig", file: "vmalertmanagerconfigs.crd.yaml", version: "v1beta1",
		sha256: "d37c37907a7ffba8165c88eb88b1e3fbc99273e0483fcdac6748a1063973eba3",
		spec:   reflect.TypeFor[VMAlertmanagerConfigSpec](),
		openInCRD: []string{
			"receivers[].discord_configs[].http_config.oauth2.tls_config", "receivers[].incidentio_configs[].http_config",
			"receivers[].jira_configs[].http_config", "receivers[].mattermost_configs[].http_config",
			"receivers[].msteams_configs[].http_config.oauth2.tls_config", "receivers[].msteamsv2_configs[].http_config",
			"receivers[].opsgenie_configs[].http_config", "receivers[].pagerduty_configs[].http_config",
			"receivers[].pushover_configs[].http_config", "receivers[].rocketchat_configs[].http_config",
			"receivers[].slack_configs[].http_config", "receivers[].sns_configs[].http_config.oauth2.tls_config",
			"receivers[].telegram_configs[].http_config", "receivers[].victorops_configs[].http_config.oauth2.tls_config",
			"receivers[].webex_configs[].http_config.oauth2.tls_config", "receivers[].webhook_configs[].http_config",
			"receivers[].wechat_configs[].http_config.oauth2.tls_config",
		},
	},
	{
		kind: "VMAuth", file: "vmauths.crd.yaml", version: "v1beta1",
		sha256: "99eeba737cee36e61072cf9179efad24a55b8d430fbfba09712a0d99aeb078c1",
		spec:   reflect.TypeFor[VMAuthSpec](),
		openInCRD: []string{
			"affinity", "containers[]", "dnsConfig", "extraEnvs[]", "initContainers[]", "livenessProbe", "readinessProbe",
			"securityContext", "serviceScrapeSpec", "serviceSpec.spec", "startupProbe", "topologySpreadConstraints[]",
			"unauthorizedAccessConfig", "volumes[]",
		},
		unlisted: []string{
			"access_log", "default_url", "discover_backend_ips", "drop_src_path_prefix_parts", "dump_request_on_errors",
			"headers", "ip_filters", "load_balancing_policy", "max_concurrent_requests", "response_headers",
			"retry_status_codes", "tlsConfig",
		},
		held: map[string]string{"vpa": "EmbeddedVPA is held as opaque JSON (vpa.go)"},
	},
	{
		kind: "VMCluster", file: "vmclusters.crd.yaml", version: "v1beta1",
		sha256: "029a4ae870d765d9f8ae178995530df66b7e0c780b98592cfc7d3f8dd35f8b4f",
		spec:   reflect.TypeFor[VMClusterSpec](),
		openInCRD: []string{
			"requestsLoadBalancer.spec", "vminsert.affinity", "vminsert.containers[]", "vminsert.dnsConfig",
			"vminsert.extraEnvs[]", "vminsert.hpa", "vminsert.initContainers[]", "vminsert.livenessProbe",
			"vminsert.readinessProbe", "vminsert.securityContext", "vminsert.serviceScrapeSpec", "vminsert.serviceSpec.spec",
			"vminsert.startupProbe", "vminsert.topologySpreadConstraints[]", "vminsert.volumes[]", "vmselect.affinity",
			"vmselect.containers[]", "vmselect.dnsConfig", "vmselect.extraEnvs[]", "vmselect.hpa",
			"vmselect.initContainers[]", "vmselect.livenessProbe", "vmselect.readinessProbe", "vmselect.securityContext",
			"vmselect.serviceScrapeSpec", "vmselect.serviceSpec.spec", "vmselect.startupProbe",
			"vmselect.topologySpreadConstraints[]", "vmselect.volumes[]", "vmstorage.affinity",
			"vmstorage.claimTemplates[]", "vmstorage.containers[]", "vmstorage.dnsConfig", "vmstorage.extraEnvs[]",
			"vmstorage.initContainers[]", "vmstorage.livenessProbe", "vmstorage.readinessProbe", "vmstorage.securityContext",
			"vmstorage.serviceScrapeSpec", "vmstorage.serviceSpec.spec", "vmstorage.startupProbe",
			"vmstorage.storage.volumeClaimTemplate", "vmstorage.topologySpreadConstraints[]", "vmstorage.volumes[]",
		},
		held: map[string]string{
			"vminsert.vpa":  "EmbeddedVPA is held as opaque JSON (vpa.go)",
			"vmselect.vpa":  "EmbeddedVPA is held as opaque JSON (vpa.go)",
			"vmstorage.vpa": "EmbeddedVPA is held as opaque JSON (vpa.go)",
			// An upstream gap at v0.76.0: the item is a bare object, so the API
			// server drops whatever is set in a vmselect claim template. The
			// operator's type, and so this copy, still holds a whole claim.
			"vmselect.claimTemplates[]": "the CRD lists no property of the item and preserves none",
		},
	},
}

// node is what the CRD or the types say of one path: its JSON kind, and whether
// the node is opaque (a value read as a whole: a quantity, a free-form object).
type node struct {
	kind string
	// open is set on a CRD node that preserves unknown fields: what the CRD
	// lists below it, if anything, need not be all there is.
	open bool
}

const anyKind = "any"

// kindsAgree is true when two readings of a path do not contradict each other.
func kindsAgree(a, b string) bool {
	if a == b || a == anyKind || b == anyKind {
		return true
	}
	intOrString := func(k string) bool { return k == "int-or-string" }
	switch {
	case intOrString(a):
		return b == "integer" || b == "string"
	case intOrString(b):
		return a == "integer" || a == "string"
	}
	// An integer is also a number.
	return (a == "integer" && b == "number") || (a == "number" && b == "integer")
}

// crdNodes reads the paths under spec of the named version of a CRD document.
func crdNodes(t *testing.T, file, version string) map[string]node {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("crds", file))
	if err != nil {
		t.Fatal(err)
	}
	var crd apiextensionsv1.CustomResourceDefinition
	if err := yaml.Unmarshal(data, &crd); err != nil {
		t.Fatalf("decode %s: %v", file, err)
	}
	for _, v := range crd.Spec.Versions {
		if v.Name != version || v.Schema == nil || v.Schema.OpenAPIV3Schema == nil {
			continue
		}
		spec, ok := v.Schema.OpenAPIV3Schema.Properties["spec"]
		if !ok {
			t.Fatalf("%s has no spec", file)
		}
		out := map[string]node{}
		var walk func(s apiextensionsv1.JSONSchemaProps, path string)
		walk = func(s apiextensionsv1.JSONSchemaProps, path string) {
			kind := s.Type
			if s.XIntOrString {
				kind = "int-or-string"
			}
			if kind == "" {
				kind = anyKind
			}
			// A node that preserves unknown fields passes whatever else is
			// written below it, and the CRD describes only what it lists. The
			// spec itself, the path "", is recorded only where it is open.
			open := s.XPreserveUnknownFields != nil && *s.XPreserveUnknownFields
			if path != "" || open {
				out[path] = node{kind: kind, open: open}
			}
			for name, p := range s.Properties {
				walk(p, join(path, name))
			}
			if s.Items != nil && s.Items.Schema != nil {
				walk(*s.Items.Schema, path+"[]")
			}
			if s.AdditionalProperties != nil && s.AdditionalProperties.Schema != nil {
				walk(*s.AdditionalProperties.Schema, path+"{}")
			}
		}
		walk(spec, "")
		return out
	}
	t.Fatalf("%s has no schema for %s", file, version)
	return nil
}

func join(path, name string) string {
	if path == "" {
		return name
	}
	return path + "." + name
}

// opaqueTypes are the Go types a value of which is read as a whole, whatever
// their fields: the CRD gives them no properties.
var opaqueTypes = map[reflect.Type]string{
	reflect.TypeFor[resource.Quantity]():         "int-or-string",
	reflect.TypeFor[intstr.IntOrString]():        "int-or-string",
	reflect.TypeFor[metav1.Time]():               "string",
	reflect.TypeFor[metav1.MicroTime]():          "string",
	reflect.TypeFor[metav1.Duration]():           "string",
	reflect.TypeFor[apiextensionsv1.JSON]():      anyKind,
	reflect.TypeFor[StringOrArray]():             anyKind,
	reflect.TypeFor[metav1.FieldsV1]():           anyKind,
	reflect.TypeFor[metav1.ManagedFieldsEntry](): anyKind,
}

// typeNodes reads the json paths of a Go type the way encoding/json does: the
// name of a field is its tag, an embedded struct without a name is flattened,
// a field tagged "-" is not there.
func typeNodes(root reflect.Type) map[string]node {
	out := map[string]node{}
	var walk func(rt reflect.Type, path string, seen []reflect.Type)
	walk = func(rt reflect.Type, path string, seen []reflect.Type) {
		for rt.Kind() == reflect.Pointer {
			rt = rt.Elem()
		}
		kind := goKind(rt)
		if path != "" {
			out[path] = node{kind: kind}
		}
		if _, ok := opaqueTypes[rt]; ok || slices.Contains(seen, rt) {
			return
		}
		switch rt.Kind() {
		case reflect.Struct:
			seen = append(slices.Clone(seen), rt)
			for i := range rt.NumField() {
				f := rt.Field(i)
				name, inline, skip := jsonName(f)
				if skip {
					continue
				}
				if inline {
					walkInline(f.Type, path, seen, walk)
					continue
				}
				if !f.IsExported() {
					continue
				}
				walk(f.Type, join(path, name), seen)
			}
		case reflect.Slice, reflect.Array:
			// A []byte is one base64 string in JSON (goKind), so nothing lies below
			// it. A [N]byte is an array of numbers, and is walked like any array.
			if rt.Kind() == reflect.Slice && rt.Elem().Kind() == reflect.Uint8 {
				return
			}
			walk(rt.Elem(), path+"[]", seen)
		case reflect.Map:
			walk(rt.Elem(), path+"{}", seen)
		default:
			// A scalar or an interface has no paths below it.
		}
	}
	walk(root, "", nil)
	return out
}

// walkInline reads the fields of an embedded struct as the fields of its parent.
func walkInline(ft reflect.Type, path string, seen []reflect.Type, walk func(reflect.Type, string, []reflect.Type)) {
	for ft.Kind() == reflect.Pointer {
		ft = ft.Elem()
	}
	for i := range ft.NumField() {
		f := ft.Field(i)
		name, inline, skip := jsonName(f)
		if skip {
			continue
		}
		if inline {
			walkInline(f.Type, path, seen, walk)
			continue
		}
		if f.IsExported() {
			walk(f.Type, join(path, name), seen)
		}
	}
}

// jsonName is the json name of a field, whether it is flattened into its
// parent (an embedded struct whose tag gives no name) and whether encoding/json
// leaves it out, which only the whole tag "-" does: "-," names the field "-".
// A tag it cannot vouch for, a name with punctuation other than "-" and "_" or
// the ",string" option, yields a name no CRD lists, so it shows as a difference.
func jsonName(f reflect.StructField) (name string, inline, skip bool) {
	tag := f.Tag.Get("json")
	if tag == "-" {
		return "", false, true
	}
	name, options, _ := strings.Cut(tag, ",")
	odd := func(c rune) bool { return !unicode.IsLetter(c) && !unicode.IsDigit(c) && c != '_' && c != '-' }
	if strings.ContainsFunc(name, odd) || slices.Contains(strings.Split(options, ","), "string") {
		return "unreadable tag " + tag, false, false
	}
	if name == "" && f.Anonymous {
		t := f.Type
		for t.Kind() == reflect.Pointer {
			t = t.Elem()
		}
		if t.Kind() == reflect.Struct {
			return "", true, false
		}
	}
	if name == "" {
		name = f.Name
	}
	return name, false, false
}

func goKind(rt reflect.Type) string {
	if k, ok := opaqueTypes[rt]; ok {
		return k
	}
	switch rt.Kind() {
	case reflect.Struct, reflect.Map:
		return "object"
	case reflect.Slice, reflect.Array:
		// encoding/json writes a []byte as a base64 string and a [N]byte as an array.
		if rt.Kind() == reflect.Slice && rt.Elem().Kind() == reflect.Uint8 {
			return "string"
		}
		return "array"
	case reflect.String:
		return "string"
	case reflect.Bool:
		return "boolean"
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return "integer"
	case reflect.Float32, reflect.Float64:
		return "number"
	case reflect.Interface:
		return anyKind
	default:
		return "unknown " + rt.String()
	}
}

// TestTypesMatchCRD holds each kind's spec type to its CRD, in both directions:
// every property path of the CRD is a path of the type and the other way
// round, and the two agree on the JSON kind at each. A field the operator adds,
// drops or retypes at a version bump fails here.
func TestTypesMatchCRD(t *testing.T) {
	for _, k := range crdKinds {
		t.Run(k.kind, func(t *testing.T) {
			crd := crdNodes(t, k.file, k.version)
			typ := typeNodes(k.spec)
			under := func(path, parent string) bool {
				return path == parent || strings.HasPrefix(path, parent+".") || strings.HasPrefix(path, parent+"[]") || strings.HasPrefix(path, parent+"{}")
			}
			held := func(path string) bool {
				for parent := range k.held {
					if under(path, parent) {
						return true
					}
				}
				return false
			}
			// nearestOpen is the deepest node of the CRD that preserves unknown
			// fields and holds path below it.
			nearestOpen := func(path string) (string, bool) {
				best := ""
				for p, n := range crd {
					if n.open && p != path && under(path, p) && len(p) > len(best) {
						best = p
					}
				}
				return best, best != ""
			}
			var problems []string
			typedBelowOpen := map[string]bool{}
			unlisted := map[string]bool{}
			for path, n := range crd {
				if path == "" || held(path) {
					continue
				}
				m, ok := typ[path]
				switch {
				case !ok:
					problems = append(problems, "in the CRD, not in the type: "+path)
				case !kindsAgree(n.kind, m.kind):
					problems = append(problems, "kind differs at "+path+": CRD "+n.kind+", type "+m.kind)
				}
			}
			for path := range typ {
				if held(path) {
					continue
				}
				if _, ok := crd[path]; ok {
					continue
				}
				// The CRD does not list the path: fine below a node that
				// preserves unknown fields, which is a stated list, and a
				// difference anywhere else.
				if parent, ok := nearestOpen(path); ok {
					typedBelowOpen[parent] = true
					continue
				}
				// Below an open spec, a whole field of it may be unlisted;
				// the names are stated per kind.
				top := path
				if i := strings.IndexAny(path, ".[{"); i >= 0 {
					top = path[:i]
				}
				if _, listed := crd[top]; !listed && crd[""].open {
					unlisted[top] = true
					continue
				}
				problems = append(problems, "in the type, not in the CRD: "+path)
			}
			if got := slices.Sorted(maps.Keys(unlisted)); !slices.Equal(got, k.unlisted) {
				problems = append(problems, fmt.Sprintf("the spec fields the CRD does not list changed:\n got  %q\n want %q", got, k.unlisted))
			}
			var typed []string
			for p := range typedBelowOpen {
				typed = append(typed, p)
			}
			sort.Strings(typed)
			if !slices.Equal(typed, k.openInCRD) {
				problems = append(problems, fmt.Sprintf("the nodes the type goes below that the CRD leaves open changed:\n got  %q\n want %q", typed, k.openInCRD))
			}
			sort.Strings(problems)
			if len(problems) > 0 {
				t.Errorf("%d differences between %s and the CRD %s of %s:\n%s", len(problems), k.spec, k.file, operatorRelease, strings.Join(problems, "\n"))
			}
		})
	}
}

// TestCRDFilesArePinned holds each file in crds to the digest the table
// states, so a CRD cannot move without the table moving with it.
func TestCRDFilesArePinned(t *testing.T) {
	for _, k := range crdKinds {
		data, err := os.ReadFile(filepath.Join("crds", k.file))
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(data)
		if got := hex.EncodeToString(sum[:]); got != k.sha256 {
			t.Errorf("%s: sha256 %s, the table pins %s (release %s, crd.yaml %s)", k.file, got, k.sha256, operatorRelease, releaseCRDDigest)
		}
	}
}
