package v1beta1

import apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"

// EmbeddedVPA is the operator's `vpa` section, held as the JSON it was written
// in: its fields are the VerticalPodAutoscaler API, which launcher does not
// link. The kinds that carry it refuse a value where the environment policy
// bounds cpu or memory, since a VerticalPodAutoscaler changes the pods'
// resources after admission and no bound would see that.
type EmbeddedVPA = apiextensionsv1.JSON
