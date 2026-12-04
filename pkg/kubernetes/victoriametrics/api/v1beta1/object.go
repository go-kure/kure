package v1beta1

import (
	"encoding/json"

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

// DeepCopyObject implements runtime.Object, by the JSON the type encodes: the
// types are copied from the operator without its generated deep copies.
func (in *VMSingle) DeepCopyObject() runtime.Object {
	if in == nil {
		return nil
	}
	return deepCopyJSON(in, new(VMSingle))
}

// DeepCopySpec returns a copy of the spec that shares nothing with it.
func (in *VMSingleSpec) DeepCopySpec() *VMSingleSpec {
	if in == nil {
		return nil
	}
	return deepCopyJSON(in, new(VMSingleSpec))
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
	if in == nil {
		return nil
	}
	return deepCopyJSON(in, new(VMAgent))
}

// DeepCopySpec returns a copy of the spec that shares nothing with it.
func (in *VMAgentSpec) DeepCopySpec() *VMAgentSpec {
	if in == nil {
		return nil
	}
	return deepCopyJSON(in, new(VMAgentSpec))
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
	if in == nil {
		return nil
	}
	return deepCopyJSON(in, new(VMAlert))
}

// DeepCopySpec returns a copy of the spec that shares nothing with it.
func (in *VMAlertSpec) DeepCopySpec() *VMAlertSpec {
	if in == nil {
		return nil
	}
	return deepCopyJSON(in, new(VMAlertSpec))
}

// deepCopyJSON copies from into to through its JSON form and returns to. A
// value decoded from JSON encodes again, so an error here is a defect in a type.
func deepCopyJSON[T any](from, to *T) *T {
	raw, err := json.Marshal(from)
	if err != nil {
		panic("vmapi: encode " + err.Error())
	}
	if err := json.Unmarshal(raw, to); err != nil {
		panic("vmapi: decode " + err.Error())
	}
	return to
}
