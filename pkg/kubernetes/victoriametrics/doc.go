// Package victoriametrics exposes the generated constructors for the
// VictoriaMetrics operator's operator.victoriametrics.com/v1beta1 kinds: those
// that start pods (VMSingle, VMAgent, VMAlert, VMAlertmanager, VMAuth and
// VMCluster) and VMAlertmanagerConfig, the configuration a VMAlertmanager reads;
// and for its operator.victoriametrics.com/v1 kinds that start pods (VLSingle,
// VLAgent, VLCluster, VTSingle, VTAgent, VTCluster, VMAnomaly and VMEstimator);
// and for its operator.victoriametrics.com/v1alpha1 kinds VMDistributed and
// VLDistributed, which compose those instances across zones. Each constructor
// returns an object carrying identity only; the spec struct is the construction
// API.
//
// The types are kure's own copy of the operator's (v0.76.0), in the subpackages
// api/v1beta1, api/v1 and api/v1alpha1, because the operator's API module would pull the whole
// VictoriaMetrics tree into a consumer's build. A test in each holds the copy to
// the operator's CRDs.
//
//	vm := victoriametrics.CreateVMSingle("metrics", "monitoring")
//	vm.Spec.RetentionPeriod = "30d"
//	vm.Spec.Image = vmv1beta1.Image{Repository: "victoriametrics/victoria-metrics", Tag: "v1.131.0"}
//
// The package adds no Set* or Add* helper: every field is the caller's own
// assignment.
package victoriametrics
