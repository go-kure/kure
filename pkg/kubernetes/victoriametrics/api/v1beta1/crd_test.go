package v1beta1

import (
	"reflect"
	"testing"

	"github.com/go-kure/kure/internal/typecopytest"
)

// crdCopy states the package's copy: the operator release the types and the CRD
// files were taken from, the digest of its crd.yaml, and each kind the package
// carries. Each file in crds is one document of crd.yaml, split with yq (see
// the README).
var crdCopy = typecopytest.Copy{
	Release:          "v0.76.0",
	ReleaseCRDDigest: "9362fcf82df73584aa6d97651090be324475345e8e48495eedf810557f00af84",
	Wholes:           map[reflect.Type]string{reflect.TypeFor[StringOrArray](): "any"},
	Kinds: []typecopytest.Kind{
		{
			Kind: "VMSingle", File: "vmsingles.crd.yaml", Version: "v1beta1",
			SHA256: "9a45a02b729dde8d6f3364233263d747a65ac623f6221f270d56d86691c53416",
			Spec:   reflect.TypeFor[VMSingleSpec](),
			OpenInCRD: []string{
				"affinity", "containers[]", "dnsConfig", "extraEnvs[]", "initContainers[]", "livenessProbe", "readinessProbe",
				"scrapeClasses[].oauth2.tls_config", "securityContext", "serviceScrapeSpec", "serviceSpec.spec", "startupProbe",
				"topologySpreadConstraints[]", "volumes[]",
			},
			Held: map[string]string{"vpa": "EmbeddedVPA is held as opaque JSON (vpa.go)"},
		},
		{
			Kind: "VMAgent", File: "vmagents.crd.yaml", Version: "v1beta1",
			SHA256: "1e12552f50b640b83f7927ccd3e9c12541349f3ddc2c6ab5f8611b086251d525",
			Spec:   reflect.TypeFor[VMAgentSpec](),
			OpenInCRD: []string{
				"affinity", "claimTemplates[].metadata", "containers[]", "dnsConfig", "extraEnvs[]", "initContainers[]",
				"livenessProbe", "readinessProbe", "remoteWrite[].oauth2.tls_config", "scrapeClasses[].oauth2.tls_config",
				"securityContext", "serviceScrapeSpec", "serviceSpec.spec", "startupProbe", "topologySpreadConstraints[]", "volumes[]",
			},
			Held: map[string]string{"vpa": "EmbeddedVPA is held as opaque JSON (vpa.go)"},
		},
		{
			Kind: "VMAlert", File: "vmalerts.crd.yaml", Version: "v1beta1",
			SHA256: "181f545536e33c2f850005f90439e5cc851a09c1fc6097bf1287e9f5c92dc4c2",
			Spec:   reflect.TypeFor[VMAlertSpec](),
			OpenInCRD: []string{
				"affinity", "containers[]", "datasource.oauth2", "datasource.tlsConfig", "dnsConfig", "extraEnvs[]",
				"initContainers[]", "livenessProbe", "notifier.oauth2", "notifier.tlsConfig", "notifiers[].oauth2",
				"notifiers[].tlsConfig", "readinessProbe", "remoteRead.oauth2", "remoteRead.tlsConfig", "remoteWrite.oauth2",
				"remoteWrite.tlsConfig", "securityContext", "serviceScrapeSpec", "serviceSpec.spec", "startupProbe",
				"topologySpreadConstraints[]", "volumes[]",
			},
			Held: map[string]string{"vpa": "EmbeddedVPA is held as opaque JSON (vpa.go)"},
		},
		{
			Kind: "VMAlertmanager", File: "vmalertmanagers.crd.yaml", Version: "v1beta1",
			SHA256: "8b4aa4a5647a48322abfd0fb85222f27fa293c0c71a5be634671ec4ff25e7624",
			Spec:   reflect.TypeFor[VMAlertmanagerSpec](),
			OpenInCRD: []string{
				"affinity", "claimTemplates[].metadata", "containers[]", "dnsConfig", "eventRecorder.webhookOutputs[].httpConfig.oauth2.tls_config",
				"extraEnvs[]", "initContainers[]", "livenessProbe", "readinessProbe", "securityContext", "serviceScrapeSpec",
				"serviceSpec.spec", "startupProbe", "topologySpreadConstraints[]", "volumes[]",
			},
			Held: map[string]string{"vpa": "EmbeddedVPA is held as opaque JSON (vpa.go)"},
		},
		{
			Kind: "VMAlertmanagerConfig", File: "vmalertmanagerconfigs.crd.yaml", Version: "v1beta1",
			SHA256: "d37c37907a7ffba8165c88eb88b1e3fbc99273e0483fcdac6748a1063973eba3",
			Spec:   reflect.TypeFor[VMAlertmanagerConfigSpec](),
			OpenInCRD: []string{
				"receivers[].discord_configs[].http_config.oauth2.tls_config", "receivers[].incidentio_configs[].http_config",
				"receivers[].jira_configs[].http_config", "receivers[].mattermost_configs[].http_config",
				"receivers[].msteams_configs[].http_config.oauth2.tls_config", "receivers[].msteamsv2_configs[].http_config",
				"receivers[].opsgenie_configs[].http_config", "receivers[].pagerduty_configs[].http_config",
				"receivers[].pushover_configs[].http_config", "receivers[].rocketchat_configs[].http_config",
				"receivers[].slack_configs[].http_config", "receivers[].sns_configs[].http_config.oauth2.tls_config",
				"receivers[].telegram_configs[].http_config", "receivers[].victorops_configs[].http_config.oauth2.tls_config",
				"receivers[].webex_configs[].http_config.oauth2.tls_config", "receivers[].webhook_configs[].http_config",
				"receivers[].wechat_configs[].http_config.oauth2.tls_config",
			},
		},
		{
			Kind: "VMAuth", File: "vmauths.crd.yaml", Version: "v1beta1",
			SHA256: "99eeba737cee36e61072cf9179efad24a55b8d430fbfba09712a0d99aeb078c1",
			Spec:   reflect.TypeFor[VMAuthSpec](),
			OpenInCRD: []string{
				"affinity", "containers[]", "dnsConfig", "extraEnvs[]", "initContainers[]", "livenessProbe", "readinessProbe",
				"securityContext", "serviceScrapeSpec", "serviceSpec.spec", "startupProbe", "topologySpreadConstraints[]",
				"unauthorizedAccessConfig", "volumes[]",
			},
			Unlisted: []string{
				"access_log", "default_url", "discover_backend_ips", "drop_src_path_prefix_parts", "dump_request_on_errors",
				"headers", "ip_filters", "load_balancing_policy", "max_concurrent_requests", "response_headers",
				"retry_status_codes", "tlsConfig",
			},
			Held: map[string]string{"vpa": "EmbeddedVPA is held as opaque JSON (vpa.go)"},
		},
		{
			Kind: "VMCluster", File: "vmclusters.crd.yaml", Version: "v1beta1",
			SHA256: "029a4ae870d765d9f8ae178995530df66b7e0c780b98592cfc7d3f8dd35f8b4f",
			Spec:   reflect.TypeFor[VMClusterSpec](),
			OpenInCRD: []string{
				"requestsLoadBalancer.spec", "vminsert.affinity", "vminsert.containers[]", "vminsert.dnsConfig",
				"vminsert.extraEnvs[]", "vminsert.hpa", "vminsert.initContainers[]", "vminsert.livenessProbe",
				"vminsert.readinessProbe", "vminsert.securityContext", "vminsert.serviceScrapeSpec", "vminsert.serviceSpec.spec",
				"vminsert.startupProbe", "vminsert.topologySpreadConstraints[]", "vminsert.volumes[]", "vmselect.affinity",
				"vmselect.containers[]", "vmselect.dnsConfig", "vmselect.extraEnvs[]", "vmselect.hpa",
				"vmselect.initContainers[]", "vmselect.livenessProbe", "vmselect.readinessProbe", "vmselect.securityContext",
				"vmselect.serviceScrapeSpec", "vmselect.serviceSpec.spec", "vmselect.startupProbe",
				"vmselect.topologySpreadConstraints[]", "vmselect.volumes[]", "vmstorage.affinity",
				"vmstorage.claimTemplates[]", "vmstorage.containers[]", "vmstorage.dnsConfig", "vmstorage.extraEnvs[]",
				"vmstorage.initContainers[]", "vmstorage.livenessProbe", "vmstorage.readinessProbe", "vmstorage.securityContext",
				"vmstorage.serviceScrapeSpec", "vmstorage.serviceSpec.spec", "vmstorage.startupProbe",
				"vmstorage.storage.volumeClaimTemplate", "vmstorage.topologySpreadConstraints[]", "vmstorage.volumes[]",
			},
			Held: map[string]string{
				"vminsert.vpa":  "EmbeddedVPA is held as opaque JSON (vpa.go)",
				"vmselect.vpa":  "EmbeddedVPA is held as opaque JSON (vpa.go)",
				"vmstorage.vpa": "EmbeddedVPA is held as opaque JSON (vpa.go)",
				// An upstream gap at v0.76.0: the item is a bare object, so the API
				// server drops whatever is set in a vmselect claim template. The
				// operator's type, and so this copy, still holds a whole claim.
				"vmselect.claimTemplates[]": "the CRD lists no property of the item and preserves none",
			},
		},
	},
}

// TestTypesMatchCRD holds each kind's spec type to its CRD, in both directions
// (typecopytest.CheckTypesMatchCRD says what is compared).
func TestTypesMatchCRD(t *testing.T) { typecopytest.CheckTypesMatchCRD(t, crdCopy) }

// TestCRDFilesArePinned holds each file in crds to the digest the table states.
func TestCRDFilesArePinned(t *testing.T) { typecopytest.CheckCRDFilesPinned(t, crdCopy) }
