package typecopytest

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// Kind is one kind a package carries: the CRD file in its crds directory, the
// digest of that file, the served version and the spec type.
type Kind struct {
	Kind    string
	File    string
	SHA256  string
	Version string
	Spec    reflect.Type
	// OpenInCRD is the sorted list of the paths the CRD leaves open (it
	// preserves unknown fields there, and may still list some) below which the
	// types have paths the CRD does not list: the types are typed there, as the
	// operator's are, and what those paths hold is the operator's, not the CRD's.
	OpenInCRD []string
	// Unlisted is the sorted list of the spec's own fields the CRD does not
	// list, for a kind whose CRD leaves the spec itself open.
	Unlisted []string
	// Held names the paths at and below which the two are not compared, with
	// the reason.
	Held map[string]string
}

// Copy is what a package states of its copy of an operator's types.
type Copy struct {
	// Release is the operator release the types and the CRD files were taken
	// from, and ReleaseCRDDigest the digest of its crd.yaml, which the release
	// lists. Each file in crds is one document of it.
	Release          string
	ReleaseCRDDigest string
	// Wholes names, with their JSON kind, the copy's own types that are read as
	// a whole.
	Wholes map[reflect.Type]string
	Kinds  []Kind
}

// CheckTypesMatchCRD holds each kind's spec type to its CRD, in both
// directions: every property path of the CRD is a path of the type and the
// other way round, and the two agree on the JSON kind at each. A field the
// operator adds, drops or retypes at a version bump fails here.
func CheckTypesMatchCRD(t *testing.T, c Copy) {
	t.Helper()
	for _, k := range c.Kinds {
		t.Run(k.Kind, func(t *testing.T) {
			problems := differences(crdNodes(t, k.File, k.Version), typeNodes(k.Spec, c.Wholes), k)
			if len(problems) > 0 {
				t.Errorf("%d differences between %s and the CRD %s of %s:\n%s", len(problems), k.Spec, k.File, c.Release, strings.Join(problems, "\n"))
			}
		})
	}
}

// differences lists, sorted, what the type's paths and the CRD's say
// differently beyond what the kind states.
func differences(crd, typ map[string]node, k Kind) []string {
	under := func(path, parent string) bool {
		return path == parent || strings.HasPrefix(path, parent+".") || strings.HasPrefix(path, parent+"[]") || strings.HasPrefix(path, parent+"{}")
	}
	held := func(path string) bool {
		for parent := range k.Held {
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
	if got := slices.Sorted(maps.Keys(unlisted)); !slices.Equal(got, k.Unlisted) {
		problems = append(problems, fmt.Sprintf("the spec fields the CRD does not list changed:\n got  %q\n want %q", got, k.Unlisted))
	}
	if got := slices.Sorted(maps.Keys(typedBelowOpen)); !slices.Equal(got, k.OpenInCRD) {
		problems = append(problems, fmt.Sprintf("the nodes the type goes below that the CRD leaves open changed:\n got  %q\n want %q", got, k.OpenInCRD))
	}
	slices.Sort(problems)
	return problems
}

// CheckCRDFilesPinned holds each file in crds to the digest the table states,
// so a CRD cannot move without the table moving with it.
func CheckCRDFilesPinned(t *testing.T, c Copy) {
	t.Helper()
	for _, k := range c.Kinds {
		data, err := os.ReadFile(filepath.Join("crds", k.File))
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(data)
		if got := hex.EncodeToString(sum[:]); got != k.SHA256 {
			t.Errorf("%s: sha256 %s, the table pins %s (release %s, crd.yaml %s)", k.File, got, k.SHA256, c.Release, c.ReleaseCRDDigest)
		}
	}
}
