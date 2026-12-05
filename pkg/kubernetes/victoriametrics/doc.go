// Package victoriametrics exposes the generated constructors for the
// VictoriaMetrics operator's operator.victoriametrics.com/v1beta1 kinds: those
// that start pods (VMSingle, VMAgent, VMAlert, VMAlertmanager, VMAuth and
// VMCluster) and VMAlertmanagerConfig, the configuration a VMAlertmanager reads.
// Each constructor returns an object carrying identity only; the spec struct is
// the construction API.
//
// The types are kure's own copy of the operator's (v0.76.0), in the subpackage
// api/v1beta1, because the operator's API module would pull the whole
// VictoriaMetrics tree into a consumer's build. A test there holds the copy to
// the operator's CRDs.
//
//	vm := victoriametrics.CreateVMSingle("metrics", "monitoring")
//	vm.Spec.RetentionPeriod = "30d"
//	vm.Spec.Image = vmv1beta1.Image{Repository: "victoriametrics/victoria-metrics", Tag: "v1.131.0"}
//
// The package adds no Set* or Add* helper: every field is the caller's own
// assignment.
package victoriametrics
