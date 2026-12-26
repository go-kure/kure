// Package io provides utilities for reading, writing and parsing YAML
// representations of Kubernetes resources. It acts as a thin wrapper
// around sigs.k8s.io/yaml and the Kubernetes runtime scheme from client-go.
//
// # YAML helpers
//
// Basic marshalling and unmarshalling is performed through the Marshal and
// Unmarshal functions which operate on the standard io.Reader and io.Writer
// interfaces. When persisting data to disk the SaveFile and LoadFile helpers
// wrap file creation and reading so callers need only provide the destination
// path and the object to encode or decode.
//
// For in-memory operations the Buffer type implements both io.Reader and
// io.Writer and exposes Marshal and Unmarshal methods. A Buffer can be reused
// for multiple round trips without allocating new byte slices:
//
//	buf := new(io.Buffer)
//	if err := buf.Marshal(obj); err != nil {
//	    log.Fatalf("marshal object: %v", err)
//	}
//	if err := buf.Unmarshal(&out); err != nil {
//	    log.Fatalf("unmarshal object: %v", err)
//	}
//
// # Parsing runtime objects
//
// Kubernetes manifests frequently contain multiple YAML documents separated by
// `---`. ParseFile reads such a manifest and decodes each document into a
// runtime.Object using the client-go scheme. Several additional API schemes
// from projects like FluxCD, cert-manager and MetalLB are registered so their
// custom resources can be parsed without further setup.
//
// Any decoding errors are aggregated in a ParseErrors value from
// github.com/go-kure/kure/pkg/errors, which implements the error interface.
// Successful objects are returned alongside the error so callers may continue
// processing valid resources while reporting individual failures.
//
//	objs, err := io.ParseFile("./manifests.yaml")
//	if err != nil {
//	    var pe *errors.ParseErrors // github.com/go-kure/kure/pkg/errors
//	    if stderrors.As(err, &pe) {
//	        for _, e := range pe.Errors {
//	            log.Printf("parse error: %v", e)
//	        }
//	    }
//	}
//
// A place where the stream itself cannot be read is one of those errors too.
// A YAML document that does not parse costs only itself: the documents after
// it are read. Where the decoder cannot go on, the parse ends there with one
// error for the place, beside the objects decoded before it; what follows is
// not read. A stream whose first character is "{" and whose first two
// documents are JSON objects, one after the other with no "---" line between
// them, is read as JSON only from there on, and the first thing in it that is
// not JSON is such a place: malformed JSON, or a "---" line. JSON documents
// with a "---" line between them are read one by one, as the documents of a
// YAML stream are: one that does not parse costs only itself.
//
// A registered kind is decoded into its upstream Go type, so that type's own
// UnmarshalJSON runs inside the parse. One that panics does not take the
// caller down: the document, or the list item, becomes one of those errors. It
// names the object and carries the panic's value, as in
//
//	the decoder panicked on Deployment "default/p": runtime error: invalid memory address or nil pointer dereference
//
// and the documents and items beside it are still returned. A panic whose
// value is an error keeps it in the chain; the stack trace is not kept.
//
// # Unstructured fallback
//
// By default the parser rejects objects whose GroupVersionKind is not
// registered in the kure scheme. [ParseYAMLWithOptions] and
// [ParseFileWithOptions] accept a [ParseOptions] value. When
// AllowUnstructured is true, unknown GVKs are decoded as
// *unstructured.Unstructured instead of returning an error, making it
// possible to process arbitrary Kubernetes YAML including CRDs that are
// not compiled into the binary:
//
//	opts := io.ParseOptions{AllowUnstructured: true}
//	objs, err := io.ParseYAMLWithOptions(data, opts)
//	for _, obj := range objs {
//	    if u, ok := obj.(*unstructured.Unstructured); ok {
//	        fmt.Println("unstructured:", u.GetKind(), u.GetName())
//	    }
//	}
//
// # List documents
//
// A list document is flattened into its items and is never returned itself: a
// typed list of a registered kind (DeploymentList), the v1 List, and with
// AllowUnstructured the list of an unregistered kind, which is a kind that
// ends in List and states items. Each item is decoded by itself; one that
// fails is an error naming its position, beside the items that decoded.
//
// A list is refused as a whole when its own metadata carries labels or
// annotations, which its items cannot keep, and when it is nested more than
// eight lists deep.
//
// A document has one reading. A top-level key that equals apiVersion or kind
// only after case folding (Kind, APIVersion) is refused on every document and
// every item of a list. One that equals items is refused on every list of a
// registered kind and, with AllowUnstructured, on every unregistered kind that
// ends in List. The error names the key. The package README states these rules
// in full.
//
// # Resource printing
//
// The io package includes comprehensive resource printing capabilities compatible
// with kubectl output formats. The ResourcePrinter provides unified formatting
// for YAML, JSON, table, wide, and name output modes:
//
//	printer := io.NewResourcePrinter(io.PrintOptions{
//		OutputFormat: io.OutputFormatTable,
//		NoHeaders:    false,
//		ShowLabels:   true,
//	})
//	err := printer.Print(resources, os.Stdout)
//
// Table output includes resource-specific column formatting for different
// Kubernetes kinds (Pod, Deployment, Service, ConfigMap) with appropriate
// status indicators, age formatting, and wide-mode additional details.
//
// For simple table printing, use the SimpleTablePrinter which provides
// kubectl-style table output without external dependencies:
//
//	printer := io.NewSimpleTablePrinter(wide, noHeaders)
//	printer.Print(resources, os.Stdout)
//
// Convenience functions are available for common operations:
//
//	io.PrintObjectsAsYAML(resources, os.Stdout)
//	io.PrintObjectsAsJSON(resources, os.Stdout)
//	io.PrintObjectsAsTable(resources, wide, noHeaders, os.Stdout)
//
// # Key order
//
// Every YAML writer of the package writes the keys of every map in byte order,
// at every depth, so the order of keys is the same on every call: file10
// comes before file2, and DBNAME before DB_HOST. With KubernetesFieldOrder the
// top level of an object takes the order described below instead. Where the
// written YAML is used inside a string (a ConfigMap entry, a values document,
// anything hashed into a name), a change of key order changes the content and
// not only the layout.
//
// # Deterministic field ordering
//
// [EncodeObjectsToYAMLWithOptions] accepts [EncodeOptions] to control YAML
// output. When KubernetesFieldOrder is true, top-level fields are emitted in
// the conventional order used by kubectl, Helm, and Kustomize:
// apiVersion, kind, metadata, spec, data, stringData, type, then remaining
// fields alphabetically, with status last.
//
// # Numbers
//
// [EncodeObjectsToYAML] and [EncodeObjectsToYAMLWithOptions] write an integer
// exactly when the object holds it as an integer: an integer field of a typed
// object, an int64 in an unstructured one. That holds in both field orders and
// up to the largest uint64.
//
// A float64 is not an integer to the encoders, also when its value is one. A
// float64 that holds an integer between -2^63 and 2^64, both excluded, is
// written with the digits of its JSON form, the shortest that read back as
// the same float64, in both field orders. Above 2^53 those are not always its
// exact expansion: the float64 2^62 is written 4611686018427388000, not
// 4611686018427387904. Hold a large integer as an integer to have it written
// exactly.
//
// Any other finite number, the float64 -2^63 among them, passes through a
// float64 and is written with that precision.
//
// # Server-set field stripping
//
// Resources exported from a cluster via `kubectl get -o yaml` include
// server-managed metadata fields (managedFields, resourceVersion, uid,
// generation, selfLink, and the kubectl.kubernetes.io/last-applied-configuration
// annotation) that should not appear in client-generated manifests.
//
// The [ServerFieldStripping] option on [EncodeOptions] controls which of these
// fields are removed during encoding:
//
//   - [StripServerFieldsFull] (default, zero value): removes all known
//     server-set fields, null creationTimestamp, and empty status.
//   - [StripServerFieldsBasic]: removes only null creationTimestamp and
//     empty status.
//   - [StripServerFieldsNone]: disables all stripping.
//
// Because the zero value of [ServerFieldStripping] is [StripServerFieldsFull],
// all existing callers of [EncodeObjectsToYAML] benefit from enhanced stripping
// without code changes.
//
// The package forms the foundation for the other packages within this
// repository but can be imported directly by any program that requires
// lightweight YAML handling, runtime object parsing, and kubectl-compatible
// resource printing.
package io
