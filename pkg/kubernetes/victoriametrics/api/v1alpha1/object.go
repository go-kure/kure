package v1alpha1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
)

// GroupVersion is the API group and version of the kinds of this package.
const GroupVersion = "operator.victoriametrics.com/v1alpha1"

// VMDistributed is the object of the operator's VMDistributed kind: its
// identity, its metadata and the spec. The operator's own type carries a
// status too, which a caller never writes.
//
// The scope marker is the operator's own, as kure's generator reads it.
//
// +kubebuilder:resource:path=vmdistributed,scope=Namespaced
type VMDistributed struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty,omitzero"`
	Spec              VMDistributedSpec `json:"spec"`
}

// DeepCopyObject implements runtime.Object with the structural copy of
// deepcopy.go: it keeps every field as it is and runs none of the decoders.
func (in *VMDistributed) DeepCopyObject() runtime.Object {
	if c := in.DeepCopy(); c != nil {
		return c
	}
	return nil
}

// DeepCopySpec returns a copy of the spec that shares nothing with it.
func (in *VMDistributedSpec) DeepCopySpec() *VMDistributedSpec {
	return in.DeepCopy()
}

// VLDistributed is the object of the operator's VLDistributed kind, as
// VMDistributed is.
//
// +kubebuilder:resource:path=vldistributed,scope=Namespaced
type VLDistributed struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty,omitzero"`
	Spec              VLDistributedSpec `json:"spec"`
}

// DeepCopyObject implements runtime.Object, as VMDistributed's does.
func (in *VLDistributed) DeepCopyObject() runtime.Object {
	if c := in.DeepCopy(); c != nil {
		return c
	}
	return nil
}

// DeepCopySpec returns a copy of the spec that shares nothing with it.
func (in *VLDistributedSpec) DeepCopySpec() *VLDistributedSpec {
	return in.DeepCopy()
}
