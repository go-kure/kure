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
