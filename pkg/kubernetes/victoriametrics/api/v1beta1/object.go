package v1beta1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
)

// GroupVersion is the API group and version of the kinds of this package.
const GroupVersion = "operator.victoriametrics.com/v1beta1"

// VMSingle is the object of the operator's VMSingle kind: its identity, its
// metadata and the spec. The operator's own type carries a status too, which
// a caller never writes.
//
// The scope marker is the operator's own, as kure's generator reads it.
//
// +kubebuilder:resource:path=vmsingles,scope=Namespaced
type VMSingle struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`
	Spec              VMSingleSpec `json:"spec,omitempty"`
}

// DeepCopyObject implements runtime.Object with the structural copy of
// deepcopy.go: it keeps every field as it is and runs none of the decoders.
func (in *VMSingle) DeepCopyObject() runtime.Object {
	if c := in.DeepCopy(); c != nil {
		return c
	}
	return nil
}

// DeepCopySpec returns a copy of the spec that shares nothing with it.
func (in *VMSingleSpec) DeepCopySpec() *VMSingleSpec {
	return in.DeepCopy()
}

// VMAgent is the object of the operator's VMAgent kind, as VMSingle is.
//
// +kubebuilder:resource:path=vmagents,scope=Namespaced
type VMAgent struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`
	Spec              VMAgentSpec `json:"spec,omitempty"`
}

// DeepCopyObject implements runtime.Object, as VMSingle's does.
func (in *VMAgent) DeepCopyObject() runtime.Object {
	if c := in.DeepCopy(); c != nil {
		return c
	}
	return nil
}

// DeepCopySpec returns a copy of the spec that shares nothing with it.
func (in *VMAgentSpec) DeepCopySpec() *VMAgentSpec {
	return in.DeepCopy()
}

// VMAlert is the object of the operator's VMAlert kind, as VMSingle is.
//
// +kubebuilder:resource:path=vmalerts,scope=Namespaced
type VMAlert struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`
	Spec              VMAlertSpec `json:"spec,omitempty"`
}

// DeepCopyObject implements runtime.Object, as VMSingle's does.
func (in *VMAlert) DeepCopyObject() runtime.Object {
	if c := in.DeepCopy(); c != nil {
		return c
	}
	return nil
}

// DeepCopySpec returns a copy of the spec that shares nothing with it.
func (in *VMAlertSpec) DeepCopySpec() *VMAlertSpec {
	return in.DeepCopy()
}

// VMAlertmanager is the object of the operator's VMAlertmanager kind, as
// VMSingle is.
//
// +kubebuilder:resource:path=vmalertmanagers,scope=Namespaced,shortName=vma,singular=vmalertmanager
type VMAlertmanager struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`
	Spec              VMAlertmanagerSpec `json:"spec,omitempty"`
}

// DeepCopyObject implements runtime.Object, as VMSingle's does.
func (in *VMAlertmanager) DeepCopyObject() runtime.Object {
	if c := in.DeepCopy(); c != nil {
		return c
	}
	return nil
}

// DeepCopySpec returns a copy of the spec that shares nothing with it.
func (in *VMAlertmanagerSpec) DeepCopySpec() *VMAlertmanagerSpec {
	return in.DeepCopy()
}

// VMAlertmanagerConfig is the object of the operator's VMAlertmanagerConfig
// kind, as VMSingle is. It starts no pod: it is configuration a VMAlertmanager
// reads. The operator's type carries no scope marker, so kure reads its scope
// from the CRD in crds.
type VMAlertmanagerConfig struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`
	Spec              VMAlertmanagerConfigSpec `json:"spec,omitempty"`
}

// DeepCopyObject implements runtime.Object, as VMSingle's does.
func (in *VMAlertmanagerConfig) DeepCopyObject() runtime.Object {
	if c := in.DeepCopy(); c != nil {
		return c
	}
	return nil
}

// DeepCopySpec returns a copy of the spec that shares nothing with it.
func (in *VMAlertmanagerConfigSpec) DeepCopySpec() *VMAlertmanagerConfigSpec {
	return in.DeepCopy()
}

// VMAuth is the object of the operator's VMAuth kind, as VMSingle is. The
// operator's type carries no scope marker, so kure reads its scope from the CRD
// in crds.
type VMAuth struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`
	Spec              VMAuthSpec `json:"spec,omitempty"`
}

// DeepCopyObject implements runtime.Object, as VMSingle's does.
func (in *VMAuth) DeepCopyObject() runtime.Object {
	if c := in.DeepCopy(); c != nil {
		return c
	}
	return nil
}

// DeepCopySpec returns a copy of the spec that shares nothing with it.
func (in *VMAuthSpec) DeepCopySpec() *VMAuthSpec {
	return in.DeepCopy()
}

// VMCluster is the object of the operator's VMCluster kind, as VMSingle is.
//
// +kubebuilder:resource:path=vmclusters,scope=Namespaced
type VMCluster struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`
	Spec              VMClusterSpec `json:"spec,omitempty"`
}

// DeepCopyObject implements runtime.Object, as VMSingle's does.
func (in *VMCluster) DeepCopyObject() runtime.Object {
	if c := in.DeepCopy(); c != nil {
		return c
	}
	return nil
}

// DeepCopySpec returns a copy of the spec that shares nothing with it.
func (in *VMClusterSpec) DeepCopySpec() *VMClusterSpec {
	return in.DeepCopy()
}
