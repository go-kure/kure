package v1

import (
	"reflect"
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
			Kind: "VLSingle", File: "vlsingles.crd.yaml", Version: "v1",
			SHA256: "93cda8983263292f0aadfbee844ecb4b66dfebb3c027eab3cf8277c416bbbb69",
			Spec:   reflect.TypeFor[VLSingleSpec](),
			OpenInCRD: []string{
				"affinity", "containers[]", "dnsConfig", "extraEnvs[]", "initContainers[]", "livenessProbe",
				"readinessProbe", "securityContext", "serviceScrapeSpec", "serviceSpec.spec", "startupProbe",
				"topologySpreadConstraints[]", "volumes[]",
			},
			Held: singleHeld,
		},
		{
			Kind: "VLAgent", File: "vlagents.crd.yaml", Version: "v1",
			SHA256: "14f44d6bc40a0797c34053cf9bf4e6362a2222ee1905d6b528547cf742e6e04b",
			Spec:   reflect.TypeFor[VLAgentSpec](),
			OpenInCRD: []string{
				"affinity", "claimTemplates[].metadata", "containers[]", "dnsConfig", "extraEnvs[]", "initContainers[]",
				"livenessProbe", "readinessProbe", "securityContext", "serviceScrapeSpec", "serviceSpec.spec",
				"startupProbe", "topologySpreadConstraints[]", "volumes[]",
			},
			Held: singleHeld,
		},
		{
			Kind: "VLCluster", File: "vlclusters.crd.yaml", Version: "v1",
			SHA256: "1b8ace899a1d351b9f083cfa49ea878f5fad32156570aac8d9944ce182135de3",
			Spec:   reflect.TypeFor[VLClusterSpec](),
			OpenInCRD: []string{
				"requestsLoadBalancer.spec", "vlinsert.affinity", "vlinsert.containers[]", "vlinsert.dnsConfig",
				"vlinsert.extraEnvs[]", "vlinsert.hpa", "vlinsert.initContainers[]", "vlinsert.livenessProbe",
				"vlinsert.readinessProbe", "vlinsert.securityContext", "vlinsert.serviceScrapeSpec",
				"vlinsert.serviceSpec.spec", "vlinsert.startupProbe", "vlinsert.topologySpreadConstraints[]",
				"vlinsert.volumes[]", "vlselect.affinity", "vlselect.containers[]", "vlselect.dnsConfig",
				"vlselect.extraEnvs[]", "vlselect.hpa", "vlselect.initContainers[]", "vlselect.livenessProbe",
				"vlselect.readinessProbe", "vlselect.securityContext", "vlselect.serviceScrapeSpec",
				"vlselect.serviceSpec.spec", "vlselect.startupProbe", "vlselect.topologySpreadConstraints[]",
				"vlselect.volumes[]", "vlstorage.affinity", "vlstorage.claimTemplates[]", "vlstorage.containers[]",
				"vlstorage.dnsConfig", "vlstorage.extraEnvs[]", "vlstorage.initContainers[]", "vlstorage.livenessProbe",
				"vlstorage.readinessProbe", "vlstorage.securityContext", "vlstorage.serviceScrapeSpec",
				"vlstorage.serviceSpec.spec", "vlstorage.startupProbe", "vlstorage.storage.volumeClaimTemplate",
				"vlstorage.topologySpreadConstraints[]", "vlstorage.volumes[]",
			},
			Held: clusterHeld("vlinsert", "vlselect", "vlstorage"),
		},
		{
			Kind: "VTSingle", File: "vtsingles.crd.yaml", Version: "v1",
			SHA256: "e273fdf78a24847a368379592ca1515a7bca6a630c614567d62b99bbcefc7b6b",
			Spec:   reflect.TypeFor[VTSingleSpec](),
			OpenInCRD: []string{
				"affinity", "containers[]", "dnsConfig", "extraEnvs[]", "initContainers[]", "livenessProbe",
				"readinessProbe", "securityContext", "serviceScrapeSpec", "serviceSpec.spec", "startupProbe",
				"topologySpreadConstraints[]", "volumes[]",
			},
			Held: singleHeld,
		},
		{
			Kind: "VTAgent", File: "vtagents.crd.yaml", Version: "v1",
			SHA256: "1fd57c2cd003749a0c2f434247c39a869dcd180ce5507f2d540c9f80021fbfc2",
			Spec:   reflect.TypeFor[VTAgentSpec](),
			OpenInCRD: []string{
				"affinity", "claimTemplates[].metadata", "containers[]", "dnsConfig", "extraEnvs[]", "initContainers[]",
				"livenessProbe", "readinessProbe", "securityContext", "serviceScrapeSpec.endpoints[].oauth2.tls_config",
				"serviceScrapeSpec.endpoints[].vm_scrape_params.proxy_client_config.oauth2.tls_config",
				"serviceScrapeSpec.endpoints[].vm_scrape_params.proxy_client_config.tls_config", "serviceSpec.spec",
				"startupProbe", "topologySpreadConstraints[]", "volumes[]",
			},
			Held: singleHeld,
		},
		{
			Kind: "VTCluster", File: "vtclusters.crd.yaml", Version: "v1",
			SHA256: "dac5ee3066a2d351014352eae6ce9e7580b8dd34428b7f4ad85ca12280ef053a",
			Spec:   reflect.TypeFor[VTClusterSpec](),
			OpenInCRD: []string{
				"insert.affinity", "insert.containers[]", "insert.dnsConfig", "insert.extraEnvs[]", "insert.hpa",
				"insert.initContainers[]", "insert.livenessProbe", "insert.readinessProbe", "insert.securityContext",
				"insert.serviceScrapeSpec", "insert.serviceSpec.spec", "insert.startupProbe",
				"insert.topologySpreadConstraints[]", "insert.volumes[]", "requestsLoadBalancer.spec", "select.affinity",
				"select.containers[]", "select.dnsConfig", "select.extraEnvs[]", "select.hpa", "select.initContainers[]",
				"select.livenessProbe", "select.readinessProbe", "select.securityContext", "select.serviceScrapeSpec",
				"select.serviceSpec.spec", "select.startupProbe", "select.topologySpreadConstraints[]", "select.volumes[]",
				"storage.affinity", "storage.claimTemplates[]", "storage.containers[]", "storage.dnsConfig",
				"storage.extraEnvs[]", "storage.initContainers[]", "storage.livenessProbe", "storage.readinessProbe",
				"storage.securityContext", "storage.serviceScrapeSpec", "storage.serviceSpec.spec", "storage.startupProbe",
				"storage.storage.volumeClaimTemplate", "storage.topologySpreadConstraints[]", "storage.volumes[]",
			},
			Held: clusterHeld("insert", "select", "storage"),
		},
		{
			Kind: "VMAnomaly", File: "vmanomalies.crd.yaml", Version: "v1",
			SHA256: "be61bbc393a6f97899215e95c77a9e50dce7e5401427bd477144dc8e771a06bc",
			Spec:   reflect.TypeFor[VMAnomalySpec](),
			OpenInCRD: []string{
				"affinity", "claimTemplates[].metadata", "containers[]", "dnsConfig", "extraEnvs[]", "initContainers[]",
				"livenessProbe", "readinessProbe", "securityContext", "serviceScrapeSpec", "startupProbe",
				"topologySpreadConstraints[]", "volumes[]",
			},
			Held: singleHeld,
		},
		{
			Kind: "VMEstimator", File: "vmestimators.crd.yaml", Version: "v1",
			SHA256: "16a125777398005961f60b0d96b033b7cb23979733c4db91776a7c8629e49c13",
			Spec:   reflect.TypeFor[VMEstimatorSpec](),
			OpenInCRD: []string{
				"select.affinity", "select.containers[]", "select.dnsConfig", "select.extraEnvs[]", "select.hpa",
				"select.initContainers[]", "select.livenessProbe", "select.readinessProbe", "select.securityContext",
				"select.serviceScrapeSpec", "select.serviceSpec.spec", "select.startupProbe",
				"select.topologySpreadConstraints[]", "select.volumes[]", "storage.affinity", "storage.containers[]",
				"storage.dnsConfig", "storage.extraEnvs[]", "storage.initContainers[]", "storage.livenessProbe",
				"storage.readinessProbe", "storage.securityContext", "storage.serviceScrapeSpec",
				"storage.serviceSpec.spec", "storage.startupProbe", "storage.topologySpreadConstraints[]",
				"storage.volumes[]",
			},
			Held: clusterHeld("select", "storage"),
		},
	},
}

const vpaHeld = "EmbeddedVPA is held as opaque JSON (the v1beta1 package's vpa.go)"

var singleHeld = map[string]string{"vpa": vpaHeld}

// clusterHeld is the held paths of a cluster kind: the vpa of each component.
func clusterHeld(components ...string) map[string]string {
	held := map[string]string{}
	for _, c := range components {
		held[c+".vpa"] = vpaHeld
	}
	return held
}

// TestTypesMatchCRD holds each kind's spec type to its CRD, in both directions
// (typecopytest.CheckTypesMatchCRD says what is compared).
func TestTypesMatchCRD(t *testing.T) { typecopytest.CheckTypesMatchCRD(t, crdCopy) }

// TestCRDFilesArePinned holds each file in crds to the digest the table states.
func TestCRDFilesArePinned(t *testing.T) { typecopytest.CheckCRDFilesPinned(t, crdCopy) }
