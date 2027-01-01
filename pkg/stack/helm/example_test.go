package helm_test

import (
	"fmt"
	"net/netip"
	"net/url"

	"github.com/go-kure/kure/pkg/errors"
	"github.com/go-kure/kure/pkg/io"
	"github.com/go-kure/kure/pkg/stack/helm"
)

// The README's Go blocks are generated from these functions
// (scripts/gen-doc-examples.sh). The RenderChart examples have no output
// comment, so go test compiles them without running them: they pull a chart
// from a registry. ExampleSplitByHookWeight runs offline and checks its
// output.

func ExampleRenderChart() {
	manifests, err := helm.RenderChart(
		"oci://registry.example.com/charts/cilium", // OCI chart URL
		"1.16.5", // chart version
		map[string]any{ // value overrides (merged on top of chart defaults)
			"kubeProxyReplacement": true,
			"ipam": map[string]any{
				"mode": "kubernetes",
			},
		},
	)
	if err != nil {
		panic(err)
	}
	// manifests is multi-doc YAML suitable for kubectl apply -f -
	fmt.Print(string(manifests))
}

func ExampleRenderChart_http() {
	manifests, err := helm.RenderChart(
		"https://charts.bitnami.com/bitnami/redis", // repo base URL + chart name
		"19.0.0",
		map[string]any{"replicaCount": 3},
	)
	if err != nil {
		panic(err)
	}
	fmt.Print(string(manifests))
}

func ExampleWithReleaseName() {
	values := map[string]any{"kubeProxyReplacement": true}

	manifests, err := helm.RenderChart(
		"oci://registry.example.com/charts/cilium",
		"1.16.5",
		values,
		helm.WithReleaseName("my-cilium"),
		helm.WithNamespace("kube-system"),
	)
	if err != nil {
		panic(err)
	}
	fmt.Print(string(manifests))
}

func ExampleWithKubeVersion() {
	manifests, err := helm.RenderChart(
		"oci://registry.example.com/charts/cilium",
		"1.16.5",
		nil,
		// the version of the cluster the manifests are for
		helm.WithKubeVersion("1.35.2"),
	)
	if err != nil {
		panic(err)
	}
	fmt.Print(string(manifests))
}

func ExampleWithDigest() {
	manifests, err := helm.RenderChart(
		"oci://registry.example.com/charts/cilium",
		"1.16.5",
		nil,
		// the manifest digest 1.16.5 is pinned to; any other is an error
		helm.WithDigest("sha256:3f1c5a9e0b7d2468ace13579bdf02468ace13579bdf02468ace13579bdf02468"),
	)
	if err != nil {
		panic(err)
	}
	fmt.Print(string(manifests))
}

func ExampleWithDigestVersion() {
	manifests, err := helm.RenderChart(
		"oci://registry.example.com/charts/cilium",
		"1.16.5",
		nil,
		// .Chart.Version renders as 1.16.5+<first 12 hex of the pulled digest>,
		// the version Flux's helm-controller installs the chart at
		helm.WithDigestVersion(),
	)
	if err != nil {
		panic(err)
	}
	fmt.Print(string(manifests))
}

func ExampleWithAddressCheck() {
	// where the internal charts are served from
	internal := netip.MustParsePrefix("10.20.0.0/16")

	manifests, err := helm.RenderChart(
		"https://charts.example.com/myapp", "1.0.0", nil,
		helm.WithAddressCheck(func(_ string, addr netip.AddrPort) error {
			if internal.Contains(addr.Addr()) {
				return nil // allowed on purpose
			}
			return helm.CheckPublicAddress(addr.Addr())
		}),
		// refuse plain http:// on every request
		helm.WithURLCheck(func(u *url.URL) error {
			if u.Scheme != "https" {
				return errors.New("only https is allowed")
			}
			return nil
		}),
	)
	if err != nil {
		panic(err)
	}
	fmt.Print(string(manifests))
}

func ExampleSplitByHookWeight() {
	// Multi-doc YAML as RenderChart returns it
	rendered := []byte(`apiVersion: batch/v1
kind: Job
metadata:
  name: db-migrate
  annotations:
    helm.sh/hook: pre-install
    helm.sh/hook-weight: "-5"
---
apiVersion: v1
kind: ConfigMap
metadata:
  name: app-config
---
apiVersion: v1
kind: Pod
metadata:
  name: app-test
  annotations:
    helm.sh/hook: test
`)
	parsed, err := io.ParseYAML(rendered) // []client.Object
	if err != nil {
		panic(err)
	}

	groups := helm.SplitByHookWeight(parsed)
	for _, g := range groups {
		// groups come in deployment order; turning each into its own FluxCD
		// Kustomization is the caller's job: kure does not convert a HookGroup
		fmt.Printf("phase=%q weight=%d resources=%d\n", g.Phase, g.Weight, len(g.Resources))
	}
	// Output:
	// phase="pre-install" weight=-5 resources=1
	// phase="" weight=0 resources=1
}
