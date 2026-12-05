package typecopytest

import (
	"crypto/sha256"
	"encoding/hex"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/intstr"
)

// The fixture is a copy of one invented kind, with a field of each shape the
// checks treat apart, run through the entry points the copies' tests call.

type fixtureNested struct {
	Free string `json:"free,omitempty"`
}

// FixtureDeeper and FixtureInline are exported so that an embedded pointer to
// one can be set, as in the operator's types.
type FixtureDeeper struct {
	Deep string `json:"deep,omitempty"`
}

type FixtureInline struct {
	FixtureDeeper `json:",inline"`
	Inner         string `json:"inner,omitempty"`
	Hidden        string `json:"-"`
}

type fixtureSpec struct {
	Name   string             `json:"name,omitempty"`
	Count  *int32             `json:"count,omitempty"`
	Limit  uint32             `json:"limit,omitempty"`
	Ratio  float64            `json:"ratio,omitempty"`
	Ready  bool               `json:"ready,omitempty"`
	Size   resource.Quantity  `json:"size,omitempty"`
	Port   intstr.IntOrString `json:"port,omitempty"`
	At     metav1.Time        `json:"at,omitempty"`
	Tags   []string           `json:"tags,omitempty"`
	Labels map[string]string  `json:"labels,omitempty"`
	Nested *fixtureNested     `json:"nested,omitempty"`

	*FixtureInline `json:",inline"`
}

func (in *fixtureSpec) DeepCopy() *fixtureSpec {
	if in == nil {
		return nil
	}
	out := *in
	if in.Count != nil {
		count := *in.Count
		out.Count = &count
	}
	out.Size = in.Size.DeepCopy()
	out.At = *in.At.DeepCopy()
	out.Tags = slices.Clone(in.Tags)
	out.Labels = maps.Clone(in.Labels)
	if in.Nested != nil {
		nested := *in.Nested
		out.Nested = &nested
	}
	if in.FixtureInline != nil {
		inline := *in.FixtureInline
		out.FixtureInline = &inline
	}
	return &out
}

type fixtureList []string

func (in fixtureList) DeepCopy() fixtureList { return slices.Clone(in) }

const fixtureCRD = `apiVersion: apiextensions.k8s.io/v1
kind: CustomResourceDefinition
metadata: {name: fixtures.example.test}
spec:
  group: example.test
  names: {kind: Fixture, plural: fixtures}
  scope: Namespaced
  versions:
  - name: v0
  - name: v1
    schema:
      openAPIV3Schema:
        type: object
        properties:
          spec:
            type: object
            properties:
              name: {type: string}
              count: {type: integer}
              limit: {type: integer}
              ratio: {type: number}
              ready: {type: boolean}
              size: {x-kubernetes-int-or-string: true}
              port: {x-kubernetes-int-or-string: true}
              at: {type: string}
              tags: {type: array, items: {type: string}}
              labels: {type: object, additionalProperties: {type: string}}
              nested: {type: object, x-kubernetes-preserve-unknown-fields: true}
              deep: {type: string}
              inner: {type: string}
`

// inFixtureDir runs the rest of the test in a directory laid out as a copying
// package's: the CRD below crds and a deepcopy.go beside it.
func inFixtureDir(t *testing.T) Copy {
	t.Helper()
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "crds"), 0o750); err != nil {
		t.Fatal(err)
	}
	deepcopy := "func (in *fixtureSpec) DeepCopy() *fixtureSpec {\n}\nfunc (in fixtureList) DeepCopy() fixtureList {\n}\n"
	for name, content := range map[string]string{"crds/fixtures.crd.yaml": fixtureCRD, "deepcopy.go": deepcopy} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(dir)
	sum := sha256.Sum256([]byte(fixtureCRD))
	return Copy{Release: "v0", Kinds: []Kind{{
		Kind: "Fixture", File: "fixtures.crd.yaml", Version: "v1", SHA256: hex.EncodeToString(sum[:]),
		Spec: reflect.TypeFor[fixtureSpec](), OpenInCRD: []string{"nested"},
	}}}
}

func TestChecksPassOnAFaithfulCopy(t *testing.T) {
	c := inFixtureDir(t)
	copied := []any{&fixtureSpec{}, &fixtureList{}}
	CheckTypesMatchCRD(t, c)
	CheckCRDFilesPinned(t, c)
	CheckDeepCopyListIsComplete(t, copied)
	CheckDeepCopyEveryType(t, copied)
}

// TestSharedMemoryNamesWhatACopyAliases: a shallow copy shares its pointer,
// slice and map fields, and each is named.
func TestSharedMemoryNamesWhatACopyAliases(t *testing.T) {
	var src fixtureSpec
	fillValue(reflect.ValueOf(&src).Elem(), 0)
	shallow := src
	got := sharedMemory(reflect.ValueOf(src), reflect.ValueOf(shallow), "spec")
	want := []string{"spec.Count", "spec.Tags", "spec.Labels", "spec.Nested", "spec.FixtureInline"}
	if !slices.Equal(got, want) {
		t.Errorf("sharedMemory = %q, want %q", got, want)
	}
	empty := reflect.ValueOf(fixtureSpec{})
	if unset := sharedMemory(empty, empty, "spec"); len(unset) != 0 {
		t.Errorf("unset fields are shared: %q", unset)
	}
	if deep := sharedMemory(reflect.ValueOf(src), reflect.ValueOf(*src.DeepCopy()), "spec"); len(deep) != 0 {
		t.Errorf("a deep copy shares %q", deep)
	}
}
