package v1beta1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

// SchemeGroupVersion is [GroupVersion] as a schema.GroupVersion.
var SchemeGroupVersion = schema.GroupVersion{Group: "operator.victoriametrics.com", Version: "v1beta1"}

var (
	// SchemeBuilder adds the kinds of this package to a scheme.
	SchemeBuilder = runtime.NewSchemeBuilder(addKnownTypes)
	// AddToScheme adds the kinds of this package to a scheme: VMSingle, VMAgent,
	// VMAlert, VMAlertmanager, VMAlertmanagerConfig, VMAuth and VMCluster. The
	// package holds no list types, so none is registered.
	AddToScheme = SchemeBuilder.AddToScheme
)

func addKnownTypes(s *runtime.Scheme) error {
	s.AddKnownTypes(SchemeGroupVersion, &VMSingle{}, &VMAgent{}, &VMAlert{},
		&VMAlertmanager{}, &VMAlertmanagerConfig{}, &VMAuth{}, &VMCluster{})
	metav1.AddToGroupVersion(s, SchemeGroupVersion)
	return nil
}
