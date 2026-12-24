package cilium_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/go-kure/kure/pkg/kubernetes/cilium"
)

type apiLists func(map[string]string) ([]string, error)

func apis(t *testing.T, list apiLists, config map[string]string) []string {
	t.Helper()
	got, err := list(config)
	if err != nil {
		t.Fatalf("%v: %v", config, err)
	}
	if !slices.IsSorted(got) || len(slices.Compact(slices.Clone(got))) != len(got) {
		t.Errorf("%v: not sorted or with duplicates: %q", config, got)
	}
	return got
}

const (
	networkPolicy = "networking.k8s.io/v1/NetworkPolicy"
	lbPool        = "cilium.io/v2/CiliumLoadBalancerIPPool"
	l2Policy      = "cilium.io/v2alpha1/CiliumL2AnnouncementPolicy"
)

func TestServedAPIsOfTheDefaults(t *testing.T) {
	want := []string{
		"cilium.io/v2/CiliumCIDRGroup",
		"cilium.io/v2/CiliumClusterwideNetworkPolicy",
		"cilium.io/v2/CiliumLoadBalancerIPPool",
		"cilium.io/v2/CiliumNetworkPolicy",
		"cilium.io/v2/CiliumNodeConfig",
		"cilium.io/v2alpha1/CiliumCIDRGroup",
		"cilium.io/v2alpha1/CiliumLoadBalancerIPPool",
		"cilium.io/v2alpha1/CiliumNodeConfig",
		networkPolicy,
	}
	if got := apis(t, cilium.ServedAPIs, nil); !slices.Equal(got, want) {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

// Each case names what a configuration adds to and takes from the served list.
func TestServedAPIsFollowTheConfiguration(t *testing.T) {
	on := func(keys ...string) map[string]string {
		config := map[string]string{}
		for _, k := range keys {
			config[k] = "true"
		}
		return config
	}
	const gw = "gateway.networking.k8s.io/v1/"
	gateway := []string{
		"cilium.io/v2alpha1/CiliumGatewayClassConfig",
		gw + "BackendTLSPolicy", gw + "GRPCRoute", gw + "Gateway", gw + "GatewayClass", gw + "HTTPRoute",
		gw + "ListenerSet", gw + "ReferenceGrant", gw + "TCPRoute", gw + "TLSRoute", gw + "UDPRoute",
	}
	ingress := []string{"networking.k8s.io/v1/Ingress", "networking.k8s.io/v1/IngressClass"}
	envoy := []string{"cilium.io/v2/CiliumClusterwideEnvoyConfig", "cilium.io/v2/CiliumEnvoyConfig"}
	var bgp []string
	for _, kind := range []string{"CiliumBGPAdvertisement", "CiliumBGPClusterConfig", "CiliumBGPNodeConfigOverride", "CiliumBGPPeerConfig"} {
		bgp = append(bgp, "cilium.io/v2/"+kind, "cilium.io/v2alpha1/"+kind)
	}
	serviceExport := []string{"multicluster.x-k8s.io/v1alpha1/ServiceExport", "multicluster.x-k8s.io/v1beta1/ServiceExport"}
	policies := []string{
		"cilium.io/v2/CiliumCIDRGroup", "cilium.io/v2alpha1/CiliumCIDRGroup",
		"cilium.io/v2/CiliumNetworkPolicy", "cilium.io/v2/CiliumClusterwideNetworkPolicy", networkPolicy,
	}
	routed := []string{"enable-gateway-api", "enable-ingress-controller", "kube-proxy-replacement", "enable-envoy-config"}

	tests := []struct {
		name          string
		config        map[string]string
		added, absent []string
	}{
		{"LB IPAM off", map[string]string{"enable-lb-ipam": "false"}, nil, []string{lbPool, "cilium.io/v2alpha1/CiliumLoadBalancerIPPool"}},
		{"L2 announcements", on("enable-l2-announcements"), []string{l2Policy}, nil},
		{"egress gateway", on("enable-egress-gateway"), []string{"cilium.io/v2/CiliumEgressGatewayPolicy"}, nil},
		{"local redirect", on("enable-local-redirect-policy"), []string{"cilium.io/v2/CiliumLocalRedirectPolicy"}, nil},
		{"envoy config", on("enable-envoy-config"), envoy, nil},
		{"envoy config without the L7 proxy", map[string]string{"enable-envoy-config": "true", "enable-l7-proxy": "false"}, nil, nil},
		{"BGP", on("enable-bgp-control-plane"), bgp, nil},
		{"datapath plugins", on("enable-datapath-plugins"), []string{"cilium.io/v2alpha1/CiliumDatapathPlugin"}, nil},
		{"multi-pool IPAM", map[string]string{"ipam": "multi-pool"}, []string{"cilium.io/v2alpha1/CiliumPodIPPool"}, nil},
		{"cluster network policy", on("enable-k8s-cluster-network-policy"), []string{"policy.networking.k8s.io/v1alpha2/ClusterNetworkPolicy"}, nil},
		{"Multi-Cluster Services", map[string]string{"clustermesh-enable-mcs-api": "true", "cluster-id": "1"}, serviceExport, nil},
		{"Multi-Cluster Services without a cluster ID", on("clustermesh-enable-mcs-api"), nil, nil},
		{"Multi-Cluster Services with cluster ID 0", map[string]string{"clustermesh-enable-mcs-api": "true", "cluster-id": "0"}, nil, nil},
		{"Multi-Cluster Services with cluster ID 0x0", map[string]string{"clustermesh-enable-mcs-api": "true", "cluster-id": "0x0"}, nil, nil},
		{"a cluster ID without Multi-Cluster Services", map[string]string{"cluster-id": "1"}, nil, nil},
		{"Gateway API and Ingress", on(routed...), slices.Concat(envoy, gateway, ingress), nil},
		{"Gateway API without kube-proxy replacement", on("enable-gateway-api", "enable-ingress-controller", "enable-envoy-config"), envoy, nil},
		{"Gateway API without Envoy config", on("enable-gateway-api", "enable-ingress-controller", "kube-proxy-replacement"), nil, nil},
		{"policy never enforced", map[string]string{"enable-policy": "Never", "enable-k8s-cluster-network-policy": "true"}, nil, policies},
		{"Kubernetes NetworkPolicy off", map[string]string{"enable-k8s-networkpolicy": "false"}, nil, []string{networkPolicy}},
		{"CRD creation skipped", on("skip-crd-creation"), nil, nil},
		{"unknown values and keys", map[string]string{"enable-policy": "sometimes", "ipam": "x", "identity-allocation-mode": "x", "debug": "maybe"}, nil, nil},
	}
	defaults := apis(t, cilium.ServedAPIs, nil)
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			want := slices.DeleteFunc(slices.Concat(defaults, tc.added), func(api string) bool { return slices.Contains(tc.absent, api) })
			slices.Sort(want)
			if got := apis(t, cilium.ServedAPIs, tc.config); !slices.Equal(got, want) {
				t.Errorf("got  %q\nwant %q", got, want)
			}
		})
	}
}

// Cilium creates the LB IP pool and L2 announcement CRDs whether or not the feature
// that reads them is on.
func TestInstalledIsNotServed(t *testing.T) {
	config := map[string]string{"enable-lb-ipam": "false"}
	served, installed := apis(t, cilium.ServedAPIs, config), apis(t, cilium.InstalledAPIs, config)
	for _, api := range []string{lbPool, l2Policy} {
		if !slices.Contains(installed, api) || slices.Contains(served, api) {
			t.Errorf("%s: installed %v, served %v; want installed and not served", api, slices.Contains(installed, api), slices.Contains(served, api))
		}
	}
}

// Cilium trims each value of the ConfigMap and reads its keys in any case.
func TestConfigIsReadAsCiliumReadsIt(t *testing.T) {
	plain := map[string]string{"enable-bgp-control-plane": "true", "ipam": "multi-pool", "enable-policy": "never"}
	written := map[string]string{"ENABLE-BGP-Control-Plane": "true\n", "ipam": " multi-pool\n", "enable-policy": "never\n", "kvstore": " \n"}
	for _, list := range []apiLists{cilium.ServedAPIs, cilium.InstalledAPIs} {
		if got, want := apis(t, list, written), apis(t, list, plain); !slices.Equal(got, want) {
			t.Errorf("got  %q\nwant %q", got, want)
		}
	}
}

// Of two spellings of one key, Cilium reads the one with upper-case letters.
func TestAnUpperCaseSpellingWins(t *testing.T) {
	for _, tc := range []struct {
		upper, lower string
		served       bool
	}{
		{"false", "true", false},
		{"true", "false", true},
	} {
		got := apis(t, cilium.ServedAPIs, map[string]string{"ENABLE-LB-IPAM": tc.upper, "enable-lb-ipam": tc.lower})
		if slices.Contains(got, lbPool) != tc.served {
			t.Errorf("ENABLE-LB-IPAM %s, enable-lb-ipam %s: %s served = %v", tc.upper, tc.lower, lbPool, !tc.served)
		}
	}
}

func TestSkippedCRDCreationInstallsNothing(t *testing.T) {
	config := map[string]string{"skip-crd-creation": "true", "clustermesh-enable-mcs-api": "true"}
	if got := apis(t, cilium.InstalledAPIs, config); len(got) != 0 {
		t.Errorf("installed %q, want nothing", got)
	}
}

func TestAValueOfTheWrongKindIsAnError(t *testing.T) {
	for _, tc := range []struct{ key, value string }{
		{"kube-proxy-replacement", "strict"},
		{"kube-proxy-replacement", ""},
		{"cluster-id", "x"},
		{"cluster-id", ""},
		{"cluster-id", "4294967296"},
	} {
		for _, list := range []apiLists{cilium.ServedAPIs, cilium.InstalledAPIs} {
			got, err := list(map[string]string{tc.key: tc.value})
			if err == nil || got != nil {
				t.Fatalf("%s=%q: got %q, %v; want an error", tc.key, tc.value, got, err)
			}
			if !strings.Contains(err.Error(), tc.key) || (tc.value != "" && strings.Contains(err.Error(), tc.value)) {
				t.Errorf("%s=%q: the error must name the key and not the value: %v", tc.key, tc.value, err)
			}
		}
	}
}
