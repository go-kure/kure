// Package typecopytest holds the checks of kure's copies of an operator's API
// types: each spec type against its CRD (CheckTypesMatchCRD), the CRD files
// against their pins (CheckCRDFilesPinned) and the deep copies
// (CheckDeepCopyListIsComplete, CheckDeepCopyEveryType). Only tests of the
// copying packages call it.
//
// The reading of a Go type follows the json tags of the copied types, not all
// that encoding/json accepts: a tag name with punctuation other than "-" and
// "_", or the ",string" option, is not read and shows as a difference.
package typecopytest

import (
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"unicode"

	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/intstr"
	"sigs.k8s.io/yaml"
)

// node is what the CRD or the types say of one path: its JSON kind, and whether
// the node is opaque (a value read as a whole: a quantity, a free-form object).
type node struct {
	kind string
	// open is set on a CRD node that preserves unknown fields: what the CRD
	// lists below it, if anything, need not be all there is.
	open bool
}

const anyKind = "any"

// kindsAgree is true when two readings of a path do not contradict each other.
// anyKind is a CRD node with no type, or a type read whole (apimachineryOpaque
// and the copy's Wholes); a bare interface field is not that, and agrees only
// with the former. An integer and a number differ: a copy that widens one to a
// float would take fractions the operator's type refuses.
func kindsAgree(a, b string) bool {
	if a == b || a == anyKind || b == anyKind {
		return true
	}
	intOrString := func(k string) bool { return k == "int-or-string" }
	switch {
	case intOrString(a):
		return b == "integer" || b == "string"
	case intOrString(b):
		return a == "integer" || a == "string"
	}
	return false
}

// crdNodes reads the paths under spec of the named version of a CRD document
// in the crds directory of the package under test.
func crdNodes(t *testing.T, file, version string) map[string]node {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("crds", file))
	if err != nil {
		t.Fatal(err)
	}
	var crd apiextensionsv1.CustomResourceDefinition
	if err := yaml.Unmarshal(data, &crd); err != nil {
		t.Fatalf("decode %s: %v", file, err)
	}
	for _, v := range crd.Spec.Versions {
		if v.Name != version || v.Schema == nil || v.Schema.OpenAPIV3Schema == nil {
			continue
		}
		spec, ok := v.Schema.OpenAPIV3Schema.Properties["spec"]
		if !ok {
			t.Fatalf("%s has no spec", file)
		}
		out := map[string]node{}
		var walk func(s apiextensionsv1.JSONSchemaProps, path string)
		walk = func(s apiextensionsv1.JSONSchemaProps, path string) {
			kind := s.Type
			if s.XIntOrString {
				kind = "int-or-string"
			}
			if kind == "" {
				kind = anyKind
			}
			// A node that preserves unknown fields passes whatever else is
			// written below it, and the CRD describes only what it lists. The
			// spec itself, the path "", is recorded only where it is open.
			open := s.XPreserveUnknownFields != nil && *s.XPreserveUnknownFields
			if path != "" || open {
				out[path] = node{kind: kind, open: open}
			}
			for name, p := range s.Properties {
				walk(p, join(path, name))
			}
			if s.Items != nil && s.Items.Schema != nil {
				walk(*s.Items.Schema, path+"[]")
			}
			if s.AdditionalProperties != nil && s.AdditionalProperties.Schema != nil {
				walk(*s.AdditionalProperties.Schema, path+"{}")
			}
		}
		walk(spec, "")
		return out
	}
	t.Fatalf("%s has no schema for %s", file, version)
	return nil
}

func join(path, name string) string {
	if path == "" {
		return name
	}
	return path + "." + name
}

// apimachineryOpaque are the Go types of Kubernetes a value of which is read as
// a whole, whatever their fields: the CRD gives them no properties.
var apimachineryOpaque = map[reflect.Type]string{
	reflect.TypeFor[resource.Quantity]():         "int-or-string",
	reflect.TypeFor[intstr.IntOrString]():        "int-or-string",
	reflect.TypeFor[metav1.Time]():               "string",
	reflect.TypeFor[metav1.MicroTime]():          "string",
	reflect.TypeFor[metav1.Duration]():           "string",
	reflect.TypeFor[apiextensionsv1.JSON]():      anyKind,
	reflect.TypeFor[metav1.FieldsV1]():           anyKind,
	reflect.TypeFor[metav1.ManagedFieldsEntry](): anyKind,
}

// typeNodes reads the json paths of a Go type the way encoding/json does: the
// name of a field is its tag, an embedded struct without a name is flattened,
// a field tagged "-" is not there. wholes names, with their JSON kind, the
// copying package's own types that are read as a whole.
func typeNodes(root reflect.Type, wholes map[reflect.Type]string) map[string]node {
	opaque := maps.Clone(apimachineryOpaque)
	maps.Copy(opaque, wholes)
	out := map[string]node{}
	var walk func(rt reflect.Type, path string, seen []reflect.Type)
	walk = func(rt reflect.Type, path string, seen []reflect.Type) {
		for rt.Kind() == reflect.Pointer {
			rt = rt.Elem()
		}
		kind, whole := opaque[rt]
		if !whole {
			kind = goKind(rt)
		}
		if path != "" {
			out[path] = node{kind: kind}
		}
		if whole || slices.Contains(seen, rt) {
			return
		}
		switch rt.Kind() {
		case reflect.Struct:
			seen = append(slices.Clone(seen), rt)
			for i := range rt.NumField() {
				f := rt.Field(i)
				name, inline, skip := jsonName(f)
				if skip {
					continue
				}
				if inline {
					walkInline(f.Type, path, seen, walk)
					continue
				}
				if !f.IsExported() {
					continue
				}
				walk(f.Type, join(path, name), seen)
			}
		case reflect.Slice, reflect.Array:
			// A []byte is one base64 string in JSON (goKind), so nothing lies below
			// it. A [N]byte is an array of numbers, and is walked like any array.
			if rt.Kind() == reflect.Slice && rt.Elem().Kind() == reflect.Uint8 {
				return
			}
			walk(rt.Elem(), path+"[]", seen)
		case reflect.Map:
			walk(rt.Elem(), path+"{}", seen)
		default:
			// A scalar or an interface has no paths below it.
		}
	}
	walk(root, "", nil)
	return out
}

// walkInline reads the fields of an embedded struct as the fields of its parent.
func walkInline(ft reflect.Type, path string, seen []reflect.Type, walk func(reflect.Type, string, []reflect.Type)) {
	for ft.Kind() == reflect.Pointer {
		ft = ft.Elem()
	}
	for i := range ft.NumField() {
		f := ft.Field(i)
		name, inline, skip := jsonName(f)
		if skip {
			continue
		}
		if inline {
			walkInline(f.Type, path, seen, walk)
			continue
		}
		if f.IsExported() {
			walk(f.Type, join(path, name), seen)
		}
	}
}

// jsonName is the json name of a field, whether it is flattened into its
// parent (an embedded struct whose tag gives no name) and whether encoding/json
// leaves it out, which only the whole tag "-" does: "-," names the field "-".
// A tag it cannot vouch for, a name with punctuation other than "-" and "_" or
// the ",string" option, yields a name no CRD lists, so it shows as a difference.
func jsonName(f reflect.StructField) (name string, inline, skip bool) {
	tag := f.Tag.Get("json")
	if tag == "-" {
		return "", false, true
	}
	name, options, _ := strings.Cut(tag, ",")
	odd := func(c rune) bool { return !unicode.IsLetter(c) && !unicode.IsDigit(c) && c != '_' && c != '-' }
	if strings.ContainsFunc(name, odd) || slices.Contains(strings.Split(options, ","), "string") {
		return "unreadable tag " + tag, false, false
	}
	if name == "" && f.Anonymous {
		t := f.Type
		for t.Kind() == reflect.Pointer {
			t = t.Elem()
		}
		if t.Kind() == reflect.Struct {
			return "", true, false
		}
	}
	if name == "" {
		name = f.Name
	}
	return name, false, false
}

func goKind(rt reflect.Type) string {
	switch rt.Kind() {
	case reflect.Struct, reflect.Map:
		return "object"
	case reflect.Slice, reflect.Array:
		// encoding/json writes a []byte as a base64 string and a [N]byte as an array.
		if rt.Kind() == reflect.Slice && rt.Elem().Kind() == reflect.Uint8 {
			return "string"
		}
		return "array"
	case reflect.String:
		return "string"
	case reflect.Bool:
		return "boolean"
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return "integer"
	case reflect.Float32, reflect.Float64:
		return "number"
	case reflect.Interface:
		return "interface"
	default:
		return "unknown " + rt.String()
	}
}
