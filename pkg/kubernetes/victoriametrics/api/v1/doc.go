// Package v1 holds the Go types of the VictoriaMetrics operator's
// operator.victoriametrics.com/v1 kinds that start pods and that kure registers
// in its scheme: VLSingle, VLAgent, VLCluster, VTSingle, VTAgent, VTCluster,
// VMAnomaly and VMEstimator.
// They are copied from github.com/VictoriaMetrics/operator/api v0.76.0
// (Apache-2.0, as this repository), as package v1beta1's are: the closure of
// each kind's spec type, with json tags and the one UnmarshalJSON method that
// changes how a value reads (FieldsListString's, as the operator ships it).
// What the operator's types take from its v1beta1 package, these take from
// kure's copy of it.
//
// TestTypesMatchCRD holds each spec type to its CRD in crds/, and
// TestDeepCopyEveryType the deep copies, the operator's generated ones trimmed
// to the copied types. register.go adds the kinds to a scheme; the
// constructors are in the parent package,
// github.com/go-kure/kure/pkg/kubernetes/victoriametrics. The operator
// overrides a few values when it reconciles; the README lists them.
package v1
