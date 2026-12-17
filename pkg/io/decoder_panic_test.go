package io

import (
	"encoding/json"
	stderrors "errors"
	"os"
	"path/filepath"
	"reflect"
	goruntime "runtime"
	"strings"
	"sync"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/go-kure/kure/pkg/errors"
	"github.com/go-kure/kure/pkg/kubernetes"
)

// The tests here need a registered type whose UnmarshalJSON panics. Kure owns
// that trigger: a test of the recovery that leans on a bug of an upstream type
// stops proving anything the day upstream fixes the bug (a CiliumNetworkPolicy
// ICMP field without a type panicked until cilium v1.20.6). The types are
// registered in kubernetes.Scheme under a group of their own, which no other
// test names, and exist only in this package's test binary.
var tripwireGV = schema.GroupVersion{Group: "decoderpanic.kure.test", Version: "v1"}

// tripwire is a Kubernetes object whose UnmarshalJSON panics with a nil
// pointer dereference when its spec says trip.
type tripwire struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`
	Spec              tripwireSpec `json:"spec"`

	// next is never set: reading it is the panic.
	next *tripwire
}

type tripwireSpec struct {
	Trip bool `json:"trip,omitempty"`
}

func (w *tripwire) UnmarshalJSON(data []byte) error {
	// plain has no UnmarshalJSON, so decoding into it does not come back here.
	type plain tripwire
	if err := json.Unmarshal(data, (*plain)(w)); err != nil {
		return err
	}
	if w.Spec.Trip {
		w.Spec.Trip = w.next.Spec.Trip
	}
	return nil
}

func (w *tripwire) DeepCopyObject() runtime.Object { c := *w; return &c }

// tripwireList is the typed list of tripwires.
type tripwireList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []tripwire `json:"items"`
}

func (l *tripwireList) DeepCopyObject() runtime.Object { c := *l; return &c }

var registerTripwire = sync.OnceFunc(func() {
	kubernetes.Scheme.AddKnownTypeWithName(tripwireGV.WithKind("Tripwire"), &tripwire{})
	kubernetes.Scheme.AddKnownTypeWithName(tripwireGV.WithKind("TripwireList"), &tripwireList{})
})

var tripwireKind = tripwireGV.WithKind("Tripwire")

// tripwireDoc is a Tripwire that panics while it decodes when trip is true.
func tripwireDoc(name string, trip bool) string {
	spec := `{"trip":false}`
	if trip {
		spec = `{"trip":true}`
	}
	return `{"apiVersion":"decoderpanic.kure.test/v1","kind":"Tripwire","metadata":{"name":"` + name +
		`","namespace":"default"},"spec":` + spec + `}`
}

// tripwireItemWithoutKind is a tripped item that leaves apiVersion and kind
// out, as the items of an API server's list response do.
const tripwireItemWithoutKind = `{"metadata":{"name":"p","namespace":"default"},"spec":{"trip":true}}`

// tripwireListDoc is a typed list of the given items.
func tripwireListDoc(items ...string) string {
	return `{"apiVersion":"decoderpanic.kure.test/v1","kind":"TripwireList","items":[` + strings.Join(items, ",") + `]}`
}

// v1ListDoc is a v1 List of the given items.
func v1ListDoc(items ...string) string {
	return `{"apiVersion":"v1","kind":"List","items":[` + strings.Join(items, ",") + `]}`
}

func configMapDoc(name string) string {
	return `{"apiVersion":"v1","kind":"ConfigMap","metadata":{"name":"` + name + `"}}`
}

// parsers are the two ways into the parser: bytes, and a file.
var parsers = []struct {
	name  string
	parse func(t *testing.T, doc string, opts ParseOptions) ([]client.Object, error)
}{
	{"ParseYAML", func(_ *testing.T, doc string, opts ParseOptions) ([]client.Object, error) {
		return ParseYAMLWithOptions([]byte(doc), opts)
	}},
	{"ParseFile", func(t *testing.T, doc string, opts ParseOptions) ([]client.Object, error) {
		path := filepath.Join(t.TempDir(), "doc.yaml")
		if err := os.WriteFile(path, []byte(doc), 0o600); err != nil {
			t.Fatal(err)
		}
		return ParseFileWithOptions(path, opts)
	}},
}

// parseErrorsOf returns the errors a parse reported, each of which must be a
// parse error.
func parseErrorsOf(t *testing.T, err error) []error {
	t.Helper()
	var all *errors.ParseErrors
	if !stderrors.As(err, &all) {
		t.Fatalf("the error is %T, not the parser's ParseErrors: %v", err, err)
	}
	for _, e := range all.Errors {
		var pe *errors.ParseError
		if !stderrors.As(e, &pe) {
			t.Errorf("the error is %T, not a ParseError: %v", e, e)
		}
	}
	return all.Errors
}

// A registered type's UnmarshalJSON runs inside the scheme's deserializer. One
// that panics must come back as a parse error that names what was being
// decoded, in every position a document can have.
func TestParse_DecoderPanicIsAnError(t *testing.T) {
	registerTripwire()
	const object = `Tripwire "default/p"`
	for _, tc := range []struct {
		name string
		doc  string
		opts ParseOptions
		want []string // what the one error must contain
	}{
		{"a document", tripwireDoc("p", true), ParseOptions{}, []string{object}},
		{"a document, unstructured allowed", tripwireDoc("p", true), ParseOptions{AllowUnstructured: true}, []string{object}},
		{
			"an item of a v1 List",
			v1ListDoc(tripwireDoc("p", true)),
			ParseOptions{},
			[]string{object, "item 0 of List"},
		},
		{
			"an item of a typed list",
			tripwireListDoc(tripwireDoc("p", true)),
			ParseOptions{},
			[]string{object, "item 0 of TripwireList"},
		},
		{
			"an item of a typed list that leaves its kind out",
			tripwireListDoc(tripwireItemWithoutKind),
			ParseOptions{},
			[]string{object, "item 0 of TripwireList"},
		},
	} {
		for _, p := range parsers {
			t.Run(tc.name+", "+p.name, func(t *testing.T) {
				defer func() {
					if r := recover(); r != nil {
						t.Errorf("the parser panicked: %v", r)
					}
				}()
				objs, err := p.parse(t, tc.doc, tc.opts)
				if err == nil {
					t.Fatalf("a tripped decoder returned without an error: %d objects", len(objs))
				}
				if len(objs) != 0 {
					t.Errorf("%d objects returned beside the error", len(objs))
				}
				errs := parseErrorsOf(t, err)
				if len(errs) != 1 {
					t.Fatalf("%d errors, want 1: %v", len(errs), err)
				}
				for _, want := range append(tc.want, "the decoder panicked", "nil pointer dereference") {
					if !strings.Contains(errs[0].Error(), want) {
						t.Errorf("the error does not say %q: %v", want, errs[0])
					}
				}
			})
		}
	}
}

// The message is part of what a caller reads: the position of an item first,
// then the object, then the panic's own value.
func TestParse_DecoderPanicMessage(t *testing.T) {
	registerTripwire()
	const panicked = `the decoder panicked on Tripwire "default/p": ` +
		`runtime error: invalid memory address or nil pointer dereference`
	for _, tc := range []struct {
		name string
		doc  string
		opts ParseOptions
		want string
	}{
		{
			"a document",
			tripwireDoc("p", true),
			ParseOptions{},
			"parse error in Kubernetes object: failed to decode object: " + panicked,
		},
		{
			"a document, unstructured allowed",
			tripwireDoc("p", true),
			ParseOptions{AllowUnstructured: true},
			"parse error in Kubernetes object: failed to decode object: " + panicked,
		},
		{
			"an item of a v1 List",
			v1ListDoc(tripwireDoc("p", true)),
			ParseOptions{},
			"parse error in Kubernetes object: item 0 of List: " +
				"parse error in Kubernetes object: failed to decode object: " + panicked,
		},
		{
			"an item of a typed list",
			tripwireListDoc(tripwireDoc("p", true)),
			ParseOptions{},
			"parse error in Kubernetes object: item 0 of TripwireList: " + panicked,
		},
		{
			"an item of a typed list that leaves its kind out",
			tripwireListDoc(tripwireItemWithoutKind),
			ParseOptions{},
			"parse error in Kubernetes object: item 0 of TripwireList: " + panicked,
		},
	} {
		for _, p := range parsers {
			t.Run(tc.name+", "+p.name, func(t *testing.T) {
				_, err := p.parse(t, tc.doc, tc.opts)
				if err == nil || err.Error() != tc.want {
					t.Errorf("got  %v\nwant %s", err, tc.want)
				}
				var runtimeErr goruntime.Error
				if !stderrors.As(err, &runtimeErr) {
					t.Errorf("the panic's own error is not in the chain of %v", err)
				}
			})
		}
	}
}

// A panic's value need not be an error, and the object it happened on need not
// state everything an error would name it by.
func TestDecoderPanic(t *testing.T) {
	deployment := schema.GroupVersionKind{Group: "apps", Version: "v1", Kind: "Deployment"}
	sentinel := stderrors.New("boom")
	for _, tc := range []struct {
		name  string
		value any
		raw   string
		kind  *schema.GroupVersionKind
		want  string
	}{
		{"an error value", sentinel, `{"kind":"Pod","metadata":{"name":"web","namespace":"default"}}`, nil,
			`the decoder panicked on Pod "default/web": boom`},
		{"a value that is not an error", "out of range", `{"kind":"Pod","metadata":{"name":"web"}}`, nil,
			`the decoder panicked on Pod "web": out of range`},
		{"no name", 42, `{"kind":"Pod","metadata":{}}`, nil,
			`the decoder panicked on Pod: 42`},
		{"no kind, the list's stands in", "x", `{"metadata":{"name":"web"}}`, &deployment,
			`the decoder panicked on Deployment "web": x`},
		{"a stated kind wins over the list's", "x", `{"kind":"Pod","metadata":{"name":"web"}}`, &deployment,
			`the decoder panicked on Pod "web": x`},
		{"no kind at all", "x", `{"metadata":{"name":"web"}}`, nil,
			`the decoder panicked on the object "web": x`},
		{"a key that differs in case only is not read", "x", `{"Kind":"Pod","metadata":{"Name":"web"}}`, nil,
			`the decoder panicked on the object: x`},
		{"values of another type are left out", "x", `{"kind":7,"metadata":{"name":["web"],"namespace":{}}}`, nil,
			`the decoder panicked on the object: x`},
		{"metadata that is no object", "x", `{"kind":"Pod","metadata":"web"}`, nil,
			`the decoder panicked on Pod: x`},
		{"not an object", "x", `[1,2]`, nil,
			`the decoder panicked on the object: x`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := decoderPanic(tc.value, []byte(tc.raw), tc.kind)
			if err.Error() != tc.want {
				t.Errorf("got  %v\nwant %s", err, tc.want)
			}
			if valueErr, isErr := tc.value.(error); isErr && !stderrors.Is(err, valueErr) {
				t.Errorf("the panic's error is not in the chain of %v", err)
			}
		})
	}
}

// After a recovered panic the decoder returns the error alone: no object and no
// kind a caller could go on with. A decode that does not panic returns what the
// deserializer returned.
func TestDecodeRegistered_PanicReturnsTheErrorAlone(t *testing.T) {
	// A parse registers the schemes before it decodes; this test decodes
	// without a parse.
	if err := kubernetes.RegisterSchemes(); err != nil {
		t.Fatal(err)
	}
	registerTripwire()
	for _, tc := range []struct {
		name string
		kind *schema.GroupVersionKind
	}{
		{"a document", nil},
		{"a typed-list item", &tripwireKind},
	} {
		t.Run(tc.name, func(t *testing.T) {
			obj, actual, err := decodeRegistered([]byte(tripwireDoc("p", true)), tc.kind)
			if err == nil || !strings.Contains(err.Error(), "the decoder panicked") {
				t.Fatalf("want the panic as an error, got %v", err)
			}
			if obj != nil {
				t.Errorf("an object is returned beside the error: %T", obj)
			}
			if actual != nil {
				t.Errorf("a kind is returned beside the error: %v", actual)
			}

			calm := []byte(tripwireDoc("p", false))
			wantObj, wantKind, err := kubernetes.Codecs.UniversalDeserializer().Decode(calm, tc.kind, nil)
			if err != nil {
				t.Fatal(err)
			}
			if wantKind == nil || *wantKind != tripwireKind || wantObj.(client.Object).GetName() != "p" {
				t.Fatalf("the deserializer returned %T and %v, not the tripwire", wantObj, wantKind)
			}
			obj, actual, err = decodeRegistered(calm, tc.kind)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(obj, wantObj) || !reflect.DeepEqual(actual, wantKind) {
				t.Errorf("got  %#v and %v\nwant %#v and %v, what the deserializer returns", obj, actual, wantObj, wantKind)
			}
		})
	}
}

// The panic of one document or item costs only that one: what stands beside it
// is still returned, and the same kind decodes when it does not trip.
func TestParse_DecoderPanicLeavesTheRest(t *testing.T) {
	registerTripwire()
	for _, p := range parsers {
		t.Run("documents of a stream, "+p.name, func(t *testing.T) {
			doc := configMapDoc("before") + "\n---\n" + tripwireDoc("p", true) + "\n---\n" + configMapDoc("after") + "\n"
			objs, err := p.parse(t, doc, ParseOptions{})
			if errs := parseErrorsOf(t, err); len(errs) != 1 || !strings.Contains(errs[0].Error(), "the decoder panicked") {
				t.Errorf("want the one panic reported, got %v", err)
			}
			if len(objs) != 2 || objs[0].GetName() != "before" || objs[1].GetName() != "after" {
				t.Errorf("want the documents before and after, got %d objects", len(objs))
			}
		})

		t.Run("items of a list, "+p.name, func(t *testing.T) {
			doc := v1ListDoc(configMapDoc("before"), tripwireDoc("p", true), configMapDoc("after"))
			objs, err := p.parse(t, doc, ParseOptions{})
			errs := parseErrorsOf(t, err)
			if len(errs) != 1 || !strings.Contains(errs[0].Error(), "item 1 of List") || !strings.Contains(errs[0].Error(), "the decoder panicked") {
				t.Errorf("want the one panic reported for item 1, got %v", err)
			}
			if len(objs) != 2 || objs[0].GetName() != "before" || objs[1].GetName() != "after" {
				t.Errorf("want the items before and after, got %d objects", len(objs))
			}
		})

		t.Run("items of a typed list, "+p.name, func(t *testing.T) {
			doc := tripwireListDoc(tripwireDoc("before", false), tripwireDoc("p", true), tripwireDoc("after", false))
			objs, err := p.parse(t, doc, ParseOptions{})
			errs := parseErrorsOf(t, err)
			if len(errs) != 1 || !strings.Contains(errs[0].Error(), "item 1 of TripwireList") || !strings.Contains(errs[0].Error(), "the decoder panicked") {
				t.Errorf("want the one panic reported for item 1, got %v", err)
			}
			if len(objs) != 2 || objs[0].GetName() != "before" || objs[1].GetName() != "after" {
				t.Errorf("want the items before and after, got %d objects", len(objs))
			}
		})

		t.Run("the same kind that does not trip, "+p.name, func(t *testing.T) {
			objs, err := p.parse(t, tripwireDoc("p", false), ParseOptions{})
			if err != nil {
				t.Fatal(err)
			}
			if len(objs) != 1 || objs[0].GetName() != "p" {
				t.Errorf("want the tripwire, got %d objects", len(objs))
			}
		})
	}
}
