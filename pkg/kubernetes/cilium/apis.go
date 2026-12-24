package cilium

import (
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/go-kure/kure/pkg/errors"
)

// ServedAPIs returns the APIs that a Cilium installation acts on as input a
// person writes: its own kinds, and the NetworkPolicy, Ingress, Gateway API and
// Multi-Cluster Services kinds it implements. Each entry is group/version/Kind,
// and the list is sorted.
//
// An API is served when an object of it that a person writes takes effect. That
// Cilium only reads the object, writes its status or copies what it references
// does not count.
//
// config is the data of the rendered cilium-config ConfigMap, read as Cilium
// reads it: values are trimmed and keys match in any case. An absent key is
// Cilium's default, so nil answers for a default installation, and a key kure
// does not read is ignored. A boolean key that kure reads and that holds
// something else, or a cluster-id that is no unsigned 32-bit number, is an
// error from both functions, whether or not the list depends on it.
//
// The answer is for the Cilium version in kure's go.mod. It does not say that
// Cilium starts with this configuration, or that the cluster has the CRDs Cilium
// does not create.
func ServedAPIs(config map[string]string) ([]string, error) {
	return listAPIs(config, func(s settings, a ciliumAPI) bool {
		return a.served != nil && a.served(s)
	})
}

// InstalledAPIs returns the APIs whose CustomResourceDefinition a Cilium
// installation creates, those holding Cilium's own state included. Entries,
// input and errors are those of [ServedAPIs].
func InstalledAPIs(config map[string]string) ([]string, error) {
	return listAPIs(config, func(s settings, a ciliumAPI) bool {
		return !s.skipCRDs && a.installed != nil && a.installed(s)
	})
}

func listAPIs(config map[string]string, listed func(settings, ciliumAPI) bool) ([]string, error) {
	s, err := readSettings(config)
	if err != nil {
		return nil, err
	}
	var apis []string
	for _, a := range ciliumAPIs {
		if !listed(s, a) {
			continue
		}
		for _, groupVersion := range a.groupVersions {
			apis = append(apis, groupVersion+"/"+a.kind)
		}
	}
	slices.Sort(apis)
	return apis, nil
}

// settings are the keys of cilium-config that decide the two lists, after the
// corrections Cilium makes to them.
type settings struct {
	skipCRDs bool
	enforced bool // policy enforcement is not "never"

	k8sPolicy, clusterPolicy, namespacedPolicy, clusterwidePolicy bool
	endpointCRD, endpointSlice, nodeCRD                           bool
	egressGateway, localRedirect, bgp, datapathPlugins            bool
	envoyConfig, l7Proxy, lbIPAM, l2Announcements, multiPool      bool
	gatewayAPI, ingress, kubeProxyReplacement                     bool
	mcsAPI, mcsInstallCRDs, clusterIDSet                          bool
}

// readSettings reads config with the defaults of the Cilium operator and agent.
func readSettings(data map[string]string) (settings, error) {
	// Cilium trims each value and matches keys in any case (pkg/option/config.go,
	// ReadDirConfig and MergeConfig). Of two spellings of one key it reads the one
	// with upper-case letters, so the keys are applied backwards: the lower-case
	// spelling sorts last and is overwritten. Between two that both hold upper
	// case Cilium picks at random, and this order always picks the same one.
	config := make(map[string]string, len(data))
	for _, key := range slices.Backward(slices.Sorted(maps.Keys(data))) {
		config[strings.ToLower(key)] = strings.TrimSpace(data[key])
	}

	var first error
	flag := func(key string, unset bool) bool {
		value, ok := config[key]
		if !ok {
			return unset
		}
		b, err := strconv.ParseBool(value)
		if err != nil && first == nil {
			// The value is left out: it is whatever the caller's file holds.
			first = errors.Errorf("cilium-config: %s is not a boolean", key)
		}
		return b
	}

	s := settings{
		skipCRDs:             flag("skip-crd-creation", false),
		enforced:             !strings.EqualFold(config["enable-policy"], "never"),
		k8sPolicy:            flag("enable-k8s-networkpolicy", true),
		clusterPolicy:        flag("enable-k8s-cluster-network-policy", false),
		namespacedPolicy:     flag("enable-cilium-network-policy", true),
		clusterwidePolicy:    flag("enable-cilium-clusterwide-network-policy", true),
		endpointCRD:          !flag("disable-endpoint-crd", false),
		endpointSlice:        flag("enable-cilium-endpoint-slice", false),
		nodeCRD:              flag("enable-ciliumnode-crd", true),
		egressGateway:        flag("enable-egress-gateway", false),
		localRedirect:        flag("enable-local-redirect-policy", false),
		bgp:                  flag("enable-bgp-control-plane", false),
		datapathPlugins:      flag("enable-datapath-plugins", false),
		envoyConfig:          flag("enable-envoy-config", false),
		l7Proxy:              flag("enable-l7-proxy", true),
		lbIPAM:               flag("enable-lb-ipam", true),
		l2Announcements:      flag("enable-l2-announcements", false),
		multiPool:            config["ipam"] == "multi-pool",
		gatewayAPI:           flag("enable-gateway-api", false),
		ingress:              flag("enable-ingress-controller", false),
		kubeProxyReplacement: flag("kube-proxy-replacement", false),
		mcsAPI:               flag("clustermesh-enable-mcs-api", false),
		mcsInstallCRDs:       flag("clustermesh-mcs-api-install-crds", true),
	}
	// The cluster ID is read as Cilium's uint32 flag reads it; absent is 0.
	if value, ok := config["cluster-id"]; ok {
		id, err := strconv.ParseUint(value, 0, 32)
		if err != nil && first == nil {
			first = errors.New("cilium-config: cluster-id is not an unsigned 32-bit number")
		}
		s.clusterIDSet = id != 0
	}
	if first != nil {
		return settings{}, first
	}

	// Without a kvstore, identities are CRDs, and the CiliumEndpoint CRD stays
	// while any policy system is on (pkg/option/config.go, Populate).
	noKVStore := config["kvstore"] == ""
	policyOn := s.enforced || s.k8sPolicy || s.clusterPolicy || s.namespacedPolicy || s.clusterwidePolicy
	if noKVStore && policyOn && !s.endpointSlice {
		s.endpointCRD = true
	}
	// Only a delegated IPAM plugin with CRD identities goes without CiliumNode
	// (pkg/option/config.go, PopulateEnableCiliumNodeCRD).
	identityCRD := noKVStore || config["identity-allocation-mode"] == "crd"
	if !strings.EqualFold(config["ipam"], "delegated-plugin") || !identityCRD {
		s.nodeCRD = true
	}
	return s, nil
}

// condition says whether a configuration turns something on.
type condition func(settings) bool

// ciliumAPI is one row of the table: a kind, when Cilium creates its CRD and
// when Cilium acts on it as a person's input. A nil installed means Cilium
// creates no CRD for it, a nil served that the objects are Cilium's own state.
type ciliumAPI struct {
	kind              string
	groupVersions     []string
	installed, served condition
}

var (
	ciliumV2       = []string{"cilium.io/v2"}
	ciliumV2alpha1 = []string{"cilium.io/v2alpha1"}
	ciliumBoth     = []string{"cilium.io/v2", "cilium.io/v2alpha1"}
	networkingV1   = []string{"networking.k8s.io/v1"}
	gatewayV1      = []string{"gateway.networking.k8s.io/v1"}
	mcsVersions    = []string{"multicluster.x-k8s.io/v1alpha1", "multicluster.x-k8s.io/v1beta1"}
)

func always(settings) bool                { return true }
func endpointCRD(s settings) bool         { return s.endpointCRD }
func endpointSlice(s settings) bool       { return s.endpointSlice }
func nodeCRD(s settings) bool             { return s.nodeCRD }
func multiPool(s settings) bool           { return s.multiPool }
func namespacedCRD(s settings) bool       { return s.namespacedPolicy }
func namespacedEnforced(s settings) bool  { return s.namespacedPolicy && s.enforced }
func clusterwideCRD(s settings) bool      { return s.clusterwidePolicy }
func clusterwideEnforced(s settings) bool { return s.clusterwidePolicy && s.enforced }
func cidrGroupCRD(s settings) bool        { return s.namespacedPolicy || s.clusterwidePolicy }
func cidrGroupEnforced(s settings) bool   { return cidrGroupCRD(s) && s.enforced }
func k8sEnforced(s settings) bool         { return s.k8sPolicy && s.enforced }
func clusterEnforced(s settings) bool     { return s.clusterPolicy && s.enforced }
func egressGateway(s settings) bool       { return s.egressGateway }
func localRedirect(s settings) bool       { return s.localRedirect }
func bgp(s settings) bool                 { return s.bgp }
func datapathPlugins(s settings) bool     { return s.datapathPlugins }
func envoyCRD(s settings) bool            { return s.envoyConfig }
func envoy(s settings) bool               { return s.envoyConfig && s.l7Proxy }
func lbIPAM(s settings) bool              { return s.lbIPAM }
func l2Announcements(s settings) bool     { return s.l2Announcements }
func gatewayCRD(s settings) bool          { return s.gatewayAPI }
func gateway(s settings) bool             { return s.gatewayAPI && s.kubeProxyReplacement && envoy(s) }
func ingress(s settings) bool             { return s.ingress && s.kubeProxyReplacement && envoy(s) }
func mcsExport(s settings) bool           { return s.mcsAPI && s.clusterIDSet }
func mcsCRDs(s settings) bool             { return s.mcsAPI && s.mcsInstallCRDs }

// ciliumAPIs is the table for the Cilium version in go.mod. The conditions on
// which the cilium.io CRDs are created are those of pkg/k8s/synced/crd.go, and
// the tests hold them to it. When a kind is served comes from the Cilium file
// and function named above its rows. No test reads those conditions: go through
// them again on a minor Cilium bump.
var ciliumAPIs = []ciliumAPI{
	// State, written by operator/pkg/ciliumidentity/reconciler.go createCID and
	// pkg/k8s/identitybackend/identity.go AllocateID.
	{"CiliumIdentity", ciliumV2, always, nil},
	// State: pkg/endpointmanager/endpointsynchronizer.go RunK8sCiliumEndpointSync.
	{"CiliumEndpoint", ciliumV2, endpointCRD, nil},
	// State: operator/pkg/ciliumendpointslice/reconciler.go reconcileCESCreate.
	{"CiliumEndpointSlice", ciliumV2alpha1, endpointSlice, nil},
	// State: pkg/nodediscovery/nodediscovery.go updateCiliumNodeResource.
	{"CiliumNode", ciliumV2, nodeCRD, nil},
	// State: operator/pkg/bgp/cluster.go upsertNodeConfigs.
	{"CiliumBGPNodeConfig", ciliumBoth, bgp, nil},

	// operator/pkg/ipam/allocator/multipool/multipool.go StartAllocator
	{"CiliumPodIPPool", ciliumV2alpha1, always, multiPool},
	// pkg/policy/k8s/watcher.go watchResources, and
	// pkg/policy/repository.go computePolicyEnforcementAndRules for "never"
	{"CiliumNetworkPolicy", ciliumV2, namespacedCRD, namespacedEnforced},
	{"CiliumClusterwideNetworkPolicy", ciliumV2, clusterwideCRD, clusterwideEnforced},
	{"CiliumCIDRGroup", ciliumBoth, cidrGroupCRD, cidrGroupEnforced},
	// pkg/egressgateway/manager.go NewEgressGatewayManager
	{"CiliumEgressGatewayPolicy", ciliumV2, egressGateway, egressGateway},
	// pkg/loadbalancer/redirectpolicy/cell.go newLRPIsEnabled
	{"CiliumLocalRedirectPolicy", ciliumV2, localRedirect, localRedirect},
	// pkg/ciliumenvoyconfig/controller.go registerCECController
	{"CiliumEnvoyConfig", ciliumV2, envoyCRD, envoy},
	{"CiliumClusterwideEnvoyConfig", ciliumV2, envoyCRD, envoy},
	// pkg/bgp/manager/manager.go NewBGPRouterManager and
	// operator/pkg/bgp/manager.go registerBGPResourceManager
	{"CiliumBGPClusterConfig", ciliumBoth, bgp, bgp},
	{"CiliumBGPPeerConfig", ciliumBoth, bgp, bgp},
	{"CiliumBGPAdvertisement", ciliumBoth, bgp, bgp},
	{"CiliumBGPNodeConfigOverride", ciliumBoth, bgp, bgp},
	// pkg/datapath/plugins/watch.go registerDPPWatcher
	{"CiliumDatapathPlugin", ciliumV2alpha1, datapathPlugins, datapathPlugins},
	// operator/pkg/lbipam/cell.go newLBIPAMCell
	{"CiliumLoadBalancerIPPool", ciliumBoth, always, lbIPAM},
	// pkg/l2announcer/l2announcer.go NewL2Announcer
	{"CiliumL2AnnouncementPolicy", ciliumV2alpha1, always, l2Announcements},
	// pkg/option/resolver/resolver.go readNodeConfigs, run by the agent's
	// init container. The ConfigMap does not say whether it reads them.
	{"CiliumNodeConfig", ciliumBoth, always, always},
	// operator/pkg/gateway-api/cell.go newGatewayAPIPreconditions
	{"CiliumGatewayClassConfig", ciliumV2alpha1, gatewayCRD, gateway},

	// Multi-Cluster Services: pkg/clustermesh/mcsapi/cell.go newMCSAPICRDs
	// creates both CRDs. registerMCSAPIController acts on the export, and only
	// with a cluster ID (pkg/clustermesh/operator/clustermesh.go
	// newClusterMesh); serviceimport_controller.go Reconcile writes the import.
	{"ServiceExport", mcsVersions, mcsCRDs, mcsExport},
	{"ServiceImport", mcsVersions, mcsCRDs, nil},

	// pkg/policy/k8s/watcher.go watchResources, and
	// pkg/policy/repository.go computePolicyEnforcementAndRules for "never"
	{"NetworkPolicy", networkingV1, nil, k8sEnforced},
	{"ClusterNetworkPolicy", []string{"policy.networking.k8s.io/v1alpha2"}, nil, clusterEnforced},

	// operator/pkg/ingress/cell.go registerReconciler
	{"Ingress", networkingV1, nil, ingress},
	{"IngressClass", networkingV1, nil, ingress},

	// operator/pkg/gateway-api/helpers/schemes.go RequiredGVKs and
	// AllOptionalKinds; cell.go newGatewayAPIPreconditions
	{"GatewayClass", gatewayV1, nil, gateway},
	{"Gateway", gatewayV1, nil, gateway},
	{"HTTPRoute", gatewayV1, nil, gateway},
	{"GRPCRoute", gatewayV1, nil, gateway},
	{"TLSRoute", gatewayV1, nil, gateway},
	{"TCPRoute", gatewayV1, nil, gateway},
	{"UDPRoute", gatewayV1, nil, gateway},
	{"ReferenceGrant", gatewayV1, nil, gateway},
	{"BackendTLSPolicy", gatewayV1, nil, gateway},
	{"ListenerSet", gatewayV1, nil, gateway},
}
