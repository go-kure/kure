package typecopytest

import (
	"strings"
	"testing"
)

// TestDifferencesReportsWhatAKindDoesNotState: each way the two readings can
// differ is reported, and passes only where the kind states it.
func TestDifferencesReportsWhatAKindDoesNotState(t *testing.T) {
	str, obj := node{kind: "string"}, node{kind: "object"}
	open := node{kind: "object", open: true}
	for _, tc := range []struct {
		name     string
		crd, typ map[string]node
		kind     Kind
		want     string // "" for no difference
	}{
		{"same", map[string]node{"a": str}, map[string]node{"a": str}, Kind{}, ""},
		{"missing from the type", map[string]node{"a": str}, map[string]node{}, Kind{}, "in the CRD, not in the type: a"},
		{"missing from the CRD", map[string]node{}, map[string]node{"a": str}, Kind{}, "in the type, not in the CRD: a"},
		{"another kind", map[string]node{"a": str}, map[string]node{"a": obj}, Kind{}, "kind differs at a"},
		{"held", map[string]node{"a": str}, map[string]node{"a": obj}, Kind{Held: map[string]string{"a": "why"}}, ""},
		{"below an open node, unstated", map[string]node{"a": open}, map[string]node{"a": obj, "a.b": str}, Kind{}, "leaves open changed"},
		{"below an open node, stated", map[string]node{"a": open}, map[string]node{"a": obj, "a.b": str}, Kind{OpenInCRD: []string{"a"}}, ""},
		{"stated open, nothing below", map[string]node{"a": open}, map[string]node{"a": obj}, Kind{OpenInCRD: []string{"a"}}, "leaves open changed"},
		{"unlisted below an open spec, unstated", map[string]node{"": open}, map[string]node{"a": str}, Kind{}, "does not list changed"},
		{"unlisted below an open spec, stated", map[string]node{"": open}, map[string]node{"a": str}, Kind{Unlisted: []string{"a"}}, ""},
		{"missing below a listed field of an open spec", map[string]node{"": open, "a": obj}, map[string]node{"a": obj, "a.b": str}, Kind{}, "in the type, not in the CRD: a.b"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := strings.Join(differences(tc.crd, tc.typ, tc.kind), "\n")
			if (tc.want == "") != (got == "") || !strings.Contains(got, tc.want) {
				t.Errorf("differences = %q, want %q", got, tc.want)
			}
		})
	}
}
