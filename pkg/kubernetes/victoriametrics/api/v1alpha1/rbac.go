package v1alpha1

import (
	vmv1beta1 "github.com/go-kure/kure/pkg/kubernetes/victoriametrics/api/v1beta1"
)

// CreatesClusterRBAC reports whether the operator may create a ClusterRole and
// a ClusterRoleBinding for an object the VMDistributed composes. The answer
// over-approximates: false means the operator creates none, true means it can.
//
// The operator builds one VMAgent and one database per zone, each from the
// zoneCommon settings with the zone's own merged over them
// (factory/vmdistributed/zone.go at v0.76.0, MergeSpecs), so a zone's value
// is read where set and the common one otherwise. Two parts can create cluster
// RBAC, read with the v1beta1 predicates:
//   - a zone's VMAgent, which the operator forces into ingestOnlyMode
//     (zone.go:159) and gives the remote write settings of every zone
//     (zone.go:164-177): it creates one where any remoteWrite, common or of
//     any zone, names a Secret and that agent's serviceAccountName is empty;
//   - a zone's VMSingle, under backendType VMSingle: where its effective
//     ingestOnlyMode is false and its effective serviceAccountName is empty.
//
// The composed VMAuth and VMCluster create none. As the v1beta1 predicates do,
// the answer assumes an operator that watches every namespace, which a spec
// cannot show.
func (s *VMDistributedSpec) CreatesClusterRBAC() bool {
	if s.remoteWriteNamesSecret() {
		for _, z := range s.Zones {
			if firstSet(z.VMAgent.Spec.ServiceAccountName, s.ZoneCommon.VMAgent.Spec.ServiceAccountName) == "" {
				return true
			}
		}
	}
	if s.BackendType != VMDistributedBackendTypeVMSingle {
		return false
	}
	common := singleSpec(s.ZoneCommon.VMSingle)
	for _, z := range s.Zones {
		zone := singleSpec(z.VMSingle)
		effective := vmv1beta1.VMSingleSpec{
			ServiceAccountName: firstSet(zone.ServiceAccountName, common.ServiceAccountName),
			IngestOnlyMode:     common.IngestOnlyMode,
		}
		if zone.IngestOnlyMode != nil {
			effective.IngestOnlyMode = zone.IngestOnlyMode
		}
		if effective.CreatesClusterRBAC() {
			return true
		}
	}
	return false
}

// remoteWriteNamesSecret reports whether the common or any zone's remoteWrite
// names a Secret, as the VMAgent predicate counts one.
func (s *VMDistributedSpec) remoteWriteNamesSecret() bool {
	all := []VMDistributedZoneRemoteWriteSpec{s.ZoneCommon.RemoteWrite}
	for _, z := range s.Zones {
		all = append(all, z.RemoteWrite)
	}
	agent := vmv1beta1.VMAgentSpec{}
	for _, rw := range all {
		agent.RemoteWrite = append(agent.RemoteWrite, vmv1beta1.VMAgentRemoteWriteSpec{
			BasicAuth:         rw.BasicAuth,
			BearerTokenSecret: rw.BearerTokenSecret,
			OAuth2:            rw.OAuth2,
			TLSConfig:         rw.TLSConfig,
		})
	}
	return agent.HasRemoteWriteSecrets()
}

// singleSpec is a zone's VMSingle spec, or an empty one where none is set.
func singleSpec(z *VMDistributedZoneSingle) vmv1beta1.VMSingleSpec {
	if z == nil || z.Spec == nil {
		return vmv1beta1.VMSingleSpec{}
	}
	return *z.Spec
}

// firstSet is the zone's value where it is set, else the common one, as the
// operator's merge reads a string.
func firstSet(zone, common string) string {
	if zone != "" {
		return zone
	}
	return common
}
