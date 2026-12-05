package v1beta1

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
			if got := typeNodes(tc.typ); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("typeNodes = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestTypeNodesTreatsBytesAsALeaf:encoding/json writes a []byte as one
// base64 string, so the fidelity test's reading of a type must stop there, as
// goKind already does, and record no element path below it.
func TestTypeNodesTreatsBytesAsALeaf(t *testing.T) {
	type withBytes struct {
		Data  []byte   `json:"data"`
		Names []string `json:"names"`
	}
	got := typeNodes(reflect.TypeFor[withBytes]())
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
	got := typeNodes(reflect.TypeFor[withArray]())
	want := map[string]node{
		"sum":   {kind: "array"},
		"sum[]": {kind: "integer"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("typeNodes = %v, want %v", got, want)
	}
}
