package helm

import (
	"bytes"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
)

// indexNaming serves an HTTP repository whose index names the oci:// archive
// fr serves, under its tag.
func indexNaming(t *testing.T, fr *fakeRegistry) *httptest.Server {
	t.Helper()
	repo, _ := countingServer(t, chartFiles(nil, "oci://"+hostOf(fr.srv)+"/"+fr.repo+":"+fr.tag))
	return repo
}

// archiveVariants are the ways a render can be set up that reach the oci://
// archive of an HTTP repository by a different client: with no option, with a
// URL check that allows everything, and with a content source.
func archiveVariants() map[string]func() ([]RenderOption, *memSource) {
	return map[string]func() ([]RenderOption, *memSource){
		"no option": func() ([]RenderOption, *memSource) { return nil, nil },
		"URL check": func() ([]RenderOption, *memSource) {
			return []RenderOption{WithURLCheck(func(*url.URL) error { return nil })}, nil
		},
		"content source": func() ([]RenderOption, *memSource) {
			src := newMemSource()
			return []RenderOption{WithContentSource(src)}, src
		},
	}
}

// TestRenderChart_HTTP_OCIArchive_Refuses pins go-kure/kure#1460: an oci://
// archive an HTTP repository's index names gets the checks an oci:// chart URL
// gets (go-kure/kure#1102), whatever else the render is set up with. Helm's
// registry client copies every manifest under such a root and keeps the last
// chart layer it meets, so it may render a different chart on each pull.
func TestRenderChart_HTTP_OCIArchive_Refuses(t *testing.T) {
	usePlainHTTPRegistry(t)
	chart := func() fakeManifest { return chartChild(t, "testchart", "0.1.0") }
	other := func() fakeManifest { return chartChild(t, "otherchart", "0.2.0") }
	type refusal struct {
		registry func() *fakeRegistry
		names    string // what the error must name besides the reference
	}
	refused := map[string]refusal{
		"an index of two charts": {func() *fakeRegistry { return newFakeIndexRegistry(t, chart(), other()) }, "image index"},
		"a chart manifest naming a subject": {func() *fakeRegistry {
			a, b := chart(), other()
			return newFakeRootRegistry(t, withSubject(t, a, b), b)
		}, "subject"},
		"a chart manifest naming a manifest as a layer": {func() *fakeRegistry {
			a, b := chart(), other()
			return newFakeRootRegistry(t, withManifestLayer(t, a, b), b)
		}, "config or a layer"},
		"a chart manifest with a manifests list naming another chart": {func() *fakeRegistry {
			a, _ := identityChild(t, "testchart", "0.1.0")
			b, _ := identityChild(t, "otherchart", "0.2.0")
			return newFakeRootRegistry(t, withManifestsEntry(t, a, b), b)
		}, "holds both"},
		"a one-chart index whose child names a subject": {func() *fakeRegistry {
			a, b := chart(), other()
			b.unlisted = true
			return newFakeIndexRegistry(t, withSubject(t, a, b), b)
		}, "subject"},
	}
	for name, r := range refused {
		for vname, variant := range archiveVariants() {
			t.Run(name+", "+vname, func(t *testing.T) {
				fr := r.registry()
				repo := indexNaming(t, fr)
				opts, src := variant()
				out, err := RenderChart(repo.URL+"/testchart", "0.1.0", nil, opts...)
				if err == nil {
					t.Fatalf("expected the archive to be refused, got output:\n%s", out)
				}
				if out != nil {
					t.Errorf("expected no output on refusal, got:\n%s", out)
				}
				for _, want := range []string{fr.chartURL() + ":" + fr.tag, r.names, "reference a chart pushed as a single manifest"} {
					if !strings.Contains(err.Error(), want) {
						t.Errorf("error %q does not name %q", err, want)
					}
				}
				if src != nil && len(src.stores) != 0 {
					t.Errorf("a refused render stored %v", src.stores)
				}
			})
		}
	}
}

// An index naming one image manifest is rendered from that child, pulled on its
// own by the digest the index lists, as for an oci:// chart URL
// (go-kure/kure#1131): the tag's pull fetches the chart archive once and the
// child's own pull fetches it again.
func TestRenderChart_HTTP_OCIArchive_OneChildIndex(t *testing.T) {
	usePlainHTTPRegistry(t)
	for vname, variant := range archiveVariants() {
		t.Run(vname, func(t *testing.T) {
			a, aLayer := identityChild(t, "testchart", "0.1.0")
			fr := newFakeIndexRegistry(t, a)
			repo := indexNaming(t, fr)
			opts, _ := variant()
			out, err := RenderChart(repo.URL+"/testchart", "0.1.0", nil, opts...)
			if err != nil {
				t.Fatalf("RenderChart of an archive naming a one-chart index: %v", err)
			}
			if !strings.Contains(string(out), "helm.sh/chart: testchart-0.1.0\n") {
				t.Errorf("expected the child's chart testchart-0.1.0, got:\n%s", out)
			}
			if n := fr.blobGetCount(aLayer); n != 2 {
				t.Errorf("chart archive fetched %d times, want 2 (the tag's pull, then the child's own)", n)
			}
		})
	}
}

func TestSplitOCIRef(t *testing.T) {
	const d = "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	for ref, want := range map[string][2]string{
		"reg.example/charts/x:1.2.3":              {"reg.example/charts/x", "1.2.3"},
		"reg.example:5000/charts/x:1.2.3":         {"reg.example:5000/charts/x", "1.2.3"},
		"reg.example:5000/charts/x":               {"reg.example:5000/charts/x", ""},
		"reg.example/charts/x":                    {"reg.example/charts/x", ""},
		"reg.example/charts/x@" + d:               {"reg.example/charts/x", d},
		"reg.example:5000/charts/x@" + d:          {"reg.example:5000/charts/x", d},
		"reg.example/charts/x:1.2.3@" + d:         {"reg.example/charts/x", "1.2.3"},
		"reg.example:5000/charts/x:1.2.3@" + d:    {"reg.example:5000/charts/x", "1.2.3"},
		"reg.example/charts/x:1.2.3_build.7":      {"reg.example/charts/x", "1.2.3_build.7"},
		"reg.example/charts/x:1.2.3+build.7@" + d: {"reg.example/charts/x", "1.2.3+build.7"},
		// An empty tag or digest is no version, and never replaces a digest.
		"reg.example/charts/x:":           {"reg.example/charts/x", ""},
		"reg.example:5000/charts/x:":      {"reg.example:5000/charts/x", ""},
		"reg.example/charts/x@":           {"reg.example/charts/x", ""},
		"reg.example/charts/x:@" + d:      {"reg.example/charts/x", d},
		"reg.example:5000/charts/x:@" + d: {"reg.example:5000/charts/x", d},
		"reg.example/charts/x:1.2.3@":     {"reg.example/charts/x", "1.2.3"},
	} {
		if repo, version := splitOCIRef(ref); repo != want[0] || version != want[1] {
			t.Errorf("splitOCIRef(%q) = %q, %q, want %q, %q", ref, repo, version, want[0], want[1])
		}
	}
}

// A plain single chart an index names as an oci:// archive renders as the same
// chart renders from its oci:// URL, whatever the render is set up with, and a
// content source is given its archive and the hosts the fetch touched.
func TestRenderChart_HTTP_OCIArchive_PlainChart(t *testing.T) {
	usePlainHTTPRegistry(t)
	fr := newFakeRegistry(t, "1")
	repo := indexNaming(t, fr)
	want := mustRender(t, fr.chartURL(), fr.tag)
	for vname, variant := range archiveVariants() {
		t.Run(vname, func(t *testing.T) {
			opts, src := variant()
			if got := mustRender(t, repo.URL+"/testchart", "0.1.0", opts...); !bytes.Equal(got, want) {
				t.Errorf("render differs:\n%s\nwant:\n%s", got, want)
			}
			if src == nil {
				return
			}
			stored := src.get(ContentKey{Kind: "chart", URL: repo.URL, Chart: "testchart", Version: "0.1.0"})
			if len(stored.Data) == 0 {
				t.Errorf("Store got no archive")
			}
			wantHosts := []string{hostOf(repo), hostOf(fr.srv)}
			slices.Sort(wantHosts)
			if got := slices.Sorted(slices.Values(stored.Hosts)); !slices.Equal(got, wantHosts) {
				t.Errorf("Store got hosts %v, want %v", got, wantHosts)
			}
		})
	}
}
