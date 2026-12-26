package io

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	yamlv2 "go.yaml.in/yaml/v2"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// TestYAMLWritersOrderKeysByBytes pins that every YAML writer writes the keys
// of every map, at any depth, in byte order, on every call. The emitter's own
// comparison orders x001, x00a and x01, and the three .sql names, differently
// from one call to the next (go-kure/kure#1520).
func TestYAMLWritersOrderKeysByBytes(t *testing.T) {
	keys := []string{
		"001-init.sql", "00a.sql", "01-users.sql", "DBNAME", "DB_HOST", "file10", "file2",
		"fooBar", "foo_bar", "x001", "x00a", "x01",
	}
	data := map[string]any{}
	for _, k := range keys {
		data[k] = "v"
	}
	for _, w := range controlCharacterWriters {
		t.Run(w.name, func(t *testing.T) {
			u := &unstructured.Unstructured{Object: map[string]any{
				"apiVersion": "v1",
				"kind":       "ConfigMap",
				"metadata":   map[string]any{"name": "order"},
				"data":       data,
				"items":      []any{map[string]any{"nested": data}},
			}}
			// The emitter's order followed Go's map iteration, so one call
			// shows little.
			for range 200 {
				out, err := w.write(u)
				if err != nil {
					t.Fatalf("write: %v", err)
				}
				var got []string
				for _, line := range strings.Split(string(out), "\n") {
					k, v, _ := strings.Cut(strings.TrimLeft(line, " -"), ": ")
					if v == "v" {
						got = append(got, k)
					}
				}
				if want := slices.Concat(keys, keys); !slices.Equal(got, want) {
					t.Fatalf("keys in order\n %q\nwant\n %q", got, want)
				}
			}
		})
	}
}

// inByteOrder rewrites a YAML mapping with the keys of every map in byte
// order, so that the output of sigs.k8s.io/yaml can be compared with a
// writer's in everything but the order of keys.
func inByteOrder(t *testing.T, doc []byte) []byte {
	t.Helper()
	var m yamlv2.MapSlice
	if err := yamlv2.Unmarshal(doc, &m); err != nil {
		t.Fatalf("read %q: %v", doc, err)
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
	out, err := yamlv2.Marshal(m)
	if err != nil {
		t.Fatalf("write %q: %v", doc, err)
	}
	return out
}
