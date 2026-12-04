package v1beta1

import apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"

// EmbeddedVPA is the operator's `vpa` section, held as the JSON it was written
// in: its fields are the VerticalPodAutoscaler API, which kure does not
// link. A VerticalPodAutoscaler changes the pods' resources after admission, so
// a caller that bounds cpu or memory has to read this section itself.
type EmbeddedVPA = apiextensionsv1.JSON
