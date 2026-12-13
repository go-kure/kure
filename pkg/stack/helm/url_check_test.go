package helm

import (
	"bytes"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"helm.sh/helm/v4/pkg/registry"
)

var errHostNotAllowed = errors.New("host is not allowed")

// urlLog is a URL check that refuses one host and records every URL it is asked
// about.
type urlLog struct {
	refuse string
	mu     sync.Mutex
	urls   []string
}

func (l *urlLog) check(u *url.URL) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.urls = append(l.urls, u.String())
	if u.Host == l.refuse {
		return errHostNotAllowed
	}
	return nil
}

func (l *urlLog) hosts() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	var hosts []string
	for _, s := range l.urls {
		if u, err := url.Parse(s); err == nil {
			hosts = append(hosts, u.Host)
		}
	}
	slices.Sort(hosts)
	return slices.Compact(hosts)
}

// countingServer serves h and counts the connections made to it.
func countingServer(t *testing.T, h http.Handler) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var conns atomic.Int32
	srv := httptest.NewUnstartedServer(h)
	srv.Config.ConnState = func(_ net.Conn, s http.ConnState) {
		if s == http.StateNew {
			conns.Add(1)
		}
	}
	srv.Start()
	t.Cleanup(srv.Close)
	return srv, &conns
}

// chartFiles serves an index naming archiveURL, and the archive itself under
// any other path.
func chartFiles(archive []byte, archiveURL string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/index.yaml" {
			_, _ = w.Write([]byte(minimalIndexYAML("testchart", "0.1.0", archiveURL)))
			return
		}
		_, _ = w.Write(archive)
	}
}

// assertRefused checks that err is the refusal of host, that the refused server
// was never connected to and that the content source was given nothing.
func assertRefused(t *testing.T, err error, host string, conns *atomic.Int32, src *memSource) {
	t.Helper()
	if !errors.Is(err, errHostNotAllowed) {
		t.Fatalf("RenderChart error = %v, want one wrapping the check's error", err)
	}
	if want := "request to host " + host + " refused"; !strings.Contains(err.Error(), want) {
		t.Errorf("error %q does not say %q", err, want)
	}
	if n := conns.Load(); n != 0 {
		t.Errorf("the refused host got %d connections, want 0", n)
	}
	if src != nil && len(src.stores) != 0 {
		t.Errorf("a refused render stored %v", src.stores)
	}
}

// withAndWithoutSource runs f without a content source and with an empty one.
func withAndWithoutSource(t *testing.T, f func(t *testing.T, src *memSource, opts []RenderOption)) {
	t.Helper()
	t.Run("no source", func(t *testing.T) { f(t, nil, nil) })
	t.Run("content source", func(t *testing.T) {
		src := newMemSource()
		f(t, src, []RenderOption{WithContentSource(src)})
	})
}

// A host the check refuses is never connected to in an HTTP repository render,
// wherever the URL that names it comes from.
func TestRenderChart_URLCheck_HTTPRefuses(t *testing.T) {
	archive := buildMinimalChartTar(t, "testchart", "0.1.0")
	cases := map[string]func(repo, other string) http.HandlerFunc{
		"the archive the index names": func(_, other string) http.HandlerFunc {
			return chartFiles(archive, other+"/testchart-0.1.0.tgz")
		},
		"an archive redirect": func(repo, other string) http.HandlerFunc {
			files := chartFiles(archive, repo+"/testchart-0.1.0.tgz")
			return func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/index.yaml" {
					http.Redirect(w, r, other+r.URL.Path, http.StatusFound)
					return
				}
				files(w, r)
			}
		},
		"an index redirect": func(_, other string) http.HandlerFunc {
			return func(w http.ResponseWriter, r *http.Request) {
				http.Redirect(w, r, other+r.URL.Path, http.StatusFound)
			}
		},
		"an oci archive the index names": func(_, other string) http.HandlerFunc {
			return chartFiles(archive, "oci://"+strings.TrimPrefix(other, "http://")+"/charts/testchart:0.1.0")
		},
	}
	for name, repoHandler := range cases {
		t.Run(name, func(t *testing.T) {
			withAndWithoutSource(t, func(t *testing.T, src *memSource, opts []RenderOption) {
				var repo *httptest.Server
				var handler http.HandlerFunc
				repo, _ = countingServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { handler(w, r) }))
				other, conns := countingServer(t, chartFiles(archive, repo.URL+"/testchart-0.1.0.tgz"))
				handler = repoHandler(repo.URL, other.URL)

				log := &urlLog{refuse: hostOf(other)}
				_, err := RenderChart(repo.URL+"/testchart", "0.1.0", nil, append(opts, WithURLCheck(log.check))...)
				assertRefused(t, err, hostOf(other), conns, src)
			})
		})
	}
}

// With every URL allowed an HTTP render is the render without the check, and
// the check is asked about the index, the archive and the redirect target. It
// gets a copy, so changing it changes no request.
func TestRenderChart_URLCheck_HTTPAllows(t *testing.T) {
	archive := buildMinimalChartTar(t, "testchart", "0.1.0")
	store, _ := countingServer(t, chartFiles(archive, ""))
	var repo *httptest.Server
	repo, _ = countingServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/index.yaml" {
			chartFiles(nil, repo.URL+"/download/testchart-0.1.0.tgz")(w, r)
			return
		}
		http.Redirect(w, r, store.URL+"/testchart-0.1.0.tgz", http.StatusFound)
	}))

	want := mustRender(t, repo.URL+"/testchart", "0.1.0")
	log := &urlLog{}
	got := mustRender(t, repo.URL+"/testchart", "0.1.0", WithURLCheck(func(u *url.URL) error {
		err := log.check(u)
		u.Host, u.Path = "invalid.invalid", "/changed"
		return err
	}))
	if !bytes.Equal(got, want) {
		t.Errorf("render with the check differs:\n%s\nwant:\n%s", got, want)
	}
	wantURLs := []string{
		repo.URL + "/index.yaml",
		repo.URL + "/download/testchart-0.1.0.tgz",
		store.URL + "/testchart-0.1.0.tgz",
	}
	if !slices.Equal(log.urls, wantURLs) {
		t.Errorf("check was asked about %v, want %v", log.urls, wantURLs)
	}
}

// ociHosts is a fake registry that challenges for a bearer credential and
// redirects its blobs, so a pull reaches three hosts.
type ociHosts struct {
	registry, realm, store                *httptest.Server
	registryConns, realmConns, storeConns *atomic.Int32
	chartURL                              string
}

func newOCIHosts(t *testing.T) ociHosts {
	t.Helper()
	fr := newFakeRegistry(t, "1")
	var h ociHosts
	h.registry, h.registryConns = countingServer(t, http.HandlerFunc(fr.serve))
	h.realm, h.realmConns = countingServer(t, newFakeTokenService(t).Config.Handler)
	h.store, h.storeConns = countingServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(fr.blobs[strings.TrimPrefix(r.URL.Path, "/")])
	}))
	fr.tokenRealm, fr.blobRedirect = h.realm.URL, h.store.URL
	h.chartURL = "oci://" + hostOf(h.registry) + "/" + fr.repo
	return h
}

// A host the check refuses is never connected to in an OCI pull: the registry,
// the token service it names or a blob redirect.
func TestRenderChart_URLCheck_OCIRefuses(t *testing.T) {
	usePlainHTTPRegistry(t)
	cases := map[string]func(h ociHosts) (*httptest.Server, *atomic.Int32){
		"the registry":      func(h ociHosts) (*httptest.Server, *atomic.Int32) { return h.registry, h.registryConns },
		"the token service": func(h ociHosts) (*httptest.Server, *atomic.Int32) { return h.realm, h.realmConns },
		"a blob redirect":   func(h ociHosts) (*httptest.Server, *atomic.Int32) { return h.store, h.storeConns },
	}
	for name, pick := range cases {
		t.Run(name, func(t *testing.T) {
			withAndWithoutSource(t, func(t *testing.T, src *memSource, opts []RenderOption) {
				h := newOCIHosts(t)
				refused, conns := pick(h)
				log := &urlLog{refuse: hostOf(refused)}
				_, err := RenderChart(h.chartURL, "0.1.0", nil, append(opts, WithURLCheck(log.check))...)
				assertRefused(t, err, hostOf(refused), conns, src)
			})
		})
	}
}

// With every URL allowed an OCI render is the render without the check, and the
// check is asked about all three hosts.
func TestRenderChart_URLCheck_OCIAllows(t *testing.T) {
	usePlainHTTPRegistry(t)
	h := newOCIHosts(t)
	want := mustRender(t, h.chartURL, "0.1.0")
	log := &urlLog{}
	if got := mustRender(t, h.chartURL, "0.1.0", WithURLCheck(log.check)); !bytes.Equal(got, want) {
		t.Errorf("render with the check differs:\n%s\nwant:\n%s", got, want)
	}
	wantHosts := []string{hostOf(h.registry), hostOf(h.realm), hostOf(h.store)}
	slices.Sort(wantHosts)
	if got := log.hosts(); !slices.Equal(got, wantHosts) {
		t.Errorf("check was asked about hosts %v, want %v", got, wantHosts)
	}
}

// Without a check, a content source or a context, the registry client is built
// with no option of the render's.
func TestRenderChart_URLCheck_UnsetAddsNoClientOption(t *testing.T) {
	fr := newFakeRegistry(t, "1")
	orig := newRegistryClient
	t.Cleanup(func() { newRegistryClient = orig })
	var given []int
	newRegistryClient = func(opts ...registry.ClientOption) (*registry.Client, error) {
		given = append(given, len(opts))
		return registry.NewClient(append(opts, registry.ClientOptPlainHTTP(), registry.ClientOptWriter(io.Discard))...)
	}
	mustRender(t, fr.chartURL(), fr.tag)
	mustRender(t, fr.chartURL(), fr.tag, WithURLCheck(nil))
	mustRender(t, fr.chartURL(), fr.tag, WithURLCheck((&urlLog{}).check))
	if want := []int{0, 0, 1}; !slices.Equal(given, want) {
		t.Errorf("render options given to the client = %v, want %v", given, want)
	}
}
