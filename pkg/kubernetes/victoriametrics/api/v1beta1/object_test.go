package v1beta1

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

// TestImageReference: a digest is written after an `@`, any other tag after a `:`.
func TestImageReference(t *testing.T) {
	digest := "sha256:" + strings.Repeat("ab", 32)
	for name, tc := range map[string]struct {
		image Image
		want  string
	}{
		"a tag":      {Image{Repository: "registry.example/app", Tag: "1.2.3"}, "registry.example/app:1.2.3"},
		"a digest":   {Image{Repository: "registry.example/app", Tag: digest}, "registry.example/app@" + digest},
		"a short id": {Image{Repository: "registry.example/app", Tag: "sha256:ab"}, "registry.example/app:sha256:ab"},
	} {
		if got := tc.image.Reference(); got != tc.want {
			t.Errorf("%s: Reference() = %q, want %q", name, got, tc.want)
		}
	}
}

// TestDeepCopy: a copy of a spec and of an object shares nothing with it, and
// reads the same.
func TestDeepCopy(t *testing.T) {
	var spec VMSingleSpec
	if err := json.Unmarshal([]byte(`{"logLevel":"INFO","extraArgs":{"a":"b"},"replicaCount":0,"vpa":{"updatePolicy":{}}}`), &spec); err != nil {
		t.Fatal(err)
	}
	copied := spec.DeepCopySpec()
	if !reflect.DeepEqual(&spec, copied) {
		t.Errorf("copy = %+v, want %+v", copied, spec)
	}
	copied.ExtraArgs["a"] = "changed"
	if spec.ExtraArgs["a"] != "b" {
		t.Error("the copy shares its extraArgs map with the spec")
	}
	if spec.ReplicaCount == nil || copied.ReplicaCount == nil || spec.ReplicaCount == copied.ReplicaCount {
		t.Error("the copy shares its replicaCount pointer with the spec, or lost the authored 0")
	}
	obj := &VMSingle{Spec: spec}
	obj.Name = "db"
	if got, _ := obj.DeepCopyObject().(*VMSingle); got == nil || got.Name != "db" || got.Spec.LogLevel != "INFO" {
		t.Errorf("object copy = %+v", got)
	}
	var none *VMSingle
	if none.DeepCopyObject() != nil || (*VMSingleSpec)(nil).DeepCopySpec() != nil {
		t.Error("a nil copies to nil")
	}
}
