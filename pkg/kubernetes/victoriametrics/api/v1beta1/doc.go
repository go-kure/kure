// Package v1beta1 holds the Go types of the VictoriaMetrics operator's
// operator.victoriametrics.com/v1beta1 kinds that kure registers in its scheme:
// VMSingle, VMAgent, VMAlert, VMAlertmanager, VMAuth and VMCluster, which start
// pods, and VMAlertmanagerConfig, the configuration a VMAlertmanager reads. They
// are copied from github.com/VictoriaMetrics/operator/api v0.76.0 (Apache-2.0,
// as this repository).
//
// kure does not import that module: it pulls the whole VictoriaMetrics tree
// into go.mod. What is copied is the closure of each kind's spec type: the
// types, their json tags and the UnmarshalJSON and MarshalJSON methods that
// change how a value reads. Doc comments, validation methods, defaulting, status
// and fields tagged `json:"-"` are left out. The types of Kubernetes and of the
// Gateway API are the ones kure already imports.
//
// What keeps the copy true to the operator is TestTypesMatchCRD: for each kind
// the json paths of these types and the property paths of the CRD in
// crds/, split from the release's crd.yaml and pinned by digest, must be
// the same set, with the same JSON kind at every path, apart from what the test
// states per kind (nodes the CRD leaves open, paths not compared). A field the
// operator adds, drops or retypes fails that test at a version bump.
//
// Four methods are not copied as they stand. RelabelConfig.UnmarshalJSON reads with
// a decoder that refuses unknown keys, where the operator's reads with
// json.Unmarshal and drops a misspelt one: encoding/json applies the strict
// decoder of the caller to no type that has its own UnmarshalJSON, so without this
// a typo in a relabel rule would build and lose the rule. The accepted keys are the
// same. StringOrArray.UnmarshalJSON returns on a null, which reads as absent,
// where the operator's takes the kind of the nil value it decoded and panics.
// BytesString.UnmarshalJSON returns on a null too, where the operator's reads it
// as the integer 0. BytesString.MarshalJSON writes null for an empty value, where
// the operator's returns no bytes, which encoding/json refuses, so a set pointer
// to "" broke the encoding of the whole object.
//
// One type is not copied: EmbeddedVPA is held as opaque JSON (vpa.go), because
// its fields are the VerticalPodAutoscaler API, which kure does not link.
//
// The deep copies are the operator's generated ones, trimmed to the copied types
// (deepcopy.go): a copy keeps every field as it is and runs no decoder.
// register.go adds the kinds to a scheme; the constructors are in the parent
// package, github.com/go-kure/kure/pkg/kubernetes/victoriametrics. The operator
// overrides a few values when it reconciles; the README lists them.
package v1beta1
