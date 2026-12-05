package typecopytest

import (
	"reflect"
	"testing"
)

// TestTypeNodesReadsEveryTagShape: only the whole tag "-" removes a field.
// encoding/json writes a field tagged "-," under the key "-", so the reading of
// a type must record it, or a CRD that lacks it would not be reported.
func TestTypeNodesReadsEveryTagShape(t *testing.T) {
	type Embedded struct {
		Inner string `json:"inner"`
	}
	type shapes struct {
		Embedded `json:",inline"`
		Skipped  string `json:"-"`
		Dash     string `json:"-,"` //nolint:staticcheck // SA5008: the odd tag is what this test reads
		Named    string `json:"named,omitempty"`
		Bare     string
		Options  string `json:",omitempty"`
	}
	type dashOmitted struct {
		Dash string `json:"-,omitempty"` //nolint:staticcheck // SA5008: as above
	}
	type embedsDash struct {
		Embedded `json:"-,"` //nolint:staticcheck // SA5008: as above
	}
	type skipsEmbedded struct {
		Embedded `json:"-"`
	}
	for _, tc := range []struct {
		name string
		typ  reflect.Type
		want map[string]node
	}{
		{"shapes", reflect.TypeFor[shapes](), map[string]node{
			"inner": {kind: "string"}, "-": {kind: "string"}, "named": {kind: "string"},
			"Bare": {kind: "string"}, "Options": {kind: "string"},
		}},
		{"dash with an option", reflect.TypeFor[dashOmitted](), map[string]node{"-": {kind: "string"}}},
		{"embedded under the name dash", reflect.TypeFor[embedsDash](), map[string]node{
			"-": {kind: "object"}, "-.inner": {kind: "string"},
		}},
		{"embedded and skipped", reflect.TypeFor[skipsEmbedded](), map[string]node{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := typeNodes(tc.typ, nil); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("typeNodes = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestTypeNodesDoesNotGuessAtOddTags: encoding/json writes a name with
// punctuation by rules of its own, and the ",string" option writes a scalar as
// a string. The reading follows neither, so such a field must show as one the
// CRD cannot match, never under a name or a kind it may not have. The types are
// built with reflect because the linters reject such tags in source.
func TestTypeNodesDoesNotGuessAtOddTags(t *testing.T) {
	for _, tag := range []reflect.StructTag{
		`json:"bad\\name"`, `json:"it's"`, "json:\"a\\\"b\"", `json:"a b"`, `json:"'-'"`, `json:"count,string"`, `json:",string"`,
	} {
		typ := reflect.StructOf([]reflect.StructField{{Name: "Count", Type: reflect.TypeFor[int](), Tag: tag}})
		got := typeNodes(typ, nil)
		want := map[string]node{"unreadable tag " + tag.Get("json"): {kind: "integer"}}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: typeNodes = %v, want %v", tag, got, want)
		}
	}
}

// TestTypeNodesTreatsBytesAsALeaf: encoding/json writes a []byte as one
// base64 string, so the fidelity test's reading of a type must stop there, as
// goKind already does, and record no element path below it.
func TestTypeNodesTreatsBytesAsALeaf(t *testing.T) {
	type withBytes struct {
		Data  []byte   `json:"data"`
		Names []string `json:"names"`
	}
	got := typeNodes(reflect.TypeFor[withBytes](), nil)
	want := map[string]node{
		"data":    {kind: "string"},
		"names":   {kind: "array"},
		"names[]": {kind: "string"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("typeNodes = %v, want %v", got, want)
	}
}

// TestTypeNodesWalksAByteArray: only a byte slice is a string in JSON;
// encoding/json writes a [N]byte as an array of numbers, so the reading of a
// type must record it as an array with integer elements, or a field changed
// from []byte to [N]byte would read the same and hide the schema difference.
func TestTypeNodesWalksAByteArray(t *testing.T) {
	type withArray struct {
		Sum [2]byte `json:"sum"`
	}
	got := typeNodes(reflect.TypeFor[withArray](), nil)
	want := map[string]node{
		"sum":   {kind: "array"},
		"sum[]": {kind: "integer"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("typeNodes = %v, want %v", got, want)
	}
}

// TestKindsAgree: a number and an integer differ, a typed CRD node refuses an
// interface field, an untyped CRD node or a type read whole constrains nothing,
// and int-or-string takes either.
func TestKindsAgree(t *testing.T) {
	iface := typeNodes(reflect.TypeFor[struct {
		V any `json:"v"`
	}](), nil)["v"].kind
	for name, tc := range map[string]struct {
		crd, typ string
		want     bool
	}{
		"same":                        {"integer", "integer", true},
		"float for an integer":        {"integer", "number", false},
		"integer for a number":        {"number", "integer", false},
		"interface for a string":      {"string", iface, false},
		"interface for untyped node":  {anyKind, iface, true},
		"whole for a typed node":      {"object", anyKind, true},
		"string for int-or-string":    {"int-or-string", "string", true},
		"integer for int-or-string":   {"int-or-string", "integer", true},
		"boolean for int-or-string":   {"int-or-string", "boolean", false},
		"int-or-string type, integer": {"integer", "int-or-string", true},
	} {
		if got := kindsAgree(tc.crd, tc.typ); got != tc.want {
			t.Errorf("%s: kindsAgree(%q, %q) = %v, want %v", name, tc.crd, tc.typ, got, tc.want)
		}
	}
}

// TestTypeNodesReadsANamedTypeWhole: a type the copy names is one node of the
// kind it states, with nothing below it.
func TestTypeNodesReadsANamedTypeWhole(t *testing.T) {
	type list []string
	type holds struct {
		Match list `json:"match"`
	}
	got := typeNodes(reflect.TypeFor[holds](), map[reflect.Type]string{reflect.TypeFor[list](): anyKind})
	if want := (map[string]node{"match": {kind: anyKind}}); !reflect.DeepEqual(got, want) {
		t.Errorf("typeNodes = %v, want %v", got, want)
	}
}
