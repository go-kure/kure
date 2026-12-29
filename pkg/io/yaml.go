package io

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"strconv"

	yamlv2 "go.yaml.in/yaml/v2"
	kjson "k8s.io/apimachinery/pkg/runtime/serializer/json"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/yaml"

	"github.com/go-kure/kure/pkg/errors"
	"github.com/go-kure/kure/pkg/kubernetes"
)

// Buffer is a simple in-memory buffer that implements io.Reader and io.Writer
// and can marshal and unmarshal YAML representations of objects.
type Buffer struct {
	bytes.Buffer
}

// Marshal writes the YAML representation of obj to the buffer. obj is read
// through its JSON form, as [Marshal] reads it, and every string reads back
// unchanged.
func (b *Buffer) Marshal(obj any) error {
	b.Reset()
	data, err := marshalYAML(obj)
	if err != nil {
		return err
	}
	_, err = b.Write(data)
	return err
}

// Unmarshal parses the buffer contents as YAML into obj.
func (b *Buffer) Unmarshal(obj any) error {
	return yaml.Unmarshal(b.Bytes(), obj)
}

// Marshal writes the YAML representation of obj to w. obj is read through its
// JSON form, so json struct tags and MarshalJSON apply. Every string reads back
// unchanged: one holding NEL, DEL, a C1 control, U+FFFE or U+FFFF is written
// double-quoted with escapes.
func Marshal(w io.Writer, obj any) error {
	data, err := marshalYAML(obj)
	if err != nil {
		return err
	}
	_, err = w.Write(data)
	return err
}

// Unmarshal reads YAML from r into obj.
func Unmarshal(r io.Reader, obj any) error {
	data, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	return yaml.Unmarshal(data, obj)
}

// SaveFile marshals obj as YAML and writes it to the given file path.
func SaveFile(path string, obj any) (retErr error) {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer func() {
		if cerr := f.Close(); cerr != nil && retErr == nil {
			retErr = cerr
		}
	}()
	return Marshal(f, obj)
}

// LoadFile reads YAML from the given path and unmarshals it into obj.
func LoadFile(path string, obj any) (retErr error) {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() {
		if cerr := f.Close(); cerr != nil && retErr == nil {
			retErr = cerr
		}
	}()
	return Unmarshal(f, obj)
}

// EncodeObjectsTo encodes objects as JSON, or as YAML when yamlOutput is true,
// each followed by a "---" separator line. The objects are written as they
// are, without the cleanup [EncodeObjectsToYAML] does. In YAML every string
// reads back unchanged, as in [Marshal].
func EncodeObjectsTo(objects []*client.Object, yamlOutput bool) ([]byte, error) {
	serializer := kjson.NewSerializerWithOptions(
		kjson.DefaultMetaFactory, kubernetes.Scheme, kubernetes.Scheme,
		kjson.SerializerOptions{Yaml: false, Pretty: false, Strict: false},
	)

	var buf bytes.Buffer
	for _, obj := range objects {
		if !yamlOutput {
			if err := serializer.Encode(*obj, &buf); err != nil {
				return nil, err
			}
		} else {
			var j bytes.Buffer
			if err := serializer.Encode(*obj, &j); err != nil {
				return nil, err
			}
			data, err := jsonToYAML(j.Bytes())
			if err != nil {
				return nil, err
			}
			buf.Write(data)
		}
		// Add YAML document separator
		buf.WriteString("---\n")
	}
	return buf.Bytes(), nil
}

// EncodeObjectsToYAML encodes Kubernetes objects to clean YAML, stripping
// all known server-managed metadata fields by default (see [StripServerFieldsFull]).
// Every string reads back unchanged: one holding NEL, DEL, a C1 control,
// U+FFFE or U+FFFF is written double-quoted with escapes.
func EncodeObjectsToYAML(objects []*client.Object) ([]byte, error) {
	return EncodeObjectsToYAMLWithOptions(objects, EncodeOptions{})
}

// EncodeObjectsToYAMLWithOptions encodes Kubernetes objects to clean YAML with
// configurable output options. When opts.KubernetesFieldOrder is true,
// top-level fields are emitted in the conventional order used by kubectl,
// Helm, and Kustomize (apiVersion, kind, metadata, spec, ..., status last).
// In either field order every string reads back unchanged, as in
// [EncodeObjectsToYAML].
func EncodeObjectsToYAMLWithOptions(objects []*client.Object, opts EncodeOptions) ([]byte, error) {
	var buf bytes.Buffer
	for i, obj := range objects {
		cleaned, err := marshalCleanResource(*obj, opts)
		if err != nil {
			return nil, err
		}
		if i > 0 {
			buf.WriteString("---\n")
		}
		buf.Write(cleaned)
	}
	return buf.Bytes(), nil
}

func EncodeObjectsToJSON(objects []*client.Object) ([]byte, error) {
	return EncodeObjectsTo(objects, false)
}

// marshalCleanResource serializes a single Kubernetes resource to clean YAML,
// stripping server-managed fields that are artifacts of K8s API machinery.
// The set of stripped fields is controlled by opts.ServerFieldStripping:
//   - Full (default): managedFields, resourceVersion, uid, generation, selfLink,
//     kubectl.kubernetes.io/last-applied-configuration annotation,
//     null creationTimestamp, and empty status
//   - Basic: null creationTimestamp and empty status only
//   - None: no stripping
func marshalCleanResource(obj client.Object, opts EncodeOptions) ([]byte, error) {
	jsonBytes, err := json.Marshal(obj)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal resource to JSON: %w", err)
	}

	raw, err := decodeResourceMap(jsonBytes)
	if err != nil {
		return nil, fmt.Errorf("failed to unmarshal JSON for cleanup: %w", err)
	}

	cleanResourceMap(raw, opts.ServerFieldStripping)

	if opts.KubernetesFieldOrder {
		return marshalOrderedYAML(raw)
	}

	// Through JSON again, as sigs.k8s.io/yaml.Marshal did: a float64 holding
	// an integer is then written as that integer, and a nil map as null.
	out, err := marshalYAML(raw)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal cleaned resource to YAML: %w", err)
	}

	return out, nil
}

// marshalYAML writes obj as YAML through its JSON form, as
// sigs.k8s.io/yaml.Marshal does, without that package's JSON-to-YAML step.
// That step reads the JSON back with a YAML 1.1 parser, which folds NEL and
// refuses DEL, the other C1 controls, U+FFFE and U+FFFF; the emitter it then
// calls writes them as escapes when given the value directly.
func marshalYAML(obj any) ([]byte, error) {
	j, err := json.Marshal(obj)
	if err != nil {
		return nil, errors.Wrap(err, "marshal to JSON")
	}
	return jsonToYAML(j)
}

// jsonToYAML writes the JSON value j as YAML. Numbers are kept as
// decodeResourceMap keeps them, and one no float64 holds as its text (see
// yamlNumber).
func jsonToYAML(j []byte) ([]byte, error) {
	dec := json.NewDecoder(bytes.NewReader(j))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, errors.Wrap(err, "read JSON for YAML output")
	}
	v, err := convertNumbers(v, yamlNumber)
	if err != nil {
		return nil, errors.Wrap(err, "read JSON number for YAML output")
	}
	return emitYAML(v)
}

// emitYAML writes v, a value decoded from JSON, as YAML with the emitter
// sigs.k8s.io/yaml.Marshal ends in, keys in byte order (see inKeyOrder). For
// every value that function writes unchanged, only the order of keys can
// differ from its output.
func emitYAML(v any) ([]byte, error) {
	standIn := ""
	out, err := yamlv2.Marshal(inKeyOrder(v, &standIn))
	if err != nil {
		return nil, errors.Wrap(err, "write YAML")
	}
	if standIn != "" {
		out = bytes.ReplaceAll(out, []byte(standIn), []byte(`"<<"`))
	}
	return out, nil
}

// inKeyOrder returns v with every map, at any depth, as a yamlv2.MapSlice in
// the byte order of its keys, which the emitter writes as given. It sorts a map
// itself with a comparison that is not transitive (x001, x00a, x01), so the
// order it writes can differ from one call to the next. Lists are changed in
// place.
//
// The emitter writes a key "<<" plain, a merge key to a reader, and cannot be
// told to quote it. Such a key becomes *standIn, a random text drawn when first
// needed, which the caller replaces by the quoted key in the output.
func inKeyOrder(v any, standIn *string) any {
	switch val := v.(type) {
	case map[string]any:
		out := make(yamlv2.MapSlice, 0, len(val))
		for _, k := range slices.Sorted(maps.Keys(val)) {
			item := yamlv2.MapItem{Key: k, Value: inKeyOrder(val[k], standIn)}
			if k == "<<" {
				if *standIn == "" {
					// The first byte keeps the emitter from quoting it.
					*standIn = "q" + rand.Text()
				}
				item.Key = *standIn
			}
			out = append(out, item)
		}
		return out
	case []any:
		for i, item := range val {
			val[i] = inKeyOrder(item, standIn)
		}
	}
	return v
}

// decodeResourceMap reads the JSON of one resource into a map. A number is
// read as an int64 where it fits one, as a uint64 where it fits that, and as
// a float64 otherwise. Decoding straight into the map would read every number
// as a float64, which rounds an integer above 2^53.
func decodeResourceMap(data []byte) (map[string]any, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var raw map[string]any
	if err := dec.Decode(&raw); err != nil {
		return nil, err
	}
	if _, err := convertNumbers(raw, convertNumber); err != nil {
		return nil, err
	}
	return raw, nil
}

// convertNumbers replaces every json.Number in v, at any depth, by the value
// convert gives for it, and returns the value to store for v.
func convertNumbers(v any, convert func(json.Number) (any, error)) (any, error) {
	switch val := v.(type) {
	case json.Number:
		return convert(val)
	case map[string]any:
		for k, item := range val {
			converted, err := convertNumbers(item, convert)
			if err != nil {
				return nil, err
			}
			val[k] = converted
		}
	case []any:
		for i, item := range val {
			converted, err := convertNumbers(item, convert)
			if err != nil {
				return nil, err
			}
			val[i] = converted
		}
	}
	return v, nil
}

// yamlNumber is convertNumber for YAML output, except that a number no
// float64 holds, such as 1e309, is kept as its JSON text.
// sigs.k8s.io/yaml.JSONToYAML read such a number as a string and wrote it
// unquoted, and the emitter writes that text unquoted too.
func yamlNumber(n json.Number) (any, error) {
	if v, err := convertNumber(n); err == nil {
		return v, nil
	}
	return n.String(), nil
}

// convertNumber returns n as an int64, else as a uint64, else as a float64.
func convertNumber(n json.Number) (any, error) {
	if i, err := n.Int64(); err == nil {
		return i, nil
	}
	if u, err := strconv.ParseUint(n.String(), 10, 64); err == nil {
		return u, nil
	}
	return n.Float64()
}

// cleanResourceMap removes server-managed fields from a resource map.
// The level parameter controls which fields are removed.
func cleanResourceMap(m map[string]any, level ServerFieldStripping) {
	if level == StripServerFieldsNone {
		return
	}
	removeEmptyStatus(m)
	cleanMetadata(m, "metadata", level)

	// spec.template.metadata (Deployments, Jobs, etc.)
	if spec, ok := m["spec"].(map[string]any); ok {
		cleanMetadata(spec, "template", level)

		// spec.jobTemplate.metadata and spec.jobTemplate.spec.template.metadata (CronJobs)
		if jobTemplate, ok := spec["jobTemplate"].(map[string]any); ok {
			cleanMetadata(jobTemplate, "metadata", level)
			if jtSpec, ok := jobTemplate["spec"].(map[string]any); ok {
				cleanMetadata(jtSpec, "template", level)
			}
		}
	}
}

// cleanMetadata removes server-managed fields from a metadata block.
// When parentKey is "metadata", parent[parentKey] is the metadata map directly.
// Otherwise, parent[parentKey] is a container (e.g. template) whose "metadata"
// child is cleaned.
func cleanMetadata(parent map[string]any, parentKey string, level ServerFieldStripping) {
	var metadata map[string]any
	if parentKey == "metadata" {
		md, ok := parent[parentKey].(map[string]any)
		if !ok {
			return
		}
		metadata = md
	} else {
		child, ok := parent[parentKey].(map[string]any)
		if !ok {
			return
		}
		md, ok := child["metadata"].(map[string]any)
		if !ok {
			return
		}
		metadata = md
	}

	removeNullCreationTimestamp(metadata)

	if level == StripServerFieldsFull {
		stripServerSetFields(metadata)
	}
}

// stripServerSetFields removes well-known server-set metadata fields:
// managedFields, resourceVersion, uid, generation, selfLink, and the
// kubectl.kubernetes.io/last-applied-configuration annotation.
func stripServerSetFields(metadata map[string]any) {
	delete(metadata, "managedFields")
	delete(metadata, "resourceVersion")
	delete(metadata, "uid")
	delete(metadata, "generation")
	delete(metadata, "selfLink")

	if annotations, ok := metadata["annotations"].(map[string]any); ok {
		delete(annotations, "kubectl.kubernetes.io/last-applied-configuration")
		if len(annotations) == 0 {
			delete(metadata, "annotations")
		}
	}
}

// removeNullCreationTimestamp deletes creationTimestamp if its value is nil.
func removeNullCreationTimestamp(metadata map[string]any) {
	if v, exists := metadata["creationTimestamp"]; exists && v == nil {
		delete(metadata, "creationTimestamp")
	}
}

// removeEmptyStatus deletes the top-level "status" key if it is nil or an empty map.
func removeEmptyStatus(m map[string]any) {
	v, exists := m["status"]
	if !exists {
		return
	}
	switch s := v.(type) {
	case nil:
		delete(m, "status")
	case map[string]any:
		if isDeepEmpty(s) {
			delete(m, "status")
		}
	}
}

// isDeepEmpty returns true if a map is empty or contains only zero-value primitives
// and empty maps recursively. After JSON round-trip, numbers are int64 or float64,
// booleans are bool, and strings are string — all checked against their zero values.
// A uint64 is an integer above the int64 range, never zero, and takes the default.
func isDeepEmpty(m map[string]any) bool {
	for _, v := range m {
		switch val := v.(type) {
		case map[string]any:
			if !isDeepEmpty(val) {
				return false
			}
		case int64:
			if val != 0 {
				return false
			}
		case float64:
			if val != 0 {
				return false
			}
		case string:
			if val != "" {
				return false
			}
		case bool:
			if val {
				return false
			}
		case []any:
			if len(val) > 0 {
				return false
			}
		case nil:
			// nil is empty
		default:
			return false
		}
	}
	return true
}

// PrintObjects prints objects using the specified output format and options
func PrintObjects(objects []*client.Object, format OutputFormat, options PrintOptions, w io.Writer) error {
	printer := NewResourcePrinter(PrintOptions{
		OutputFormat: format,
		NoHeaders:    options.NoHeaders,
		ShowLabels:   options.ShowLabels,
		ColumnLabels: options.ColumnLabels,
		SortBy:       options.SortBy,
	})
	return printer.Print(objects, w)
}

// PrintObjectsAsTable prints objects in table format using the simple table printer
func PrintObjectsAsTable(objects []*client.Object, wide, noHeaders bool, w io.Writer) error {
	printer := NewSimpleTablePrinter(wide, noHeaders)
	return printer.Print(objects, w)
}

// PrintObjectsAsYAML is a convenience function for YAML output
func PrintObjectsAsYAML(objects []*client.Object, w io.Writer) error {
	data, err := EncodeObjectsToYAML(objects)
	if err != nil {
		return err
	}
	_, err = w.Write(data)
	return err
}

// PrintObjectsAsJSON is a convenience function for JSON output
func PrintObjectsAsJSON(objects []*client.Object, w io.Writer) error {
	data, err := EncodeObjectsToJSON(objects)
	if err != nil {
		return err
	}
	_, err = w.Write(data)
	return err
}
