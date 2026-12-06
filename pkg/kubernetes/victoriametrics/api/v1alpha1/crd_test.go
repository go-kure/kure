package v1alpha1

import (
	"reflect"
	"slices"
	"testing"

	"github.com/go-kure/kure/internal/typecopytest"
	vmv1beta1 "github.com/go-kure/kure/pkg/kubernetes/victoriametrics/api/v1beta1"
)

// crdCopy states the package's copy: the operator release the types and the CRD
// files were taken from, the digest of its crd.yaml, and each kind the package
// carries. Each file in crds is one document of crd.yaml, split with yq.
var crdCopy = typecopytest.Copy{
	Release:          "v0.76.0",
	ReleaseCRDDigest: "9362fcf82df73584aa6d97651090be324475345e8e48495eedf810557f00af84",
	Wholes:           map[reflect.Type]string{reflect.TypeFor[vmv1beta1.StringOrArray](): "any"},
	Kinds: []typecopytest.Kind{
		{
			Kind: "VMDistributed", File: "vmdistributed.crd.yaml", Version: "v1alpha1",
			SHA256: "7e63b7fdcc1291550d9bf1831e83187731cb9c2639bba698da9a95c36856b25e",
			Spec:   reflect.TypeFor[VMDistributedSpec](),
			OpenInCRD: sortedPaths(vmAuthOpen, []string{
				"zoneCommon.remoteWrite", "zoneCommon.vmcluster.spec", "zoneCommon.vmsingle.spec",
				"zones[].remoteWrite", "zones[].vmcluster.spec", "zones[].vmsingle.spec",
			}, agentOpen("zoneCommon.vmagent.spec"), agentOpen("zones[].vmagent.spec")),
			Held: map[string]string{"vmauth.spec.vpa": vpaHeld},
		},
		{
			Kind: "VLDistributed", File: "vldistributed.crd.yaml", Version: "v1alpha1",
			SHA256: "6a9695634164099dfef3d88ffbeaee323d70ec77f243b74e176ee43a20638c4d",
			Spec:   reflect.TypeFor[VLDistributedSpec](),
			OpenInCRD: sortedPaths(vmAuthOpen, []string{
				"zoneCommon.remoteWrite", "zoneCommon.vlcluster.spec", "zoneCommon.vlsingle.spec",
				"zones[].remoteWrite", "zones[].vlcluster.spec", "zones[].vlsingle.spec",
			}, agentOpen("zoneCommon.vlagent.spec"), agentOpen("zones[].vlagent.spec")),
			Held: map[string]string{
				"vmauth.spec.vpa": vpaHeld, "zoneCommon.vlagent.spec.vpa": vpaHeld, "zones[].vlagent.spec.vpa": vpaHeld,
			},
		},
	},
}

const vpaHeld = "EmbeddedVPA is held as opaque JSON (the v1beta1 package's vpa.go)"

// vmAuthOpen are the nodes the CRD leaves open in an inline VMAuth spec,
// the spec itself included: the type goes below each.
var vmAuthOpen = []string{
	"vmauth.spec", "vmauth.spec.affinity", "vmauth.spec.containers[]", "vmauth.spec.dnsConfig",
	"vmauth.spec.extraEnvs[]", "vmauth.spec.initContainers[]", "vmauth.spec.livenessProbe",
	"vmauth.spec.readinessProbe", "vmauth.spec.securityContext", "vmauth.spec.serviceScrapeSpec",
	"vmauth.spec.serviceSpec.spec", "vmauth.spec.startupProbe", "vmauth.spec.topologySpreadConstraints[]",
	"vmauth.spec.unauthorizedAccessConfig", "vmauth.spec.volumes[]",
}

// sortedPaths joins lists of paths into a new sorted list.
func sortedPaths(lists ...[]string) []string {
	return slices.Sorted(slices.Values(slices.Concat(lists...)))
}

// agentOpen are the nodes the CRD leaves open in a zone agent's spec at path.
func agentOpen(path string) []string {
	out := []string{}
	for _, p := range []string{
		"affinity", "claimTemplates[].metadata", "containers[]", "dnsConfig", "extraEnvs[]", "initContainers[]",
		"livenessProbe", "readinessProbe", "securityContext", "startupProbe", "topologySpreadConstraints[]", "volumes[]",
	} {
		out = append(out, path+"."+p)
	}
	return out
}

// TestTypesMatchCRD holds each kind's spec type to its CRD, in both directions
// (typecopytest.CheckTypesMatchCRD says what is compared).
func TestTypesMatchCRD(t *testing.T) { typecopytest.CheckTypesMatchCRD(t, crdCopy) }

// TestCRDFilesArePinned holds each file in crds to the digest the table states.
func TestCRDFilesArePinned(t *testing.T) { typecopytest.CheckCRDFilesPinned(t, crdCopy) }
