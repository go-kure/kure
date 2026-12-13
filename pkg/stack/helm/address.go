package helm

import (
	"context"
	stderrors "errors"
	"net"
	"net/http"
	"net/netip"
	"syscall"
	"time"

	"github.com/go-kure/kure/pkg/errors"
)

// WithAddressCheck lets the caller refuse connections by IP address. check is
// asked at dial time, after name resolution, about each address a chart fetch
// attempts to connect to: host is the name being dialled, without its port, and
// addr the address and port. It covers what WithURLCheck lists: every hop of an
// HTTP repository and of an OCI pull. A connection the check refuses is not
// made; when that fails the request, the render stops and RenderChart returns
// an error that names the host and address and wraps the check's error. A name
// with both a refused and an allowed address is reached at the allowed one.
// One render does not call check concurrently, with itself or with a URL
// check. A nil check is no check.
//
// CheckPublicAddress is a ready policy to call from check; allow an internal
// source by returning nil for it first.
//
// The check does not cover:
//   - The target behind a proxy set in the environment. check sees the proxy.
//   - A Docker credential helper. It makes its own requests.
//   - A chart served from a content source (WithContentSource), and
//     RenderChartFromArchive. Neither makes a request.
//   - An internal service on a public address. Refuse it in check.
//   - A source check allows by host name. It is reached wherever that name
//     resolves.
func WithAddressCheck(check func(host string, addr netip.AddrPort) error) RenderOption {
	return func(o *renderOptions) { o.addressCheck = check }
}

// reservedPrefixes are special-purpose ranges CheckPublicAddress refuses as
// "reserved". An IPv6 address outside the global unicast range is refused as
// that without being listed here.
var reservedPrefixes = []netip.Prefix{
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("192.88.99.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("2001::/23"),
	netip.MustParsePrefix("2001:db8::/32"),
	netip.MustParsePrefix("2002::/16"),
	netip.MustParsePrefix("3fff::/20"),
}

var (
	thisNetwork   = netip.MustParsePrefix("0.0.0.0/8")
	sharedNetwork = netip.MustParsePrefix("100.64.0.0/10")
	globalIPv6    = netip.MustParsePrefix("2000::/3")
	// nat64 holds an IPv4 address in its last four bytes, which a NAT64
	// gateway connects to.
	nat64 = netip.MustParsePrefix("64:ff9b::/96")
)

// CheckPublicAddress returns nil when addr is a public address, and otherwise
// an error naming its class: unspecified, loopback, private, link-local, shared
// (carrier-grade NAT), multicast or reserved. An IPv4-mapped or NAT64
// (64:ff9b::/96) address is judged by the IPv4 address it holds; any other IPv6
// address is public only within 2000::/3.
func CheckPublicAddress(addr netip.Addr) error {
	if class := addressClass(addr); class != "" {
		return errors.Errorf("%s address is not public", class)
	}
	return nil
}

// addressClass is the class CheckPublicAddress refuses addr as, or "".
func addressClass(addr netip.Addr) string {
	// A prefix contains no address with a zone.
	addr = addr.WithZone("").Unmap()
	if nat64.Contains(addr) {
		b := addr.As16()
		addr = netip.AddrFrom4([4]byte(b[12:]))
	}
	switch {
	case !addr.IsValid():
		return "invalid"
	case addr.IsUnspecified() || thisNetwork.Contains(addr):
		return "unspecified"
	case addr.IsLoopback():
		return "loopback"
	case addr.IsPrivate():
		return "private"
	case addr.IsLinkLocalUnicast():
		return "link-local"
	case addr.IsMulticast():
		return "multicast"
	case sharedNetwork.Contains(addr):
		return "shared"
	case addr.Is6() && !globalIPv6.Contains(addr):
		return "reserved"
	}
	for _, p := range reservedPrefixes {
		if p.Contains(addr) {
			return "reserved"
		}
	}
	return ""
}

// addressRefusal marks a dial error as the address check's, so that it is told
// from a failure of the network.
type addressRefusal struct{ error }

func (r *addressRefusal) Unwrap() error { return r.error }

// askAddress returns nil when the connection to address, an IP and port a dial
// of host is about to connect to, may be made.
func (g *requestGate) askAddress(host, address string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.refusal != nil {
		return g.refusal
	}
	addr, err := netip.ParseAddrPort(address)
	if err == nil {
		err = g.addressCheck(host, addr)
	}
	if err != nil {
		return &addressRefusal{errors.Wrapf(err, "connection to host %s at %s refused", host, address)}
	}
	return nil
}

// keep makes err the render's refusal, unless it has one.
func (g *requestGate) keep(err error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.refusal == nil {
		g.refusal = err
	}
}

// dialContext dials as d does, putting every address it is about to connect to
// to the address check. A dial the check failed is the render's refusal; one
// that reached another address of the name is none.
func (g *requestGate) dialContext(d net.Dialer) func(ctx context.Context, network, addr string) (net.Conn, error) {
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, _, err := net.SplitHostPort(addr)
		if err != nil {
			return nil, errors.Wrapf(err, "dial %s", addr)
		}
		dialer := d
		dialer.Control = func(_, address string, _ syscall.RawConn) error {
			return g.askAddress(host, address)
		}
		conn, err := dialer.DialContext(ctx, network, addr)
		if refusal := (*addressRefusal)(nil); stderrors.As(err, &refusal) {
			g.keep(refusal)
		}
		return conn, err
	}
}

// guardedTransport is a transport that dials through the address check, with
// base's proxy, TLS, HTTP/2, idle connection and timeout settings. It is built
// anew rather than cloned: a base cloned from http.DefaultTransport may carry a
// TLS dial hook, which would connect without the check.
func (g *requestGate) guardedTransport(base http.RoundTripper) *http.Transport {
	t, ok := base.(*http.Transport)
	if !ok {
		t = &http.Transport{Proxy: http.ProxyFromEnvironment, ForceAttemptHTTP2: true}
	}
	return &http.Transport{
		Proxy:                 t.Proxy,
		DialContext:           g.dialContext(net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second}),
		TLSClientConfig:       t.TLSClientConfig.Clone(),
		ForceAttemptHTTP2:     t.ForceAttemptHTTP2,
		MaxIdleConns:          t.MaxIdleConns,
		IdleConnTimeout:       t.IdleConnTimeout,
		TLSHandshakeTimeout:   t.TLSHandshakeTimeout,
		ResponseHeaderTimeout: t.ResponseHeaderTimeout,
		ExpectContinueTimeout: t.ExpectContinueTimeout,
	}
}
