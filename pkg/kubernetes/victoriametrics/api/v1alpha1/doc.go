// Package v1alpha1 holds the Go types of the VictoriaMetrics operator's
// operator.victoriametrics.com/v1alpha1 kinds that kure registers in its
// scheme: VMDistributed and VLDistributed, which compose other instances (per
// zone an agent and a cluster or single-node database, and a VMAuth unless
// vmauth.enabled is false). They
// are copied from github.com/VictoriaMetrics/operator/api v0.76.0 (Apache-2.0,
// as this repository), as packages v1beta1 and v1 are: the closure of each
// kind's spec type, with json tags. What the operator's types take from its
// v1beta1 and v1 packages, these take from kure's copies of them.
//
// TestTypesMatchCRD holds each spec type to its CRD in crds/, and
// TestDeepCopyEveryType the deep copies, the operator's generated ones trimmed
// to the copied types. register.go adds the kinds to a scheme; the
// constructors are in the parent package,
// github.com/go-kure/kure/pkg/kubernetes/victoriametrics. The operator
// overrides a few values when it reconciles; the README lists them.
package v1alpha1
