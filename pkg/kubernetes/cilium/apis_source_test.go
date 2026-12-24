package cilium_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/cilium/cilium/pkg/hive"
	ciliumv2 "github.com/cilium/cilium/pkg/k8s/apis/cilium.io/v2"
	ciliumv2alpha1 "github.com/cilium/cilium/pkg/k8s/apis/cilium.io/v2alpha1"
	"github.com/cilium/cilium/pkg/option"
	"golang.org/x/tools/go/packages"

	"github.com/go-kure/kure/internal/crds"
	"github.com/go-kure/kure/pkg/kubernetes/cilium"
)

// These tests hold kure's table to the source of the pinned Cilium module.
// Cilium's own selection of CRDs does not compile against kure's module graph,
// so it is read as source instead of being called.

// ciliumFile is the path of a file of the pinned Cilium module.
func ciliumFile(t *testing.T, path string) string {
	t.Helper()
	pkgs, err := packages.Load(&packages.Config{Mode: packages.NeedModule}, "github.com/cilium/cilium/pkg/k8s/apis/cilium.io/v2")
	if err != nil || len(pkgs) != 1 || pkgs[0].Module == nil || pkgs[0].Module.Dir == "" {
		t.Fatalf("no module directory for Cilium; run from the module root with GOWORK=off: %v", err)
	}
	return filepath.Join(pkgs[0].Module.Dir, path)
}

func ciliumSource(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(ciliumFile(t, path)) //nolint:gosec // a file of the pinned module in the module cache
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func parseCilium(t *testing.T, path string) *ast.File {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), path, ciliumSource(t, path), parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	return file
}

// crdConstants are the CRD names Cilium's selection is written with.
var crdConstants = map[string]string{
	"v2.BGPAName": ciliumv2.BGPAName, "v2.BGPCCName": ciliumv2.BGPCCName, "v2.BGPNCName": ciliumv2.BGPNCName,
	"v2.BGPNCOName": ciliumv2.BGPNCOName, "v2.BGPPCName": ciliumv2.BGPPCName, "v2.CCECName": ciliumv2.CCECName,
	"v2.CCGName": ciliumv2.CCGName, "v2.CCNPName": ciliumv2.CCNPName, "v2.CECName": ciliumv2.CECName,
	"v2.CEGPName": ciliumv2.CEGPName, "v2.CEPName": ciliumv2.CEPName, "v2.CIDName": ciliumv2.CIDName,
	"v2.CLRPName": ciliumv2.CLRPName, "v2.CNCName": ciliumv2.CNCName, "v2.CNName": ciliumv2.CNName,
	"v2.CNPName": ciliumv2.CNPName, "v2.LBIPPoolName": ciliumv2.LBIPPoolName,
	"v2alpha1.CDPPName": ciliumv2alpha1.CDPPName, "v2alpha1.CESName": ciliumv2alpha1.CESName,
	"v2alpha1.CGCCName": ciliumv2alpha1.CGCCName, "v2alpha1.CPIPName": ciliumv2alpha1.CPIPName,
	"v2alpha1.L2AnnouncementName": ciliumv2alpha1.L2AnnouncementName,
}

// TestCiliumCreatesCRDsOnTheConditionsKureKnows reads which CRD Cilium adds
// under which condition. A statement of a shape it does not know fails it.
func TestCiliumCreatesCRDsOnTheConditionsKureKnows(t *testing.T) {
	const cfg = "option.Config."
	const nwp, ccnwp = cfg + "EnableCiliumNetworkPolicy", cfg + "EnableCiliumClusterwideNetworkPolicy"
	want := map[string]string{
		"v2.CIDName": "", "v2alpha1.CPIPName": "", "v2.LBIPPoolName": "", "v2alpha1.L2AnnouncementName": "", "v2.CNCName": "",
		"v2.CEPName":        "!" + cfg + "DisableCiliumEndpointCRD",
		"v2alpha1.CESName":  cfg + "EnableCiliumEndpointSlice",
		"v2.CNName":         cfg + "EnableCiliumNodeCRD",
		"v2.CNPName":        nwp,
		"v2.CCNPName":       ccnwp,
		"v2.CCGName":        nwp + " || " + ccnwp,
		"v2.CEGPName":       cfg + "EnableEgressGateway",
		"v2.CLRPName":       cfg + "EnableLocalRedirectPolicy",
		"v2.CCECName":       cfg + "EnableEnvoyConfig",
		"v2.CECName":        cfg + "EnableEnvoyConfig",
		"v2.BGPCCName":      cfg + "EnableBGPControlPlane",
		"v2.BGPAName":       cfg + "EnableBGPControlPlane",
		"v2.BGPPCName":      cfg + "EnableBGPControlPlane",
		"v2.BGPNCName":      cfg + "EnableBGPControlPlane",
		"v2.BGPNCOName":     cfg + "EnableBGPControlPlane",
		"v2alpha1.CDPPName": cfg + "EnableDatapathPlugins",
		"v2alpha1.CGCCName": "!(!operatorOption.Config.EnableGatewayAPI)",
	}

	got := map[string]string{}
	var read []string
	for _, decl := range parseCilium(t, "pkg/k8s/synced/crd.go").Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || !slices.Contains([]string{"agentCRDResourceNames", "GatewayAPIResourceNames", "AllCiliumCRDResourceNames"}, fn.Name.Name) {
			continue
		}
		read = append(read, fn.Name.Name)
		guard := ""
		for _, stmt := range fn.Body.List {
			condition, body := guard, []ast.Stmt{stmt}
			if branch, ok := stmt.(*ast.IfStmt); ok {
				if branch.Init != nil || branch.Else != nil || guard != "" {
					t.Fatalf("%s: an if of an unknown shape: %s", fn.Name.Name, types.ExprString(branch.Cond))
				}
				condition, body = types.ExprString(branch.Cond), branch.Body.List
				if ret, ok := body[0].(*ast.ReturnStmt); ok && len(body) == 1 && len(ret.Results) == 1 && types.ExprString(ret.Results[0]) == "nil" {
					guard = "!(" + condition + ")"
					continue
				}
			}
			for _, s := range body {
				switch s.(type) {
				case *ast.AssignStmt, *ast.ReturnStmt:
				default:
					t.Fatalf("%s: a statement of an unknown shape: %T", fn.Name.Name, s)
				}
				ast.Inspect(s, func(n ast.Node) bool {
					call, ok := n.(*ast.CallExpr)
					if !ok {
						return true
					}
					switch name := types.ExprString(call.Fun); name {
					case "CRDResourceName":
						constant := types.ExprString(call.Args[0])
						if _, twice := got[constant]; twice {
							t.Fatalf("%s: %s is added twice", fn.Name.Name, constant)
						}
						got[constant] = condition
					case "append", "AgentCRDResourceNames", "GatewayAPIResourceNames":
					default:
						t.Fatalf("%s: a call of an unknown function: %s", fn.Name.Name, name)
					}
					return true
				})
			}
		}
	}
	if len(read) != 3 {
		t.Fatalf("read %q of the three functions of the selection", read)
	}
	if !maps.Equal(got, want) {
		t.Errorf("Cilium's selection changed; read the table in apis.go again.\ngot  %q\nwant %q", got, want)
	}
}

// definitions are the served APIs of every CRD the pinned module ships, by CRD
// name.
func definitions(t *testing.T) map[string][]string {
	t.Helper()
	found, err := crds.Definitions(ciliumFile(t, "pkg/k8s/apis/cilium.io/client/crds"))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string][]string{}
	for _, d := range found {
		for _, v := range d.CRD.Spec.Versions {
			if v.Served {
				out[d.CRD.Name] = append(out[d.CRD.Name], d.CRD.Spec.Group+"/"+v.Name+"/"+d.CRD.Spec.Names.Kind)
			}
		}
	}
	return out
}

// TestInstalledAPIsAreTheShippedDefinitions switches one flag at a time and
// compares the whole list with the definitions of the constants Cilium's
// selection then adds. With everything on, that is every definition shipped.
func TestInstalledAPIsAreTheShippedDefinitions(t *testing.T) {
	byName := definitions(t)
	byDefault := []string{
		"v2.CIDName", "v2alpha1.CPIPName", "v2.CEPName", "v2.CNName", "v2.CNPName", "v2.CCNPName", "v2.CCGName",
		"v2.LBIPPoolName", "v2alpha1.L2AnnouncementName", "v2.CNCName",
	}
	const off, on = "false", "true"
	noEndpoints := map[string]string{
		option.DisableCiliumEndpointCRDName: on, option.EnablePolicy: option.NeverEnforce, option.EnableK8sNetworkPolicy: off,
		option.EnableCiliumNetworkPolicy: off, option.EnableCiliumClusterwideNetworkPolicy: off,
	}
	cases := []struct {
		config         map[string]string
		added, removed []string
	}{
		{nil, nil, nil},
		{noEndpoints, nil, []string{"v2.CEPName", "v2.CNPName", "v2.CCNPName", "v2.CCGName"}},
		{map[string]string{option.EnableCiliumNodeCRDName: off, option.IPAM: "delegated-plugin"}, nil, []string{"v2.CNName"}},
		{map[string]string{option.EnableCiliumNetworkPolicy: off}, nil, []string{"v2.CNPName"}},
		{map[string]string{option.EnableCiliumClusterwideNetworkPolicy: off}, nil, []string{"v2.CCNPName"}},
		{map[string]string{option.EnableCiliumNetworkPolicy: off, option.EnableCiliumClusterwideNetworkPolicy: off}, nil, []string{"v2.CNPName", "v2.CCNPName", "v2.CCGName"}},
		{map[string]string{option.EnableCiliumEndpointSlice: on}, []string{"v2alpha1.CESName"}, nil},
		{map[string]string{option.EnableEgressGateway: on}, []string{"v2.CEGPName"}, nil},
		{map[string]string{option.EnableLocalRedirectPolicy: on}, []string{"v2.CLRPName"}, nil},
		{map[string]string{option.EnableEnvoyConfig: on}, []string{"v2.CCECName", "v2.CECName"}, nil},
		{map[string]string{option.EnableBGPControlPlane: on}, []string{"v2.BGPCCName", "v2.BGPAName", "v2.BGPPCName", "v2.BGPNCName", "v2.BGPNCOName"}, nil},
		{map[string]string{option.EnableDatapathPlugins: on}, []string{"v2alpha1.CDPPName"}, nil},
		{map[string]string{"enable-gateway-api": on}, []string{"v2alpha1.CGCCName"}, nil},
	}
	everything := map[string]string{}
	for _, tc := range cases {
		var want []string
		for _, constant := range slices.Concat(byDefault, tc.added) {
			if !slices.Contains(tc.removed, constant) {
				want = append(want, byName[crdConstants[constant]]...)
			}
		}
		slices.Sort(want)
		if got := apis(t, cilium.InstalledAPIs, tc.config); !slices.Equal(got, want) {
			t.Errorf("%v:\ngot  %q\nwant %q", tc.config, got, want)
		}
		if tc.removed == nil {
			maps.Copy(everything, tc.config)
		}
	}
	var shipped []string
	for _, served := range byName {
		shipped = append(shipped, served...)
	}
	slices.Sort(shipped)
	if got := apis(t, cilium.InstalledAPIs, everything); !slices.Equal(got, shipped) {
		t.Errorf("with everything on:\ngot  %q\nshipped %q", got, shipped)
	}
}

// Cilium also creates two CRDs of Multi-Cluster Services, from another module.
func TestMultiClusterServicesDefinitions(t *testing.T) {
	for path, want := range map[string]string{
		"pkg/clustermesh/mcsapi/crdinstall.go": "[]string{mcsapiv1beta1.ServiceImportVersionedName, mcsapiv1beta1.ServiceExportVersionedName}",
		"go.mod":                               "sigs.k8s.io/mcs-api v0.5.2\n",
	} {
		if !strings.Contains(ciliumSource(t, path), want) {
			t.Errorf("%s no longer holds %q; read the two definitions again", path, want)
		}
	}
	mcs := []string{
		"multicluster.x-k8s.io/v1alpha1/ServiceExport", "multicluster.x-k8s.io/v1alpha1/ServiceImport",
		"multicluster.x-k8s.io/v1beta1/ServiceExport", "multicluster.x-k8s.io/v1beta1/ServiceImport",
	}
	for installCRDs, want := range map[string]bool{"true": true, "false": false} {
		got := apis(t, cilium.InstalledAPIs, map[string]string{"clustermesh-enable-mcs-api": "true", "clustermesh-mcs-api-install-crds": installCRDs})
		for _, api := range mcs {
			if slices.Contains(got, api) != want {
				t.Errorf("install-crds %s: %s installed = %v", installCRDs, api, !want)
			}
		}
	}
}

// TestGatewayKindsAreTheControllersKinds holds the served Gateway API kinds to
// the two lists the Gateway controller watches.
func TestGatewayKindsAreTheControllersKinds(t *testing.T) {
	var want []string
	ast.Inspect(parseCilium(t, "operator/pkg/gateway-api/helpers/schemes.go"), func(n ast.Node) bool {
		spec, ok := n.(*ast.ValueSpec)
		if !ok || (spec.Names[0].Name != "RequiredGVKs" && spec.Names[0].Name != "AllOptionalKinds") {
			return true
		}
		for _, element := range spec.Values[0].(*ast.CompositeLit).Elts {
			entry := types.ExprString(element)
			kind, ok := strings.CutPrefix(entry, "GatewayV1GVK(")
			switch {
			case ok:
				want = append(want, "gateway.networking.k8s.io/v1/"+strings.TrimSuffix(kind, "Kind)"))
			case entry != "mcsapiv1beta1.SchemeGroupVersion.WithKind(ServiceImportKind)":
				t.Errorf("an entry of an unknown shape: %s", entry)
			}
		}
		return true
	})
	slices.Sort(want)
	got := apis(t, cilium.ServedAPIs, map[string]string{"enable-gateway-api": "true", "kube-proxy-replacement": "true", "enable-envoy-config": "true"})
	got = slices.DeleteFunc(got, func(api string) bool { return !strings.HasPrefix(api, "gateway.networking.k8s.io/") })
	if !slices.Equal(got, want) {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

// Cilium turns the CiliumEndpoint CRD back on where policy needs it.
func TestEndpointCRDFollowsCiliumsCorrection(t *testing.T) {
	const condition = "if c.DisableCiliumEndpointCRD && NetworkPolicyEnabled(c) && !c.EnableCiliumEndpointSlice {"
	if !strings.Contains(ciliumSource(t, "pkg/option/config.go"), condition) {
		t.Errorf("config.go no longer holds %q", condition)
	}
	for bits := range 64 {
		set := func(i int) bool { return bits&(1<<i) != 0 }
		c := &option.DaemonConfig{
			EnableK8sNetworkPolicy: set(0), EnableK8sClusterNetworkPolicy: set(1),
			EnableCiliumNetworkPolicy: set(2), EnableCiliumClusterwideNetworkPolicy: set(3),
			EnablePolicy: option.DefaultEnforcement, EnableCiliumEndpointSlice: set(5),
			DisableCiliumEndpointCRD: true, IdentityAllocationMode: option.IdentityAllocationModeCRD,
		}
		if set(4) {
			c.EnablePolicy = option.NeverEnforce
		}
		config := map[string]string{
			option.DisableCiliumEndpointCRDName:         "true",
			option.EnableK8sNetworkPolicy:               strconv.FormatBool(c.EnableK8sNetworkPolicy),
			option.EnableK8sClusterNetworkPolicy:        strconv.FormatBool(c.EnableK8sClusterNetworkPolicy),
			option.EnableCiliumNetworkPolicy:            strconv.FormatBool(c.EnableCiliumNetworkPolicy),
			option.EnableCiliumClusterwideNetworkPolicy: strconv.FormatBool(c.EnableCiliumClusterwideNetworkPolicy),
			option.EnablePolicy:                         c.EnablePolicy,
			option.EnableCiliumEndpointSlice:            strconv.FormatBool(c.EnableCiliumEndpointSlice),
		}
		want := option.NetworkPolicyEnabled(c) && !c.EnableCiliumEndpointSlice
		if got := slices.Contains(apis(t, cilium.InstalledAPIs, config), "cilium.io/v2/CiliumEndpoint"); got != want {
			t.Errorf("%v: CiliumEndpoint installed = %v, want %v", config, got, want)
		}
		config[option.KVStore] = "etcd"
		if slices.Contains(apis(t, cilium.InstalledAPIs, config), "cilium.io/v2/CiliumEndpoint") {
			t.Errorf("%v: Cilium makes no correction with a kvstore", config)
		}
	}
}

// Cilium turns the CiliumNode CRD back on unless another plugin does IPAM.
func TestCiliumNodeCRDFollowsCiliumsCorrection(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	vp := hive.New().Viper()
	vp.Set(option.EnableCiliumNodeCRDName, "false")
	for _, ipam := range []string{"cluster-pool", "delegated-plugin", "Delegated-Plugin"} {
		for _, mode := range []string{option.IdentityAllocationModeCRD, option.IdentityAllocationModeKVstore} {
			for _, kvstore := range []string{"", "etcd"} {
				effective := mode
				if kvstore == "" {
					effective = option.IdentityAllocationModeCRD
				}
				c := &option.DaemonConfig{IPAM: ipam, IdentityAllocationMode: effective}
				c.PopulateEnableCiliumNodeCRD(log, vp)
				config := map[string]string{option.EnableCiliumNodeCRDName: "false", option.IPAM: ipam, option.IdentityAllocationMode: mode, option.KVStore: kvstore}
				if got := slices.Contains(apis(t, cilium.InstalledAPIs, config), "cilium.io/v2/CiliumNode"); got != c.EnableCiliumNodeCRD {
					t.Errorf("%v: CiliumNode installed = %v, want %v", config, got, c.EnableCiliumNodeCRD)
				}
			}
		}
	}
}
