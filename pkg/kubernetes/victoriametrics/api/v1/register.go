package v1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

// SchemeGroupVersion is [GroupVersion] as a schema.GroupVersion.
var SchemeGroupVersion = schema.GroupVersion{Group: "operator.victoriametrics.com", Version: "v1"}

var (
	// SchemeBuilder adds the kinds of this package to a scheme.
	SchemeBuilder = runtime.NewSchemeBuilder(addKnownTypes)
	// AddToScheme adds the kinds of this package to a scheme: VLSingle,
	// VLAgent, VLCluster, VTSingle, VTAgent, VTCluster, VMAnomaly and
	// VMEstimator. The package holds no list types, so none is registered.
	AddToScheme = SchemeBuilder.AddToScheme
)

func addKnownTypes(s *runtime.Scheme) error {
	s.AddKnownTypes(SchemeGroupVersion, &VLSingle{}, &VLAgent{}, &VLCluster{},
		&VTSingle{}, &VTAgent{}, &VTCluster{}, &VMAnomaly{}, &VMEstimator{})
	metav1.AddToGroupVersion(s, SchemeGroupVersion)
	return nil
}
