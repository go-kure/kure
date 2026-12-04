package v1beta1

import (
	"reflect"
	"testing"
)

// TestTypeNodesTreatsBytesAsALeaf: encoding/json writes a []byte as one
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
