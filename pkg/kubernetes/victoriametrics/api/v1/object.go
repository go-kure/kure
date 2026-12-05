package v1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
)

// GroupVersion is the API group and version of the kinds of this package.
const GroupVersion = "operator.victoriametrics.com/v1"

// VLSingle is the object of the operator's VLSingle kind: its identity, its
// metadata and the spec. The operator's own type carries a status too, which
// a caller never writes.
//
// The scope marker is the operator's own, as kure's generator reads it.
//
// +kubebuilder:resource:path=vlsingles,scope=Namespaced
type VLSingle struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`
	Spec              VLSingleSpec `json:"spec,omitempty"`
}

// DeepCopyObject implements runtime.Object with the structural copy of
// deepcopy.go: it keeps every field as it is and runs none of the decoders.
func (in *VLSingle) DeepCopyObject() runtime.Object {
	if c := in.DeepCopy(); c != nil {
		return c
	}
	return nil
}

// DeepCopySpec returns a copy of the spec that shares nothing with it.
func (in *VLSingleSpec) DeepCopySpec() *VLSingleSpec {
	return in.DeepCopy()
}

// VLAgent is the object of the operator's VLAgent kind, as VLSingle is.
//
// +kubebuilder:resource:path=vlagents,scope=Namespaced
type VLAgent struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`
	Spec              VLAgentSpec `json:"spec,omitempty"`
}

// DeepCopyObject implements runtime.Object, as VLSingle's does.
func (in *VLAgent) DeepCopyObject() runtime.Object {
	if c := in.DeepCopy(); c != nil {
		return c
	}
	return nil
}

// DeepCopySpec returns a copy of the spec that shares nothing with it.
func (in *VLAgentSpec) DeepCopySpec() *VLAgentSpec {
	return in.DeepCopy()
}

// VLCluster is the object of the operator's VLCluster kind, as VLSingle is. The
// operator's type carries no scope marker, so kure reads its scope from the CRD
// in crds.
type VLCluster struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`
	Spec              VLClusterSpec `json:"spec,omitempty"`
}

// DeepCopyObject implements runtime.Object, as VLSingle's does.
func (in *VLCluster) DeepCopyObject() runtime.Object {
	if c := in.DeepCopy(); c != nil {
		return c
	}
	return nil
}

// DeepCopySpec returns a copy of the spec that shares nothing with it.
func (in *VLClusterSpec) DeepCopySpec() *VLClusterSpec {
	return in.DeepCopy()
}

// VTSingle is the object of the operator's VTSingle kind, as VLSingle is.
//
// +kubebuilder:resource:path=vtsingles,scope=Namespaced
type VTSingle struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`
	Spec              VTSingleSpec `json:"spec,omitempty"`
}

// DeepCopyObject implements runtime.Object, as VLSingle's does.
func (in *VTSingle) DeepCopyObject() runtime.Object {
	if c := in.DeepCopy(); c != nil {
		return c
	}
	return nil
}

// DeepCopySpec returns a copy of the spec that shares nothing with it.
func (in *VTSingleSpec) DeepCopySpec() *VTSingleSpec {
	return in.DeepCopy()
}

// VTAgent is the object of the operator's VTAgent kind, as VLSingle is.
//
// +kubebuilder:resource:path=vtagents,scope=Namespaced
type VTAgent struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`
	Spec              VTAgentSpec `json:"spec,omitempty"`
}

// DeepCopyObject implements runtime.Object, as VLSingle's does.
func (in *VTAgent) DeepCopyObject() runtime.Object {
	if c := in.DeepCopy(); c != nil {
		return c
	}
	return nil
}

// DeepCopySpec returns a copy of the spec that shares nothing with it.
func (in *VTAgentSpec) DeepCopySpec() *VTAgentSpec {
	return in.DeepCopy()
}

// VTCluster is the object of the operator's VTCluster kind, as VLSingle is. The
// operator's type carries no scope marker, so kure reads its scope from the CRD
// in crds.
type VTCluster struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`
	Spec              VTClusterSpec `json:"spec,omitempty"`
}

// DeepCopyObject implements runtime.Object, as VLSingle's does.
func (in *VTCluster) DeepCopyObject() runtime.Object {
	if c := in.DeepCopy(); c != nil {
		return c
	}
	return nil
}

// DeepCopySpec returns a copy of the spec that shares nothing with it.
func (in *VTClusterSpec) DeepCopySpec() *VTClusterSpec {
	return in.DeepCopy()
}

// VMAnomaly is the object of the operator's VMAnomaly kind, as VLSingle is.
//
// +kubebuilder:resource:path=vmanomalies,scope=Namespaced
type VMAnomaly struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`
	Spec              VMAnomalySpec `json:"spec,omitempty"`
}

// DeepCopyObject implements runtime.Object, as VLSingle's does.
func (in *VMAnomaly) DeepCopyObject() runtime.Object {
	if c := in.DeepCopy(); c != nil {
		return c
	}
	return nil
}

// DeepCopySpec returns a copy of the spec that shares nothing with it.
func (in *VMAnomalySpec) DeepCopySpec() *VMAnomalySpec {
	return in.DeepCopy()
}

// VMEstimator is the object of the operator's VMEstimator kind, as VLSingle is.
//
// +kubebuilder:resource:path=vmestimators,scope=Namespaced
type VMEstimator struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`
	Spec              VMEstimatorSpec `json:"spec,omitempty"`
}

// DeepCopyObject implements runtime.Object, as VLSingle's does.
func (in *VMEstimator) DeepCopyObject() runtime.Object {
	if c := in.DeepCopy(); c != nil {
		return c
	}
	return nil
}

// DeepCopySpec returns a copy of the spec that shares nothing with it.
func (in *VMEstimatorSpec) DeepCopySpec() *VMEstimatorSpec {
	return in.DeepCopy()
}
