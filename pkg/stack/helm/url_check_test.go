package helm

import (
	"bytes"
	"context"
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
	"time"

	"helm.sh/helm/v4/pkg/getter"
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
				var handler atomic.Pointer[http.HandlerFunc]
				repo, _ := countingServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { (*handler.Load())(w, r) }))
				other, conns := countingServer(t, chartFiles(archive, repo.URL+"/testchart-0.1.0.tgz"))
				served := repoHandler(repo.URL, other.URL)
				handler.Store(&served)

				log := &urlLog{refuse: hostOf(other)}
				_, err := RenderChart(repo.URL+"/testchart", "0.1.0", nil, append(opts, WithURLCheck(log.check))...)
				assertRefused(t, err, hostOf(other), conns, src)
			})
		})
	}
}

// The archive URL a repository's index names reaches the check with its scheme,
// so a check that refuses http:// refuses it there.
func TestRenderChart_URLCheck_RefusesPlainHTTPArchiveFromIndex(t *testing.T) {
	other, conns := countingServer(t, chartFiles(buildMinimalChartTar(t, "testchart", "0.1.0"), ""))
	repo, _ := countingServer(t, chartFiles(nil, other.URL+"/testchart-0.1.0.tgz"))
	// The index is served over plain HTTP here, so the check allows it by URL.
	index := repo.URL + "/index.yaml"
	_, err := RenderChart(repo.URL+"/testchart", "0.1.0", nil, WithURLCheck(func(u *url.URL) error {
		if u.String() != index && u.Scheme == "http" {
			return errHostNotAllowed
		}
		return nil
	}))
	assertRefused(t, err, hostOf(other), conns, nil)
}

// With every URL allowed an HTTP render is the render without the check, and
// the check is asked about the index, the archive and the redirect target. It
// gets a copy, so changing it changes no request.
func TestRenderChart_URLCheck_HTTPAllows(t *testing.T) {
	archive := buildMinimalChartTar(t, "testchart", "0.1.0")
	store, _ := countingServer(t, chartFiles(archive, ""))
	var repo *httptest.Server
	repo, _ = countingServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/index.yaml":
			// Relative, so the next URL takes its user from this request's.
			http.Redirect(w, r, "/moved/index.yaml", http.StatusFound)
		case "/moved/index.yaml":
			_, _ = w.Write([]byte(minimalIndexYAML("testchart", "0.1.0", repo.URL+"/download/testchart-0.1.0.tgz")))
		default:
			http.Redirect(w, r, store.URL+"/testchart-0.1.0.tgz", http.StatusFound)
		}
	}))

	want := mustRender(t, repo.URL+"/testchart", "0.1.0")
	log := &urlLog{}
	withUser := strings.Replace(repo.URL, "http://", "http://someone@", 1)
	var users []string
	got := mustRender(t, withUser+"/testchart", "0.1.0", WithURLCheck(func(u *url.URL) error {
		err := log.check(u)
		u.Host, u.Path = "invalid.invalid", "/changed"
		if u.User != nil {
			users = append(users, u.User.Username())
			*u.User = *url.User("changed")
		}
		return err
	}))
	if !bytes.Equal(got, want) {
		t.Errorf("render with the check differs:\n%s\nwant:\n%s", got, want)
	}
	if len(users) == 0 || slices.Contains(users, "changed") {
		t.Errorf("users the check saw = %v, want the chart URL's own on every request", users)
	}
	wantURLs := []string{
		withUser + "/index.yaml",
		withUser + "/moved/index.yaml",
		repo.URL + "/download/testchart-0.1.0.tgz",
		store.URL + "/testchart-0.1.0.tgz",
	}
	if !slices.Equal(log.urls, wantURLs) {
		t.Errorf("check was asked about %v, want %v", log.urls, wantURLs)
	}
}

// An oci:// archive an HTTP repository's index names is pulled with a registry
// client, the check is asked about its requests, and no connection is left open.
func TestRenderChart_URLCheck_HTTPAllowsOCIArchive(t *testing.T) {
	usePlainHTTPRegistry(t)
	fr := newFakeRegistry(t, "1")
	var open atomic.Int32
	named := httptest.NewUnstartedServer(http.HandlerFunc(fr.serve))
	named.Config.ConnState = func(_ net.Conn, s http.ConnState) {
		if s == http.StateNew {
			open.Add(1)
		}
		if s == http.StateClosed {
			open.Add(-1)
		}
	}
	named.Start()
	t.Cleanup(named.Close)
	repo, _ := countingServer(t, chartFiles(nil, "oci://"+hostOf(named)+"/"+fr.repo+":0.1.0"))
	want := mustRender(t, fr.chartURL(), "0.1.0")

	withAndWithoutSource(t, func(t *testing.T, src *memSource, opts []RenderOption) {
		log := &urlLog{}
		got := mustRender(t, repo.URL+"/testchart", "0.1.0", append(opts, WithURLCheck(log.check))...)
		if !bytes.Equal(got, want) {
			t.Errorf("render differs:\n%s\nwant:\n%s", got, want)
		}
		// The server reads the close after the render returns.
		for deadline := time.Now().Add(5 * time.Second); open.Load() != 0; time.Sleep(10 * time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatalf("%d registry connections are still open after the render", open.Load())
			}
		}
		wantHosts := []string{hostOf(repo), hostOf(named)}
		slices.Sort(wantHosts)
		if hosts := log.hosts(); !slices.Equal(hosts, wantHosts) {
			t.Errorf("check was asked about hosts %v, want %v", hosts, wantHosts)
		}
		if src == nil {
			return
		}
		stored := slices.Clone(src.get(ContentKey{Kind: "chart", URL: repo.URL, Chart: "testchart", Version: "0.1.0"}).Hosts)
		slices.Sort(stored)
		if !slices.Equal(stored, wantHosts) {
			t.Errorf("Store got hosts %v, want %v", stored, wantHosts)
		}
	})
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

// A request the OCI client sends again, as it does after a 429, is asked about
// again.
func TestRenderChart_URLCheck_OCIRetry(t *testing.T) {
	usePlainHTTPRegistry(t)
	fr := newFakeRegistry(t, "1")
	var requests atomic.Int32
	srv, _ := countingServer(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	var asked atomic.Int32
	_, err := RenderChart("oci://"+hostOf(srv)+"/"+fr.repo, "0.1.0", nil, WithURLCheck(func(*url.URL) error {
		if asked.Add(1) > 1 {
			return errHostNotAllowed
		}
		return nil
	}))
	if !errors.Is(err, errHostNotAllowed) {
		t.Fatalf("RenderChart error = %v, want the refusal of the second attempt", err)
	}
	if n := requests.Load(); n != 1 {
		t.Errorf("the registry got %d requests, want the one the check allowed", n)
	}
}

// A refusal is final, whatever error the check returns: the client's retries
// send nothing, though the check would now allow them.
func TestRenderChart_URLCheck_OCIRefusalIsFinal(t *testing.T) {
	usePlainHTTPRegistry(t)
	fr := newFakeRegistry(t, "1")
	srv, conns := countingServer(t, http.HandlerFunc(fr.serve))
	var asked atomic.Int32
	// An error ORAS retries.
	refusal := errors.Join(errHostNotAllowed, io.ErrUnexpectedEOF)
	_, err := RenderChart("oci://"+hostOf(srv)+"/"+fr.repo, "0.1.0", nil, WithURLCheck(func(*url.URL) error {
		if asked.Add(1) == 1 {
			return refusal
		}
		return nil
	}))
	if !errors.Is(err, errHostNotAllowed) {
		t.Fatalf("RenderChart error = %v, want the refusal", err)
	}
	if n := conns.Load(); n != 0 {
		t.Errorf("the registry got %d connections, want 0", n)
	}
}

// The render returns the refusal, not the error of a parallel pull that failed
// while the client waited to retry the refused one.
func TestRenderChart_URLCheck_OCIRefusalOverSiblingError(t *testing.T) {
	usePlainHTTPRegistry(t)
	chartTar := buildLabelledChartTar(t, "0.1.0")
	fr := newFakeRegistryWithChart(t, "1", "0.1.0", "0.1.0", chartTar)
	blobs := "/v2/" + fr.repo + "/blobs/"
	layer := blobs + sha256Digest(chartTar)
	refused := make(chan struct{})
	srv, _ := countingServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != layer {
			fr.serve(w, r)
			return
		}
		// The layer fails once the config's pull has been refused.
		select {
		case <-refused:
		case <-time.After(5 * time.Second):
		}
		http.NotFound(w, r)
	}))
	var once sync.Once
	_, err := RenderChart("oci://"+hostOf(srv)+"/"+fr.repo, "0.1.0", nil, WithURLCheck(func(u *url.URL) error {
		if !strings.HasPrefix(u.Path, blobs) || u.Path == layer {
			return nil
		}
		once.Do(func() { close(refused) })
		return errors.Join(errHostNotAllowed, io.ErrUnexpectedEOF)
	}))
	if !errors.Is(err, errHostNotAllowed) {
		t.Fatalf("RenderChart error = %v, want the refusal", err)
	}
}

// The render returns the refusal when the check's error is also the context's.
func TestRenderChart_URLCheck_RefusalUnderDoneContext(t *testing.T) {
	usePlainHTTPRegistry(t)
	fr := newFakeRegistry(t, "1")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	_, err := RenderChart(fr.chartURL(), fr.tag, nil, WithContext(ctx), WithURLCheck(func(*url.URL) error {
		cancel()
		return errors.Join(errHostNotAllowed, context.Canceled)
	}))
	if !errors.Is(err, errHostNotAllowed) || !errors.Is(err, context.Canceled) {
		t.Fatalf("RenderChart error = %v, want the refusal, which is also the context's", err)
	}
}

// An oci:// archive an index names is pulled with a registry client kure builds,
// whatever the render is set up with, so that its root manifest is checked
// (go-kure/kure#1460). Its options are the HTTP client, which carries the
// request timeout Helm's OCI getter gave its own client, and the authorizer
// every client of kure's gets (pullClient). Before that change kure built no
// client for an archive without a check.
func TestRenderChart_URLCheck_OCIArchiveUsesKuresClient(t *testing.T) {
	fr := newFakeRegistry(t, "1")
	repo, _ := countingServer(t, chartFiles(nil, "oci://"+hostOf(fr.srv)+"/"+fr.repo+":0.1.0"))
	orig := newRegistryClient
	t.Cleanup(func() { newRegistryClient = orig })
	var given []int
	newRegistryClient = func(opts ...registry.ClientOption) (*registry.Client, error) {
		given = append(given, len(opts))
		return registry.NewClient(append(opts, registry.ClientOptPlainHTTP(), registry.ClientOptWriter(io.Discard))...)
	}
	mustRender(t, repo.URL+"/testchart", "0.1.0")
	mustRender(t, repo.URL+"/testchart", "0.1.0", WithContentSource(newMemSource()))
	mustRender(t, repo.URL+"/testchart", "0.1.0", WithURLCheck((&urlLog{}).check))
	if want := []int{2, 2, 2}; !slices.Equal(given, want) {
		t.Errorf("options given to the client of each render = %v, want %v", given, want)
	}
}

// The HTTP client of an oci:// archive's pull has the request timeout Helm's OCI
// getter gives its own client, and the transport it is given.
func TestArchiveClient_Timeout(t *testing.T) {
	rt := http.DefaultTransport
	c := archiveClient(rt)
	if want := getter.DefaultHTTPTimeout * time.Second; c.Timeout != want {
		t.Errorf("Timeout = %v, want %v", c.Timeout, want)
	}
	if c.Transport != rt {
		t.Errorf("Transport = %v, want the one given", c.Transport)
	}
}

// Without a URL or address check, a content source or a context, the registry
// client is built with no option of the render's, only the authorizer every
// client of kure's gets (pullClient).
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
	mustRender(t, fr.chartURL(), fr.tag, WithAddressCheck(nil))
	mustRender(t, fr.chartURL(), fr.tag, WithAddressCheck(allowServers(fr.srv)))
	if want := []int{1, 1, 2, 1, 2}; !slices.Equal(given, want) {
		t.Errorf("render options given to the client = %v, want %v", given, want)
	}
}
