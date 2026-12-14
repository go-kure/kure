package helm

import (
	"context"
	"crypto/tls"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"syscall"
	"time"

	"github.com/go-kure/kure/pkg/errors"
)

// WithAddressCheck lets the caller refuse connections by IP address. check is
// asked at dial time, after name resolution, about each address a chart fetch
// attempts to connect to: host is the name being dialled, without its port, and
// addr the address and port. It covers what WithURLCheck lists: every hop of an
// HTTP repository and of an OCI pull. A connection the check refuses is not
// made. When a dial that met a refusal reaches no address, the render stops and
// RenderChart returns an error that names the host and address and wraps the
// check's error. So does a render that fails for another reason while that dial
// is still under way, a deadline or a cancel say: the request ended before the
// dial did, and the dial had reached no address. A dial that connects clears the
// refusal it met, and only its own: one that another dial still under way met
// stays. A name with
// both a refused and an allowed address is reached at the allowed one. One
// render does not call check concurrently, with itself or with a URL check, and
// does not call it after RenderChart returns. A nil check is no check.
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

// reservedPrefixes are the ranges CheckPublicAddress refuses as "reserved":
// special-purpose ones, and the IPv6 blocks 2d00::/8, 2e00::/7 and 3000::/4.
// An IPv6 address outside the global unicast range is refused as that without
// being listed here.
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
	netip.MustParsePrefix("2d00::/8"),
	netip.MustParsePrefix("2e00::/7"),
	netip.MustParsePrefix("3000::/4"),
}

var (
	thisNetwork   = netip.MustParsePrefix("0.0.0.0/8")
	sharedNetwork = netip.MustParsePrefix("100.64.0.0/10")
	globalIPv6    = netip.MustParsePrefix("2000::/3")
	// nat64 holds an IPv4 address in its last four bytes, which a NAT64
	// gateway connects to.
	nat64 = netip.MustParsePrefix("64:ff9b::/96")
)

// CheckPublicAddress returns nil unless addr is in a class it refuses, and then
// an error naming the class: unspecified, loopback, private, link-local, shared
// (carrier-grade NAT), multicast or reserved. Reserved is a special-purpose
// range, refused whole with the few public addresses some of them hold, or an
// IPv6 address in 2d00::/8, 2e00::/7 or 3000::/4 or outside 2000::/3; other
// unallocated space is not refused. An IPv4-mapped or NAT64 (64:ff9b::/96)
// address is judged by the IPv4 address it holds. A NAT64 prefix of your own
// network is not recognised: refuse it in your check.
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

// askAddress returns nil when the connection to address, an IP and port a dial
// of host is about to connect to, may be made. It puts the dial's first refusal
// in refused.
func (g *requestGate) askAddress(host, address string, refused *error) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.ended {
		return errors.New("connection attempted after the render ended")
	}
	err := g.refusal
	if err == nil {
		addr, parseErr := netip.ParseAddrPort(address)
		if parseErr == nil {
			parseErr = g.addressCheck(host, addr)
		}
		err = errors.Wrapf(parseErr, "connection to host %s at %s refused", host, address)
	}
	if *refused == nil {
		*refused = err
	}
	return err
}

// begin records a dial under way: refused is where it keeps the first refusal
// it meets.
func (g *requestGate) begin(refused *error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.dials = append(g.dials, refused)
}

// finish ends the dial that began with refused. It returns the refusal a dial
// that reached no address met, or nil, and makes it the render's unless the
// render has one. A dial that connected leaves no refusal, and only its own:
// another dial still under way keeps the one it met. A racer of a dial that lost
// to a connection and asks about an address after this sets only refused, which
// nothing reads once the dial is not in dials.
func (g *requestGate) finish(refused *error, connected bool) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if i := slices.Index(g.dials, refused); i >= 0 {
		g.dials = slices.Delete(g.dials, i, i+1)
	}
	if connected {
		return nil
	}
	if g.refusal == nil {
		g.refusal = *refused
	}
	return *refused
}

// dialContext dials as d does, putting every address it is about to connect to
// to the address check. When the dial reaches no address and met a refusal,
// that refusal is the dial's error and the render's. While the dial is under
// way the refusal it met is the render's too, if the render ends before the
// dial does (end).
func (g *requestGate) dialContext(d net.Dialer) func(ctx context.Context, network, addr string) (net.Conn, error) {
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, _, err := net.SplitHostPort(addr)
		if err != nil {
			return nil, errors.Wrapf(err, "dial %s", addr)
		}
		var refused error // guarded by g.mu
		g.begin(&refused)
		dialer := d
		dialer.Control = func(_, address string, _ syscall.RawConn) error {
			return g.askAddress(host, address, &refused)
		}
		conn, err := dialer.DialContext(ctx, network, addr)
		refusal := g.finish(&refused, err == nil)
		if err != nil && refusal != nil {
			return nil, refusal
		}
		return conn, err
	}
}

// guardedTransport is base dialling through the address check: a clone of it
// with DialContext replaced, and without the hooks that would connect or send
// past the check, DialTLSContext, DialTLS and a TLSNextProto that holds any.
func (g *requestGate) guardedTransport(base http.RoundTripper) *http.Transport {
	t, ok := base.(*http.Transport)
	if !ok {
		t = &http.Transport{Proxy: http.ProxyFromEnvironment, ForceAttemptHTTP2: true}
	}
	guarded := t.Clone()
	guarded.DialContext = g.dialContext(net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second})
	guarded.DialTLSContext = nil
	guarded.DialTLS = nil //nolint:staticcheck // deprecated, and still dialled with when set
	// An empty map turns HTTP/2 off and stays. A map with entries holds hooks:
	// an "h2" one turned HTTP/2 on, and without one it was off.
	if len(guarded.TLSNextProto) > 0 {
		if guarded.TLSNextProto["h2"] != nil {
			guarded.TLSNextProto = nil
			guarded.ForceAttemptHTTP2 = true
		} else {
			guarded.TLSNextProto = map[string]func(string, *tls.Conn) http.RoundTripper{}
		}
		// The TLS config may offer a removed hook's protocol. Go's HTTP/2
		// setup, where it runs, offers what it speaks.
		if guarded.TLSClientConfig != nil {
			guarded.TLSClientConfig.NextProtos = nil
		}
	}
	return guarded
}
