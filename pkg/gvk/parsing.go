package gvk

import (
	"bytes"
	stderrors "errors"
	"io"

	"go.yaml.in/yaml/v3"

	"github.com/go-kure/kure/pkg/errors"
)

// ParseOptions configures how GVK parsing behaves
type ParseOptions struct {
	// StrictGVK requires apiVersion and kind to be present
	StrictGVK bool
	// AllowUnknownTypes allows parsing of unregistered types
	AllowUnknownTypes bool
}

// DefaultParseOptions provides sensible defaults for parsing
var DefaultParseOptions = ParseOptions{
	StrictGVK:         true,
	AllowUnknownTypes: false,
}

// ParseSingle parses a single GVK-enabled type from YAML data. It reads the
// first document and ignores the rest; use ParseMultiple for several.
func ParseSingle[T any](data []byte, registry *Registry[T], options *ParseOptions) (*TypedWrapper[T], error) {
	_ = options // reserved for future use

	wrapper := NewTypedWrapper(registry)
	if err := yaml.Unmarshal(data, wrapper); err != nil {
		return nil, errors.Errorf("failed to unmarshal: %w", err)
	}

	return wrapper, nil
}

// ParseMultiple parses every document of YAML data, as ParseStream does.
func ParseMultiple[T any](data []byte, registry *Registry[T], options *ParseOptions) ([]*TypedWrapper[T], error) {
	return ParseStream(bytes.NewReader(data), registry, options)
}

// ParseStream parses a stream of YAML documents, as the YAML library reads
// them. It skips a document that is empty, holds only comments or is null. An
// error names the document, counted from 1 with the skipped ones included. The
// library reads ahead, so it can report a byte it cannot read, such as a
// control character, under an earlier document.
func ParseStream[T any](reader io.Reader, registry *Registry[T], options *ParseOptions) ([]*TypedWrapper[T], error) {
	_ = options // reserved for future use

	var wrappers []*TypedWrapper[T]
	decoder := yaml.NewDecoder(reader)

	for n := 1; ; n++ {
		var node yaml.Node
		if err := decoder.Decode(&node); err != nil {
			if stderrors.Is(err, io.EOF) {
				return wrappers, nil
			}
			return nil, errors.Errorf("failed to decode YAML document %d: %w", n, err)
		}
		// Skip an empty, comment-only or null document. The tag alone does not
		// make a null: "!!null text" is an error, which the decode below reports.
		root := node.Content[0]
		if root.Kind == yaml.ScalarNode && root.ShortTag() == "!!null" && root.Decode(new(any)) == nil {
			continue
		}

		wrapper := NewTypedWrapper(registry)
		if err := node.Decode(wrapper); err != nil {
			return nil, errors.Errorf("failed to unmarshal document %d: %w", n, err)
		}

		wrappers = append(wrappers, wrapper)
	}
}

// ValidateGVK validates that a GVK is properly formed
func ValidateGVK(gvk GVK) error {
	if gvk.Kind == "" {
		return errors.Errorf("kind is required")
	}
	if gvk.Version == "" {
		return errors.Errorf("version is required")
	}
	// Group can be empty for core types
	return nil
}
