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

// TestCiliumsCRDSelectionIsTheCopiedOne compares the functions that choose which
// CRDs Cilium creates with the copy the table in apis.go was written from.
func TestCiliumsCRDSelectionIsTheCopiedOne(t *testing.T) {
	const stored = "testdata/cilium_crd_selection.txt"
	var got []string
	for _, chooser := range []struct {
		path  string
		names []string
	}{
		{"pkg/k8s/synced/crd.go", []string{"agentCRDResourceNames", "AgentCRDResourceNames", "GatewayAPIResourceNames", "AllCiliumCRDResourceNames"}},
		{"pkg/clustermesh/mcsapi/types/config.go", []string{"ShouldInstallMCSAPICrds"}},
		{"pkg/clustermesh/mcsapi/cell.go", []string{"newMCSAPICRDs"}},
	} {
		source, file := ciliumSource(t, chooser.path), parseCilium(t, chooser.path)
		for _, name := range chooser.names {
			i := slices.IndexFunc(file.Decls, func(decl ast.Decl) bool {
				fn, ok := decl.(*ast.FuncDecl)
				return ok && fn.Name.Name == name
			})
			if i < 0 {
				t.Fatalf("%s no longer has %s; read the table in apis.go again", chooser.path, name)
			}
			got = append(got, source[file.Decls[i].Pos()-file.FileStart:file.Decls[i].End()-file.FileStart])
		}
	}
	data, err := os.ReadFile(stored)
	if err != nil {
		t.Fatal(err)
	}
	// The copy starts with its origin and licence, up to the first empty line.
	_, want, _ := strings.Cut(string(data), "\n\n")
	if have := strings.Join(got, "\n\n") + "\n"; have != want {
		t.Errorf("Cilium's selection changed: read the table in apis.go again, then renew %s with:\n%s", stored, have)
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
		ciliumv2.CIDName, ciliumv2alpha1.CPIPName, ciliumv2.CEPName, ciliumv2.CNName, ciliumv2.CNPName, ciliumv2.CCNPName, ciliumv2.CCGName,
		ciliumv2.LBIPPoolName, ciliumv2alpha1.L2AnnouncementName, ciliumv2.CNCName,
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
		{noEndpoints, nil, []string{ciliumv2.CEPName, ciliumv2.CNPName, ciliumv2.CCNPName, ciliumv2.CCGName}},
		{map[string]string{option.EnableCiliumNodeCRDName: off, option.IPAM: "delegated-plugin"}, nil, []string{ciliumv2.CNName}},
		{map[string]string{option.EnableCiliumNetworkPolicy: off}, nil, []string{ciliumv2.CNPName}},
		{map[string]string{option.EnableCiliumClusterwideNetworkPolicy: off}, nil, []string{ciliumv2.CCNPName}},
		{map[string]string{option.EnableCiliumNetworkPolicy: off, option.EnableCiliumClusterwideNetworkPolicy: off}, nil, []string{ciliumv2.CNPName, ciliumv2.CCNPName, ciliumv2.CCGName}},
		{map[string]string{option.EnableCiliumEndpointSlice: on}, []string{ciliumv2alpha1.CESName}, nil},
		{map[string]string{option.EnableEgressGateway: on}, []string{ciliumv2.CEGPName}, nil},
		{map[string]string{option.EnableLocalRedirectPolicy: on}, []string{ciliumv2.CLRPName}, nil},
		{map[string]string{option.EnableEnvoyConfig: on}, []string{ciliumv2.CCECName, ciliumv2.CECName}, nil},
		{map[string]string{option.EnableBGPControlPlane: on}, []string{ciliumv2.BGPCCName, ciliumv2.BGPAName, ciliumv2.BGPPCName, ciliumv2.BGPNCName, ciliumv2.BGPNCOName}, nil},
		{map[string]string{option.EnableDatapathPlugins: on}, []string{ciliumv2alpha1.CDPPName}, nil},
		{map[string]string{"enable-gateway-api": on}, []string{ciliumv2alpha1.CGCCName}, nil},
	}
	everything := map[string]string{}
	for _, tc := range cases {
		var want []string
		for _, constant := range slices.Concat(byDefault, tc.added) {
			if !slices.Contains(tc.removed, constant) {
				want = append(want, byName[constant]...)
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
		// The creating function counts only while the operator provides it.
		"pkg/clustermesh/mcsapi/cell.go": "cell.Provide(newMCSAPICRDs),",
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
