package io

import (
	"bytes"
	"fmt"
	"slices"
	"strings"
	"testing"

	yamlv2 "go.yaml.in/yaml/v2"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// TestYAMLWritersOrderKeysByBytes pins that each writer of
// controlCharacterWriters writes the same bytes on 200 calls, with the keys of
// the two maps below, at different depths, in byte order. SaveFile and
// PrintObjectsAsYAML call two of those writers.
//
// The emitter's own comparison orders x001, x00a and x01, and the three .sql
// names, differently from one call to the next (go-kure/kure#1520). The
// KubernetesFieldOrder writer does not use it and was not affected.
func TestYAMLWritersOrderKeysByBytes(t *testing.T) {
	keys := []string{
		"001-init.sql", "00a.sql", "01-users.sql", "DBNAME", "DB_HOST", "file10", "file2",
		"fooBar", "foo_bar", "x001", "x00a", "x01",
	}
	data, nested := map[string]any{}, map[string]any{}
	var want []string
	for _, k := range keys {
		data[k], nested[k] = "v", "w"
		want = append(want, k+" v")
	}
	for _, k := range keys {
		want = append(want, k+" w")
	}
	for _, w := range controlCharacterWriters {
		t.Run(w.name, func(t *testing.T) {
			u := &unstructured.Unstructured{Object: map[string]any{
				"apiVersion": "v1",
				"kind":       "ConfigMap",
				"metadata":   map[string]any{"name": "order"},
				"data":       data,
				"items":      []any{map[string]any{"nested": nested}},
			}}
			var first []byte
			// The emitter's order followed Go's map iteration, so one call
			// shows little.
			for range 200 {
				out, err := w.write(u)
				if err != nil {
					t.Fatalf("write: %v", err)
				}
				if first == nil {
					first = out
				}
				if !bytes.Equal(out, first) {
					t.Fatalf("two calls differ:\n%s\nand\n%s", first, out)
				}
			}
			var got []string
			for _, line := range strings.Split(string(first), "\n") {
				k, v, _ := strings.Cut(strings.TrimLeft(line, " -"), ": ")
				if v == "v" || v == "w" {
					got = append(got, k+" "+v)
				}
			}
			if !slices.Equal(got, want) {
				t.Fatalf("keys in order\n %q\nwant\n %q", got, want)
			}
		})
	}
}

// inByteOrder rewrites a YAML mapping with the keys of every map in byte
// order, so that the output of sigs.k8s.io/yaml can be compared with a
// writer's in everything but the order of keys. It fails the test where
// reading and writing doc unchanged would not give doc's own bytes back, as
// with the float -0, which is written -0 and read back as the integer 0.
func inByteOrder(t *testing.T, doc []byte) []byte {
	t.Helper()
	var m yamlv2.MapSlice
	if err := yamlv2.Unmarshal(doc, &m); err != nil {
		t.Fatalf("read %q: %v", doc, err)
	}
	write := func() []byte {
		out, err := yamlv2.Marshal(m)
		if err != nil {
			t.Fatalf("write %q: %v", doc, err)
		}
		return out
	}
	if again := write(); !bytes.Equal(again, doc) {
		t.Fatalf("a read and a write change the reference:\n%q\nbecomes\n%q", doc, again)
	}
	var order func(v any)
	order = func(v any) {
		switch val := v.(type) {
		case yamlv2.MapSlice:
			slices.SortFunc(val, func(a, b yamlv2.MapItem) int {
				return strings.Compare(fmt.Sprint(a.Key), fmt.Sprint(b.Key))
			})
			for _, item := range val {
				order(item.Value)
			}
		case []any:
			for _, item := range val {
				order(item)
			}
		}
	}
	order(m)
	return write()
}
