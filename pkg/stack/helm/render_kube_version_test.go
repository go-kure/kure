package helm

import (
	stderrors "errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"

	"helm.sh/helm/v4/pkg/chart/common"
	v2chart "helm.sh/helm/v4/pkg/chart/v2"
)

// kubeVersionChart is a chart that prints the Kubernetes version it renders for
// and the number of API versions it sees, with constraint as its kubeVersion.
func kubeVersionChart(name, constraint string) *v2chart.Chart {
	chrt := minimalChart(name, []*common.File{{
		Name: "templates/configmap.yaml",
		Data: []byte(`apiVersion: v1
kind: ConfigMap
metadata:
  name: {{ .Chart.Name }}
data:
  kube: "{{ .Capabilities.KubeVersion }}"
  apis: "{{ len .Capabilities.APIVersions }}"
`),
	}}, nil)
	chrt.Metadata.KubeVersion = constraint
	return chrt
}

// assertRendersFor checks that a render of kubeVersionChart succeeded for the
// Kubernetes version want.
func assertRendersFor(t *testing.T, out []byte, err error, want string) {
	t.Helper()
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	if line := fmt.Sprintf("kube: %q", want); !strings.Contains(string(out), line) {
		t.Errorf("output lacks %s:\n%s", line, out)
	}
}

// assertKubeVersionRefused checks the refusal's words, and that a caller finds
// it by its type, with the constraint and the version.
func assertKubeVersionRefused(t *testing.T, err error, constraint, version string) {
	t.Helper()
	want := "chart requires kubeVersion: " + constraint + " which is incompatible with Kubernetes " + version
	if err == nil || err.Error() != want {
		t.Errorf("error = %v, want exactly %q", err, want)
	}
	var refused *KubeVersionError
	if !stderrors.As(err, &refused) {
		t.Errorf("error = %v, want a *KubeVersionError", err)
		return
	}
	if refused.Constraint != constraint || refused.Version != version {
		t.Errorf("refusal = %+v, want constraint %q and version %q", *refused, constraint, version)
	}
}

// RenderChart returns the refusal of a chart it fetched with its type.
func TestRenderChart_KubeVersionRefusalFetched(t *testing.T) {
	usePlainHTTPRegistry(t)
	archive := buildFilesChartTar(t, map[string]string{
		"testchart/Chart.yaml": "apiVersion: v2\nname: testchart\nversion: 0.1.0\nkubeVersion: \">=1.30.0\"\n",
	})
	oci := newFakeRegistryWithChart(t, "1", "0.1.0", "0.1.0", archive)
	var repoURL string
	repo := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/index.yaml" {
			_, _ = w.Write([]byte(minimalIndexYAML("testchart", "0.1.0", repoURL+"/testchart-0.1.0.tgz")))
			return
		}
		_, _ = w.Write(archive)
	}))
	t.Cleanup(repo.Close)
	repoURL = repo.URL

	for name, chartURL := range map[string]string{"OCI": oci.chartURL(), "HTTP": repo.URL + "/testchart"} {
		t.Run(name, func(t *testing.T) {
			_, err := RenderChart(chartURL, "0.1.0", nil, WithKubeVersion("1.29"))
			assertKubeVersionRefused(t, err, ">=1.30.0", "v1.29")
		})
	}
}

func TestRenderChart_KubeVersion(t *testing.T) {
	unset := common.DefaultCapabilities.KubeVersion.String()
	apis := slices.Clone(common.DefaultCapabilities.APIVersions)

	// In this order, so that a render which wrote its version into Helm's shared
	// capabilities would show in the renders after it.
	for _, tc := range []struct {
		name string
		opts []RenderOption
		want string
	}{
		{"no option", nil, unset},
		{"major and minor", []RenderOption{WithKubeVersion("1.35")}, "v1.35"},
		{"with patch and v", []RenderOption{WithKubeVersion("v1.29.3")}, "v1.29.3"},
		{"empty string", []RenderOption{WithKubeVersion("")}, unset},
		{"no option again", nil, unset},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, err := renderChart(kubeVersionChart("testchart", ""), nil, tc.opts...)
			assertRendersFor(t, out, err, tc.want)
			if line := fmt.Sprintf("apis: %q", fmt.Sprint(len(apis))); !strings.Contains(string(out), line) {
				t.Errorf("output lacks %s:\n%s", line, out)
			}
		})
	}

	if got := common.DefaultCapabilities.KubeVersion.String(); got != unset {
		t.Errorf("DefaultCapabilities.KubeVersion = %q, want %q", got, unset)
	}
	if !slices.Equal(common.DefaultCapabilities.APIVersions, apis) {
		t.Error("DefaultCapabilities.APIVersions changed")
	}
}

func TestRenderChart_KubeVersionUnreadable(t *testing.T) {
	for _, version := range []string{"latest", "1", "V1.35"} {
		t.Run(version, func(t *testing.T) {
			asked := 0
			check := func(*url.URL) error {
				asked++
				return stderrors.New("no request expected")
			}
			assertUnreadable := func(t *testing.T, err error) {
				t.Helper()
				want := fmt.Sprintf("invalid Kubernetes version %q", version)
				if err == nil || !strings.Contains(err.Error(), want) {
					t.Errorf("error = %v, want %q", err, want)
				}
				if refused := (*KubeVersionError)(nil); stderrors.As(err, &refused) {
					t.Errorf("error = %v is a *KubeVersionError, want the caller's input refused", err)
				}
			}
			src := newMemSource()
			for _, chartURL := range []string{"https://charts.invalid/testchart", "oci://registry.invalid/testchart"} {
				_, err := RenderChart(chartURL, "0.1.0", nil,
					WithKubeVersion(version), WithURLCheck(check), WithContentSource(src))
				assertUnreadable(t, err)
			}
			if asked != 0 {
				t.Errorf("%d requests were about to be sent, want none", asked)
			}
			if len(src.lookups) != 0 {
				t.Errorf("the content source was asked for %v, want no lookup", src.lookups)
			}
			_, err := RenderChartFromArchive([]byte("not an archive"), nil, WithKubeVersion(version))
			assertUnreadable(t, err)
		})
	}
}

func TestRenderChart_KubeVersionConstraint(t *testing.T) {
	t.Run("fits", func(t *testing.T) {
		out, err := renderChart(kubeVersionChart("testchart", ">=1.30.0-0"), nil, WithKubeVersion("1.35"))
		assertRendersFor(t, out, err, "v1.35")
	})
	t.Run("does not fit", func(t *testing.T) {
		_, err := renderChart(kubeVersionChart("testchart", ">=1.30.0-0"), nil, WithKubeVersion("1.29.3"))
		assertKubeVersionRefused(t, err, ">=1.30.0-0", "v1.29.3")
	})
	t.Run("no patch level counts as patch 0", func(t *testing.T) {
		_, err := renderChart(kubeVersionChart("testchart", ">=1.35.2"), nil, WithKubeVersion("1.35"))
		assertKubeVersionRefused(t, err, ">=1.35.2", "v1.35")

		out, err := renderChart(kubeVersionChart("testchart", ">=1.35.2"), nil, WithKubeVersion("1.35.2"))
		assertRendersFor(t, out, err, "v1.35.2")
	})
	t.Run("not judged without a version", func(t *testing.T) {
		out, err := renderChart(kubeVersionChart("testchart", ">=1.99.0"), nil)
		assertRendersFor(t, out, err, common.DefaultCapabilities.KubeVersion.String())
	})
	t.Run("of a subchart is not judged", func(t *testing.T) {
		parent := kubeVersionChart("testchart", "")
		parent.AddDependency(kubeVersionChart("sub", "<1.0.0"))
		out, err := renderChart(parent, nil, WithKubeVersion("1.35"))
		assertRendersFor(t, out, err, "v1.35")
		if !strings.Contains(string(out), "name: sub") {
			t.Errorf("the subchart was not rendered:\n%s", out)
		}
	})
	t.Run("of an apiVersion v3 chart", func(t *testing.T) {
		archive := buildFilesChartTar(t, map[string]string{
			"v3chart/Chart.yaml":        "apiVersion: v3\nname: v3chart\nversion: 0.1.0\nkubeVersion: \">=1.30.0\"\n",
			"v3chart/templates/cm.yaml": "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: test\ndata:\n  kube: \"{{ .Capabilities.KubeVersion }}\"\n",
		})
		_, err := RenderChartFromArchive(archive, nil, WithKubeVersion("1.29"))
		assertKubeVersionRefused(t, err, ">=1.30.0", "v1.29")

		out, err := RenderChartFromArchive(archive, nil, WithKubeVersion("1.35"))
		assertRendersFor(t, out, err, "v1.35")
	})
}
