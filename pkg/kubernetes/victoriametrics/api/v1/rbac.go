package v1

// CreatesClusterRBAC reports whether the operator creates a ClusterRole and a
// ClusterRoleBinding for the VLAgent: it does where it owns the service account
// (serviceAccountName is empty) and k8sCollector.enabled is true
// (factory/vlagent/vlagent.go:101-113 at v0.76.0), and its own watch covers
// every namespace (factory/vlagent/rbac.go). A spec cannot show the operator's
// watch, so the answer assumes the cluster-wide one.
func (s *VLAgentSpec) CreatesClusterRBAC() bool {
	return s.ServiceAccountName == "" && s.K8sCollector.Enabled
}
