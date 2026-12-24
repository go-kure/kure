package kinds_test

import (
	"go/ast"
	"go/token"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/tools/go/packages"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/go-kure/kure/pkg/kubernetes/internal/upstream"
	"github.com/go-kure/kure/pkg/manifest"
)

// Why a resource of the Kubernetes API modules may stay without a scope.
const (
	preview      = "preview: no stable version"
	removedGroup = "removed API group"
	notPackaged  = "v1, not registered: written by the cluster or an administrator"
	nameTaken    = "v1, not registered: core Event has the constructor name"
)

// unknownScope is every resource of the Kubernetes API packages that
// manifest.Scope does not answer for, keyed by group/Kind, with the reason. The
// packages are k8s.io/api and the pkg/apis trees of apiextensions-apiserver and
// kube-aggregator; example code in those modules is not part of the API.
var unknownScope = map[string]string{
	"certificates.k8s.io/CertificateSigningRequest":   notPackaged,
	"certificates.k8s.io/ClusterTrustBundle":          notPackaged,
	"certificates.k8s.io/PodCertificateRequest":       notPackaged,
	"coordination.k8s.io/LeaseCandidate":              preview,
	"events.k8s.io/Event":                             nameTaken,
	"extensions/DaemonSet":                            removedGroup,
	"extensions/Deployment":                           removedGroup,
	"extensions/Ingress":                              removedGroup,
	"extensions/NetworkPolicy":                        removedGroup,
	"extensions/ReplicaSet":                           removedGroup,
	"internal.apiserver.k8s.io/StorageVersion":        preview,
	"lifecycle.k8s.io/Eviction":                       preview,
	"lifecycle.k8s.io/EvictionRequest":                preview,
	"resource.k8s.io/ResourcePoolStatusRequest":       preview,
	"scheduling.k8s.io/CompositePodGroup":             preview,
	"scheduling.k8s.io/PodGroup":                      preview,
	"scheduling.k8s.io/Workload":                      preview,
	"storagemigration.k8s.io/StorageVersionMigration": notPackaged,
}

var (
	apiVersionDir = regexp.MustCompile(`^v\d+((alpha|beta)\d+)?$`)
	stableVersion = regexp.MustCompile(`^v\d+$`)
)

// A Kubernetes bump that adds a resource kure does not register shows up here,
// and so does a listed preview kind that gains a stable version.
func TestEveryResourceWithoutAScopeIsListed(t *testing.T) {
	pkgs, err := packages.Load(
		&packages.Config{Mode: packages.NeedName | packages.NeedFiles | packages.NeedCompiledGoFiles | packages.NeedSyntax},
		"k8s.io/api/...",
		"k8s.io/apiextensions-apiserver/pkg/apis/...",
		"k8s.io/kube-aggregator/pkg/apis/...",
	)
	if err != nil {
		t.Fatal(err)
	}
	groups := map[string]string{}
	var paths []string
	for _, p := range pkgs {
		version := p.PkgPath[strings.LastIndex(p.PkgPath, "/")+1:]
		if !apiVersionDir.MatchString(version) {
			continue
		}
		group, ok := groupName(p.Syntax)
		if !ok {
			t.Fatalf("%s declares no GroupName constant", p.PkgPath)
		}
		groups[p.PkgPath] = group
		paths = append(paths, p.PkgPath)
	}
	types, err := upstream.Load(paths)
	if err != nil {
		t.Fatal(err)
	}

	seen, unknown, stable := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, typ := range types {
		if !isResource(typ.Doc) {
			continue
		}
		group := groups[typ.ImportPath]
		version := typ.ImportPath[strings.LastIndex(typ.ImportPath, "/")+1:]
		key := group + "/" + typ.Name
		seen[key] = true
		if stableVersion.MatchString(version) {
			stable[key] = true
		}
		obj := &unstructured.Unstructured{}
		obj.SetAPIVersion(strings.TrimPrefix(group+"/"+version, "/"))
		obj.SetKind(typ.Name)
		if manifest.Scope(obj, nil) == manifest.ScopeUnknown {
			unknown[key] = true
		}
	}

	// One known resource per module: without it an empty load would read as
	// "nothing is unknown".
	for _, key := range []string{"apps/Deployment", "apiextensions.k8s.io/CustomResourceDefinition", "apiregistration.k8s.io/APIService"} {
		if !seen[key] || unknown[key] {
			t.Errorf("control %s: seen=%v unknown=%v, want a resource with a known scope", key, seen[key], unknown[key])
		}
	}

	for _, key := range sortedKeys(unknown) {
		if _, ok := unknownScope[key]; !ok {
			t.Errorf("%s is a resource whose scope manifest.Scope does not know: register it, or list it in unknownScope with a reason", key)
		}
	}
	for _, key := range sortedKeys(unknownScope) {
		if !unknown[key] {
			t.Errorf("%s is listed in unknownScope but its scope is known or the modules no longer have it: drop the entry", key)
		}
		if unknownScope[key] == preview && stable[key] {
			t.Errorf("%s is listed as %q but has a stable version: register the kind, or change the reason", key, preview)
		}
	}
}

// isResource reports whether a type's markers make it a resource: +genclient,
// without +genclient:noVerbs or +genclient:onlyVerbs=create. Those two forms are
// what the review types carry.
func isResource(doc string) bool {
	generated := false
	for _, line := range strings.Split(doc, "\n") {
		switch strings.TrimSpace(line) {
		case "+genclient":
			generated = true
		case "+genclient:noVerbs", "+genclient:onlyVerbs=create":
			return false
		}
	}
	return generated
}

// groupName reads the package's GroupName constant.
func groupName(files []*ast.File) (string, bool) {
	for _, file := range files {
		for _, decl := range file.Decls {
			gen, ok := decl.(*ast.GenDecl)
			if !ok || gen.Tok != token.CONST {
				continue
			}
			for _, spec := range gen.Specs {
				value, ok := spec.(*ast.ValueSpec)
				if !ok || len(value.Names) != 1 || value.Names[0].Name != "GroupName" || len(value.Values) != 1 {
					continue
				}
				lit, ok := value.Values[0].(*ast.BasicLit)
				if !ok {
					continue
				}
				name, err := strconv.Unquote(lit.Value)
				return name, err == nil
			}
		}
	}
	return "", false
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return keys
}
