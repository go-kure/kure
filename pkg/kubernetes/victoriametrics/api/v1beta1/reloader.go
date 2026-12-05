package v1beta1

// The predicates below are the operator's at v0.76.0, on the spec instead of the
// object, so a caller can read a spec before any object exists.

// HasAnyRule reports whether the config holds an aggregation rule or names the
// config map that does: the operator's StreamAggrConfig.HasAnyRule at v0.76.0.
func (config *StreamAggrConfig) HasAnyRule() bool {
	return config != nil && (len(config.Rules) > 0 || config.RuleConfigMap != nil)
}

// hasAnyRelabellingConfigs is the operator's CommonRelabelParams.HasAnyRelabellingConfigs.
func (p *CommonRelabelParams) hasAnyRelabellingConfigs() bool {
	return p.RelabelConfig != nil || len(p.InlineRelabelConfig) > 0
}

// HasConfigReloader reports whether the operator starts a config-reloader
// container for the VMSingle: its VMSingle.HasConfigReloader at v0.76.0, which
// is true when ingestOnlyMode is false (absent reads as true), or any relabel
// rule, or any stream-aggregation rule is set. Where it is false the reloader's
// image is never pulled.
func (s *VMSingleSpec) HasConfigReloader() bool {
	ingestOnly := s.IngestOnlyMode == nil || *s.IngestOnlyMode
	return !ingestOnly || s.hasAnyRelabellingConfigs() || s.StreamAggrConfig.HasAnyRule()
}

// CreatesClusterRBAC reports whether the operator creates a ClusterRole and a
// ClusterRoleBinding for the VMSingle: it does where it owns the service
// account (serviceAccountName is empty, VMSingle.IsOwnsServiceAccount) and
// ingestOnlyMode is false (absent reads as true), and its own watch covers every
// namespace (factory/vmsingle/vmsingle.go and rbac.go). A spec cannot show the
// operator's watch, so the answer assumes the cluster-wide one.
func (s *VMSingleSpec) CreatesClusterRBAC() bool {
	ingestOnly := s.IngestOnlyMode == nil || *s.IngestOnlyMode
	return s.ServiceAccountName == "" && !ingestOnly
}

// HasRemoteWriteSecrets is the operator's VMAgent.HasRemoteWriteSecrets: any
// remote write names a Secret for a credential.
func (s *VMAgentSpec) HasRemoteWriteSecrets() bool {
	for _, rw := range s.RemoteWrite {
		if rw.BasicAuth != nil && len(rw.BasicAuth.Password.Name) > 0 {
			return true
		}
		if rw.BearerTokenSecret != nil && rw.BearerTokenSecret.Name != "" {
			return true
		}
		if rw.OAuth2 != nil && rw.OAuth2.ClientSecret != nil {
			return true
		}
		if rw.TLSConfig != nil && (rw.TLSConfig.CA.Secret != nil || rw.TLSConfig.Cert.Secret != nil || rw.TLSConfig.KeySecret != nil) {
			return true
		}
	}
	return false
}

// HasConfigReloader reports whether the operator starts a config-reloader
// container for the VMAgent: its VMAgent.HasConfigReloader at v0.76.0, which is
// true when ingestOnlyMode is false (absent reads as false), or any relabel rule
// (the agent's or a remote write's), any stream-aggregation rule (the same), or
// any remote-write Secret is set.
func (s *VMAgentSpec) HasConfigReloader() bool {
	ingestOnly := s.IngestOnlyMode != nil && *s.IngestOnlyMode
	if !ingestOnly || s.hasAnyRelabellingConfigs() || s.StreamAggrConfig.HasAnyRule() || s.HasRemoteWriteSecrets() {
		return true
	}
	for _, rw := range s.RemoteWrite {
		if rw.UrlRelabelConfig != nil || len(rw.InlineUrlRelabelConfig) > 0 || rw.StreamAggrConfig.HasAnyRule() {
			return true
		}
	}
	return false
}

// CreatesClusterRBAC reports whether the operator creates a ClusterRole and a
// ClusterRoleBinding for the VMAgent: it does where it owns the service account
// (serviceAccountName is empty) and ingestOnlyMode is false (absent reads as
// false) or a remote write names a Secret, and its own watch covers every
// namespace (factory/vmagent/vmagent.go and rbac.go). A spec cannot show the
// operator's watch, so the answer assumes the cluster-wide one.
func (s *VMAgentSpec) CreatesClusterRBAC() bool {
	ingestOnly := s.IngestOnlyMode != nil && *s.IngestOnlyMode
	return s.ServiceAccountName == "" && (!ingestOnly || s.HasRemoteWriteSecrets())
}

// HasConfigReloader reports whether the operator starts a config-reloader
// container for the VMAlert: its VMAlert.HasConfigReloader at v0.76.0, true
// where the VMAlert is managed, that is selectAllByDefault or a rule selector or
// a rule namespace selector is set (VMAlert.IsUnmanaged, whose other two cases,
// deletion and a parse error of the object's spec, a spec alone never shows).
func (s *VMAlertSpec) HasConfigReloader() bool {
	return s.SelectAllByDefault || s.RuleSelector != nil || s.RuleNamespaceSelector != nil
}

// HasConfigReloader reports whether the operator starts a config-reloader
// container for the VMAlertmanager: at v0.76.0 it always does
// (factory/vmalertmanager/statefulset.go appends one with no condition).
func (s *VMAlertmanagerSpec) HasConfigReloader() bool {
	return true
}

// HasConfigReloader reports whether the operator starts a config-reloader
// container for the VMAuth: it does where it writes the auth config itself, that
// is neither externalConfig.secretRef, configSecret nor externalConfig.localPath
// is set (factory/vmauth/vmauth.go at v0.76.0). configSecret counts because the
// operator turns it into externalConfig.secretRef before it builds the pod
// (factory/build/defaults.go), so its VMAuth.HasConfigReloader, read on a spec
// as written, would answer true there.
func (s *VMAuthSpec) HasConfigReloader() bool {
	return s.SecretRef == nil && s.ConfigSecret == "" && s.LocalPath == ""
}
