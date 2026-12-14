package helm

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

func TestCheckPublicAddress(t *testing.T) {
	cases := map[string][]string{
		// The empty class is a public address.
		"": {
			"1.1.1.1", "8.8.8.8", "100.63.255.255", "100.128.0.0", "172.15.255.255", "172.32.0.0",
			"223.255.255.255", "::ffff:8.8.8.8", "64:ff9b::808:808", "2606:4700:4700::1111", "2001:200::1",
		},
		"unspecified": {"0.0.0.0", "0.1.2.3", "::", "::ffff:0.0.0.0"},
		"loopback":    {"127.0.0.1", "127.255.0.1", "::1", "::ffff:127.0.0.1", "64:ff9b::7f00:1"},
		"private":     {"10.0.0.1", "172.16.0.1", "172.31.255.255", "192.168.1.1", "fc00::1", "fd00::1"},
		"link-local":  {"169.254.169.254", "fe80::1", "fe80::1%eth0", "64:ff9b::a9fe:a9fe"},
		"shared":      {"100.64.0.1", "100.100.100.200"},
		"multicast":   {"224.0.0.1", "239.255.255.255", "ff02::1"},
		"reserved": {
			"192.0.0.8", "192.0.2.1", "192.88.99.1", "198.18.0.1", "198.51.100.1", "203.0.113.1",
			"240.0.0.1", "255.255.255.255", "::7f00:1", "64:ff9b:1::1", "100::1", "2001::1",
			"2001:db8::1", "2002:7f00:1::1", "2d00::1", "2e00::1", "3000::1", "3fff::1", "4000::1", "fec0::1",
		},
	}
	for class, addresses := range cases {
		for _, s := range addresses {
			err := CheckPublicAddress(netip.MustParseAddr(s))
			switch {
			case class == "" && err != nil:
				t.Errorf("CheckPublicAddress(%s) = %v, want nil", s, err)
			case class != "" && (err == nil || !strings.HasPrefix(err.Error(), class+" ")):
				t.Errorf("CheckPublicAddress(%s) = %v, want a %s refusal", s, err, class)
			}
		}
	}
	if CheckPublicAddress(netip.Addr{}) == nil {
		t.Error("CheckPublicAddress of no address = nil, want a refusal")
	}
}

// addrOf is the address srv listens on.
func addrOf(srv *httptest.Server) netip.AddrPort {
	return netip.MustParseAddrPort(srv.Listener.Addr().String())
}

// allowServers is an address check as a caller writes one to allow named
// internal sources: these servers pass, every other address has to be public.
func allowServers(srvs ...*httptest.Server) func(string, netip.AddrPort) error {
	allowed := make(map[netip.AddrPort]bool, len(srvs))
	for _, srv := range srvs {
		allowed[addrOf(srv)] = true
	}
	return func(_ string, addr netip.AddrPort) error {
		if allowed[addr] {
			return nil
		}
		return CheckPublicAddress(addr.Addr())
	}
}

// assertAddressRefused checks that err is the refusal of a connection to the
// loopback server refused, which got none, and that the content source was
// given nothing.
func assertAddressRefused(t *testing.T, err error, refused *httptest.Server, conns *atomic.Int32, src *memSource) {
	t.Helper()
	addr := addrOf(refused).String()
	want := "connection to host 127.0.0.1 at " + addr + " refused: loopback address"
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("RenderChart error = %v, want one saying %q", err, want)
	}
	if n := conns.Load(); n != 0 {
		t.Errorf("the refused server got %d connections, want 0", n)
	}
	if src != nil && len(src.stores) != 0 {
		t.Errorf("a refused render stored %v", src.stores)
	}
}

// An address the check refuses is never connected to in an HTTP repository
// render, wherever the URL that leads there comes from.
func TestRenderChart_AddressCheck_HTTPRefuses(t *testing.T) {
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

				_, err := RenderChart(repo.URL+"/testchart", "0.1.0", nil, append(opts, WithAddressCheck(allowServers(repo)))...)
				assertAddressRefused(t, err, other, conns, src)
			})
		})
	}
	t.Run("the index", func(t *testing.T) {
		withAndWithoutSource(t, func(t *testing.T, src *memSource, opts []RenderOption) {
			repo, conns := countingServer(t, chartFiles(archive, "testchart-0.1.0.tgz"))
			_, err := RenderChart(repo.URL+"/testchart", "0.1.0", nil, append(opts, WithAddressCheck(allowServers()))...)
			assertAddressRefused(t, err, repo, conns, src)
		})
	})
}

// A name is judged by the address it resolves to, and the refusal names both.
func TestRenderChart_AddressCheck_RefusesResolvedName(t *testing.T) {
	repo, conns := countingServer(t, chartFiles(nil, "testchart-0.1.0.tgz"))
	byName := "http://localhost:" + portOf(repo)

	var mu sync.Mutex
	var asked []string
	_, err := RenderChart(byName+"/testchart", "0.1.0", nil, WithAddressCheck(func(host string, addr netip.AddrPort) error {
		mu.Lock()
		defer mu.Unlock()
		asked = append(asked, host)
		if !addr.Addr().IsLoopback() || addr.Port() != addrOf(repo).Port() {
			t.Errorf("check was asked about %v, want a loopback address on the server's port", addr)
		}
		return CheckPublicAddress(addr.Addr())
	}))
	if err == nil || !strings.Contains(err.Error(), "connection to host localhost at ") ||
		!strings.Contains(err.Error(), "refused: loopback address") {
		t.Fatalf("RenderChart error = %v, want the refusal of localhost", err)
	}
	if n := conns.Load(); n != 0 {
		t.Errorf("the server got %d connections, want 0", n)
	}
	if !slices.Contains(asked, "localhost") {
		t.Errorf("check was asked about hosts %v, want the name dialled", asked)
	}
}

// A name with a refused address is still reached at an allowed one. Where
// localhost resolves to 127.0.0.1 only, nothing is refused.
func TestRenderChart_AddressCheck_ReachesAllowedAddressOfName(t *testing.T) {
	repo, _ := countingServer(t, chartFiles(buildMinimalChartTar(t, "testchart", "0.1.0"), "testchart-0.1.0.tgz"))
	want := mustRender(t, repo.URL+"/testchart", "0.1.0")
	got := mustRender(t, "http://localhost:"+portOf(repo)+"/testchart", "0.1.0", WithAddressCheck(allowServers(repo)))
	if !bytes.Equal(got, want) {
		t.Errorf("render by name differs:\n%s\nwant:\n%s", got, want)
	}
}

// A refusal is the render's error when the name's other address fails on its
// own, though the dialer would report that failure.
func TestRenderChart_AddressCheck_RefusalWhereNoAddressAnswers(t *testing.T) {
	gone := httptest.NewServer(http.NotFoundHandler())
	port := portOf(gone)
	gone.Close()

	var asked atomic.Int32
	_, err := RenderChart("http://localhost:"+port+"/testchart", "0.1.0", nil,
		WithAddressCheck(func(string, netip.AddrPort) error {
			if asked.Add(1) == 1 {
				return nil
			}
			return errHostNotAllowed
		}))
	if asked.Load() < 2 {
		t.Skip("localhost resolves to one address here")
	}
	if !errors.Is(err, errHostNotAllowed) {
		t.Fatalf("RenderChart error = %v, want the refusal", err)
	}
}

// A dial Go's transport still has pending when the render ends calls no check
// and connects to nothing.
func TestRequestGate_NoAddressCheckAfterEnd(t *testing.T) {
	srv, conns := countingServer(t, http.NotFoundHandler())
	g := &requestGate{addressCheck: func(string, netip.AddrPort) error {
		t.Error("the check was called after the render ended")
		return nil
	}}
	if err := g.end(false); err != nil {
		t.Fatalf("end = %v, want no refusal", err)
	}
	conn, err := g.dialContext(net.Dialer{})(context.Background(), "tcp", srv.Listener.Addr().String())
	if err == nil {
		_ = conn.Close()
		t.Fatal("a dial after the render ended connected")
	}
	if n := conns.Load(); n != 0 {
		t.Errorf("the server got %d connections, want 0", n)
	}
}

// The transport built for a check keeps base's settings and none of the hooks
// that would get past it.
func TestRequestGate_GuardedTransport(t *testing.T) {
	refuse := func(context.Context, string, string) (net.Conn, error) { return nil, errHostNotAllowed }
	base := &http.Transport{
		DisableKeepAlives:   true,
		MaxIdleConnsPerHost: 7,
		ProxyConnectHeader:  http.Header{"X-Proxy": {"yes"}},
		DialTLSContext:      refuse,
		DialTLS:             func(string, string) (net.Conn, error) { return nil, errHostNotAllowed }, //nolint:staticcheck // the hook under test
		TLSNextProto: map[string]func(string, *tls.Conn) http.RoundTripper{
			"h2": func(string, *tls.Conn) http.RoundTripper { return nil },
		},
	}
	got := (&requestGate{}).guardedTransport(base)
	if !got.DisableKeepAlives || got.MaxIdleConnsPerHost != 7 || got.ProxyConnectHeader.Get("X-Proxy") != "yes" {
		t.Errorf("settings of base are lost: %+v", got)
	}
	if got.DialContext == nil || got.DialTLSContext != nil || got.DialTLS != nil || got.TLSNextProto != nil { //nolint:staticcheck // the hook under test
		t.Errorf("a dial hook of base is kept: %+v", got)
	}

	off := &http.Transport{TLSNextProto: map[string]func(string, *tls.Conn) http.RoundTripper{}}
	if got := (&requestGate{}).guardedTransport(off); got.TLSNextProto == nil {
		t.Error("HTTP/2 turned off in base is turned on")
	}
	if got := (&requestGate{}).guardedTransport(nil); got.Proxy == nil || got.DialContext == nil {
		t.Errorf("without a base transport: %+v, want the environment's proxy and the guarded dialer", got)
	}
}

// A base with TLSNextProto hooks is spoken to with the protocol it had, and no
// hook: HTTP/2 with an "h2" hook, HTTP/1.1 with a nil one, which is off.
func TestRequestGate_GuardedTransportProtocol(t *testing.T) {
	srv := httptest.NewUnstartedServer(http.NotFoundHandler())
	srv.EnableHTTP2 = true
	srv.StartTLS()
	t.Cleanup(srv.Close)
	roots := srv.Client().Transport.(*http.Transport).TLSClientConfig.RootCAs
	hook := func(string, *tls.Conn) http.RoundTripper {
		t.Error("the hook of base was called")
		return nil
	}

	cases := map[string]struct {
		hook    func(string, *tls.Conn) http.RoundTripper
		godebug string
		want    int
	}{
		"an h2 hook":   {hook: hook, want: 2},
		"a nil h2 one": {want: 1},
		// Go then sets up no HTTP/2 of its own, so none may be offered.
		"an h2 hook, Go's HTTP/2 off": {hook: hook, godebug: "http2client=0", want: 1},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Setenv("GODEBUG", tc.godebug)
			base := &http.Transport{
				ForceAttemptHTTP2: true,
				TLSClientConfig:   &tls.Config{RootCAs: roots, NextProtos: []string{"h2", "http/1.1"}},
				TLSNextProto:      map[string]func(string, *tls.Conn) http.RoundTripper{"h2": tc.hook},
			}
			g := &requestGate{addressCheck: func(string, netip.AddrPort) error { return nil }}
			rt := g.guardedTransport(base)
			defer rt.CloseIdleConnections()
			resp, err := (&http.Client{Transport: rt}).Get(srv.URL)
			if err != nil {
				t.Fatalf("Get: %v", err)
			}
			_ = resp.Body.Close()
			if resp.ProtoMajor != tc.want {
				t.Errorf("spoke HTTP/%d, want HTTP/%d", resp.ProtoMajor, tc.want)
			}
		})
	}
}

func portOf(srv *httptest.Server) string {
	_, port, _ := net.SplitHostPort(srv.Listener.Addr().String())
	return port
}

// A refused address of the registry, the token service or a blob redirect gets
// no connection.
func TestRenderChart_AddressCheck_OCIRefuses(t *testing.T) {
	usePlainHTTPRegistry(t)
	cases := []string{"the registry", "the token service", "a blob redirect"}
	for i, name := range cases {
		t.Run(name, func(t *testing.T) {
			withAndWithoutSource(t, func(t *testing.T, src *memSource, opts []RenderOption) {
				h := newOCIHosts(t)
				servers := []*httptest.Server{h.registry, h.realm, h.store}
				conns := []*atomic.Int32{h.registryConns, h.realmConns, h.storeConns}
				allowed := slices.Delete(slices.Clone(servers), i, i+1)
				_, err := RenderChart(h.chartURL, "0.1.0", nil, append(opts, WithAddressCheck(allowServers(allowed...)))...)
				assertAddressRefused(t, err, servers[i], conns[i], src)
			})
		})
	}
}

// With every address allowed a render is the render without the check, on all
// hops of an OCI pull and of an HTTP repository, a URL check beside it.
func TestRenderChart_AddressCheck_Allows(t *testing.T) {
	usePlainHTTPRegistry(t)
	h := newOCIHosts(t)
	want := mustRender(t, h.chartURL, "0.1.0")
	all := allowServers(h.registry, h.realm, h.store)
	if got := mustRender(t, h.chartURL, "0.1.0", WithAddressCheck(all)); !bytes.Equal(got, want) {
		t.Errorf("OCI render with the check differs:\n%s\nwant:\n%s", got, want)
	}

	repo, _ := countingServer(t, chartFiles(buildMinimalChartTar(t, "testchart", "0.1.0"), "testchart-0.1.0.tgz"))
	want = mustRender(t, repo.URL+"/testchart", "0.1.0")
	withAndWithoutSource(t, func(t *testing.T, _ *memSource, opts []RenderOption) {
		log := &urlLog{}
		got := mustRender(t, repo.URL+"/testchart", "0.1.0",
			append(opts, WithURLCheck(log.check), WithAddressCheck(allowServers(repo)))...)
		if !bytes.Equal(got, want) {
			t.Errorf("HTTP render with the checks differs:\n%s\nwant:\n%s", got, want)
		}
		if len(log.hosts()) != 1 {
			t.Errorf("URL check was asked about hosts %v, want the repository's", log.hosts())
		}
	})
}

// Each check refuses on its own when both are set.
func TestRenderChart_AddressCheck_WithURLCheck(t *testing.T) {
	repo, conns := countingServer(t, chartFiles(nil, "testchart-0.1.0.tgz"))
	refuseURL := func(*url.URL) error { return errHostNotAllowed }
	_, err := RenderChart(repo.URL+"/testchart", "0.1.0", nil,
		WithAddressCheck(allowServers(repo)), WithURLCheck(refuseURL))
	assertRefused(t, err, hostOf(repo), conns, nil)

	_, err = RenderChart(repo.URL+"/testchart", "0.1.0", nil,
		WithURLCheck(func(*url.URL) error { return nil }), WithAddressCheck(allowServers()))
	assertAddressRefused(t, err, repo, conns, nil)
}

// The check's own error is in the render's, and a failure that is no refusal is
// not reported as one.
func TestRenderChart_AddressCheck_Errors(t *testing.T) {
	repo, _ := countingServer(t, chartFiles(nil, "testchart-0.1.0.tgz"))
	_, err := RenderChart(repo.URL+"/testchart", "0.1.0", nil,
		WithAddressCheck(func(string, netip.AddrPort) error { return errHostNotAllowed }))
	if !errors.Is(err, errHostNotAllowed) {
		t.Errorf("RenderChart error = %v, want one wrapping the check's error", err)
	}

	gone := httptest.NewServer(http.NotFoundHandler())
	check := allowServers(gone)
	gone.Close()
	_, err = RenderChart(gone.URL+"/testchart", "0.1.0", nil, WithAddressCheck(check))
	if err == nil || strings.Contains(err.Error(), "refused: ") {
		t.Errorf("RenderChart error = %v, want the dial's own failure", err)
	}
}

// A TLS dial hook set on http.DefaultTransport would connect without the
// check, so the registry client built with a check does not use it.
func TestRenderChart_AddressCheck_IgnoresInheritedTLSDialer(t *testing.T) {
	var conns atomic.Int32
	srv := httptest.NewUnstartedServer(http.NotFoundHandler())
	srv.Config.ConnState = func(_ net.Conn, s http.ConnState) {
		if s == http.StateNew {
			conns.Add(1)
		}
	}
	srv.StartTLS()
	t.Cleanup(srv.Close)

	orig := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = orig })
	hooked := orig.(*http.Transport).Clone()
	var hookCalls atomic.Int32
	hooked.DialTLSContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		hookCalls.Add(1)
		return nil, errors.New("the inherited dialer was used")
	}
	http.DefaultTransport = hooked

	_, err := RenderChart("oci://"+srv.Listener.Addr().String()+"/charts/testchart", "0.1.0", nil,
		WithAddressCheck(allowServers()))
	assertAddressRefused(t, err, srv, &conns, nil)
	if n := hookCalls.Load(); n != 0 {
		t.Errorf("the inherited TLS dialer was called %d times, want 0", n)
	}
}
