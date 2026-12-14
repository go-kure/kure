//go:build linux

package helm

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// These tests cover a name with two addresses: one the address check refuses,
// and one it allows that never answers, so the request ends first, at the
// caller's deadline or the getter's timeout (go-kure/kure#1464). net/http then
// returns the request's own error and drops the dial's, so the refusal the dial
// met has to be read from the gate. The refused address is private (fd00::1)
// and the allowed one is loopback, the class a test can listen on, so the one
// that stalls is the allowed one. Whichever of the two Go dials first, the
// refused one is asked about before the deadline: at once, or when the
// fallback dial starts, 300 ms in.

// stallName is the name the fake resolver answers for.
const stallName = "stall.example"

// stallDeadline is the deadline of these tests, over the 300 ms after which Go
// dials the second family.
const stallDeadline = time.Second

// stallListener listens on a loopback port whose connections never complete: its
// backlog is 0 and its accept queue is filled, so a further connect has its SYN
// dropped and blocks. It returns the port, and a function that lets the next
// connect complete: its retry, a second after its first SYN, then connects. It
// closes both ends with t.Cleanup.
func stallListener(t *testing.T) (port int, release func()) {
	t.Helper()
	fd, err := syscall.Socket(syscall.AF_INET, syscall.SOCK_STREAM|syscall.SOCK_NONBLOCK, 0)
	if err != nil {
		t.Fatalf("socket: %v", err)
	}
	fds := []int{fd}
	var mu sync.Mutex
	closed := map[int]bool{}
	closeFD := func(f int) {
		mu.Lock()
		defer mu.Unlock()
		if !closed[f] {
			closed[f] = true
			_ = syscall.Close(f)
		}
	}
	t.Cleanup(func() {
		for _, f := range fds {
			closeFD(f)
		}
	})
	if err := syscall.Bind(fd, &syscall.SockaddrInet4{Addr: [4]byte{127, 0, 0, 1}}); err != nil {
		t.Fatalf("bind: %v", err)
	}
	if err := syscall.Listen(fd, 0); err != nil {
		t.Fatalf("listen: %v", err)
	}
	sa, err := syscall.Getsockname(fd)
	if err != nil {
		t.Fatalf("getsockname: %v", err)
	}
	port = sa.(*syscall.SockaddrInet4).Port
	// The queue holds one connection at backlog 0; the second and third
	// connects are the ones that block.
	var blocked []int
	for i := range 3 {
		c, err := syscall.Socket(syscall.AF_INET, syscall.SOCK_STREAM|syscall.SOCK_NONBLOCK, 0)
		if err != nil {
			t.Fatalf("socket: %v", err)
		}
		fds = append(fds, c)
		if i > 0 {
			blocked = append(blocked, c)
		}
		_ = syscall.Connect(c, &syscall.SockaddrInet4{Addr: [4]byte{127, 0, 0, 1}, Port: port})
	}
	var once sync.Once
	release = func() {
		once.Do(func() {
			// The two connects that block stop retrying, and the queued one is
			// taken, so the queue is empty for the next connect to retry into.
			for _, c := range blocked {
				closeFD(c)
			}
			if nfd, _, err := syscall.Accept(fd); err == nil {
				fds = append(fds, nfd)
			}
		})
	}
	return port, release
}

// useStallName makes stallName resolve to fd00::1 and 127.0.0.1 for the rest of
// the test. net.DefaultResolver is one variable for the whole test binary, so a
// test that calls it does not call t.Parallel. Go creates the IPv6 socket before
// it asks the check about the address, so the test needs IPv6 sockets, though no
// IPv6 route; a kernel without them skips it.
func useStallName(t *testing.T) {
	t.Helper()
	probe, err := syscall.Socket(syscall.AF_INET6, syscall.SOCK_STREAM, 0)
	if err != nil {
		t.Skipf("no IPv6 sockets, so fd00::1 never reaches the address check: %v", err)
	}
	_ = syscall.Close(probe)
	previous := net.DefaultResolver
	net.DefaultResolver = &net.Resolver{PreferGo: true, Dial: func(context.Context, string, string) (net.Conn, error) {
		client, server := net.Pipe()
		go serveStallDNS(server)
		return client, nil
	}}
	t.Cleanup(func() { net.DefaultResolver = previous })
}

// serveStallDNS answers the resolver's queries on c, which it reads as a stream
// (a length, then the message): an A query with 127.0.0.1, an AAAA query with
// fd00::1, and a query of any other type with no answer.
func serveStallDNS(c net.Conn) {
	defer func() { _ = c.Close() }()
	for {
		var length [2]byte
		if _, err := io.ReadFull(c, length[:]); err != nil {
			return
		}
		query := make([]byte, binary.BigEndian.Uint16(length[:]))
		if _, err := io.ReadFull(c, query); err != nil {
			return
		}
		end := 12 // the question name ends at its zero byte
		for end < len(query) && query[end] != 0 {
			end += int(query[end]) + 1
		}
		if end+5 > len(query) {
			return
		}
		question := query[12 : end+5] // name, zero byte, type, class
		var answer []byte
		switch binary.BigEndian.Uint16(query[end+1:]) {
		case 1:
			a := netip.MustParseAddr("127.0.0.1").As4()
			answer = append([]byte{0xC0, 0x0C, 0, 1, 0, 1, 0, 0, 0, 60, 0, 4}, a[:]...)
		case 28:
			a := netip.MustParseAddr("fd00::1").As16()
			answer = append([]byte{0xC0, 0x0C, 0, 28, 0, 1, 0, 0, 0, 60, 0, 16}, a[:]...)
		}
		reply := []byte{query[0], query[1], 0x81, 0x80, 0, 1, 0, byte(min(len(answer), 1)), 0, 0, 0, 0}
		reply = append(reply, question...)
		reply = append(reply, answer...)
		if _, err := c.Write(binary.BigEndian.AppendUint16(nil, uint16(len(reply)))); err != nil {
			return
		}
		if _, err := c.Write(reply); err != nil {
			return
		}
	}
}

// allowLoopbackV4 is an address check that allows an IPv4 address and refuses
// any other as CheckPublicAddress does. onRefused, if set, is called when it
// refuses one, with the address and port it refused.
func allowLoopbackV4(onRefused func(netip.AddrPort)) func(string, netip.AddrPort) error {
	return func(_ string, addr netip.AddrPort) error {
		if addr.Addr().Is4() {
			return nil
		}
		err := CheckPublicAddress(addr.Addr())
		if err != nil && onRefused != nil {
			onRefused(addr)
		}
		return err
	}
}

// refusedAt is the text of the refusal of stallName's private address on port.
func refusedAt(port int) string {
	return fmt.Sprintf("connection to host %s at [fd00::1]:%d refused: private address is not public", stallName, port)
}

// stalledDial starts a dial of stallName on port through g and returns a channel
// that carries its result and a cancel. It returns once the dial has met the
// refusal and is blocked on the allowed address.
func stalledDial(t *testing.T, g *requestGate, met <-chan struct{}, port int) (done <-chan error, cancel func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	result := make(chan error, 1)
	go func() {
		conn, err := g.dialContext(net.Dialer{})(ctx, "tcp", net.JoinHostPort(stallName, fmt.Sprint(port)))
		if err == nil {
			_ = conn.Close()
		}
		result <- err
	}()
	select {
	case <-met:
	case <-time.After(5 * time.Second):
		t.Fatal("the refused address was never asked about")
	}
	select {
	case err := <-result:
		t.Fatalf("the dial ended before the test read the gate: %v", err)
	default:
	}
	return result, cancel
}

// metSignal returns an address check that allows IPv4 and refuses the rest, and
// a channel that is closed when it first refuses.
func metSignal() (check func(string, netip.AddrPort) error, met <-chan struct{}) {
	var once sync.Once
	ch := make(chan struct{})
	return allowLoopbackV4(func(netip.AddrPort) { once.Do(func() { close(ch) }) }), ch
}

// While a dial that met a refusal is still blocked on an allowed address, a
// render that failed reports the refusal; one that succeeded does not.
func TestRequestGate_EndReportsTheRefusalOfADialUnderWay(t *testing.T) {
	useStallName(t)
	port, _ := stallListener(t)
	check, met := metSignal()
	g := &requestGate{addressCheck: check}
	done, cancel := stalledDial(t, g, met, port)

	if err := g.end(false); err != nil {
		t.Errorf("end of a render that succeeded = %v, want no refusal", err)
	}
	err := g.end(true)
	if err == nil || !strings.Contains(err.Error(), refusedAt(port)) {
		t.Errorf("end of a render that failed = %v, want %q", err, refusedAt(port))
	}
	cancel()
	if err := <-done; err == nil || !strings.Contains(err.Error(), refusedAt(port)) {
		t.Errorf("the dial ended with %v, want the refusal it met", err)
	}
}

// A dial that connects clears the refusal it met, and only its own: another dial
// still blocked keeps the refusal it met.
func TestRequestGate_ADialThatConnectsClearsOnlyItsOwnRefusal(t *testing.T) {
	useStallName(t)
	blockedPort, _ := stallListener(t)
	laterPort, releaseLater := stallListener(t)
	// The dial of laterPort is let through when it meets its refusal, so it
	// connects after meeting one.
	released := func(addr netip.AddrPort) {
		if int(addr.Port()) == laterPort {
			releaseLater()
		}
	}
	dialLater := func(g *requestGate) {
		t.Helper()
		conn, err := g.dialContext(net.Dialer{})(context.Background(), "tcp", net.JoinHostPort(stallName, fmt.Sprint(laterPort)))
		if err != nil {
			t.Fatalf("a dial of a name with an allowed address: %v", err)
		}
		_ = conn.Close()
	}

	// A dial that connects after it met a refusal leaves none.
	g := &requestGate{addressCheck: allowLoopbackV4(released)}
	dialLater(g)
	if err := g.end(true); err != nil {
		t.Errorf("end after a dial that connected = %v, want no refusal", err)
	}

	// With another dial blocked, the first one connecting leaves that one's refusal.
	check, met := metSignal()
	g = &requestGate{addressCheck: func(host string, addr netip.AddrPort) error {
		released(addr)
		return check(host, addr)
	}}
	laterPort, releaseLater = stallListener(t) // the first one's queue is spent
	done, cancel := stalledDial(t, g, met, blockedPort)
	dialLater(g)
	if err := g.end(true); err == nil || !strings.Contains(err.Error(), refusedAt(blockedPort)) {
		t.Errorf("end with a dial still blocked = %v, want %q", err, refusedAt(blockedPort))
	}
	cancel()
	<-done
}

// requireStalled fails the test when a fetch begun at start ended before its
// deadline: one that ended early did not stall, and the refusal it reports is the
// dial's own error, which the old handling reported as well.
func requireStalled(t *testing.T, start time.Time) {
	t.Helper()
	if elapsed := time.Since(start); elapsed < stallDeadline {
		t.Errorf("the render ended after %v, before its deadline of %v: it did not stall", elapsed, stallDeadline)
	}
}

// requireRefused fails the test unless err is the refusal of stallName's private
// address and no timeout.
func requireRefused(t *testing.T, err error, port int) {
	t.Helper()
	if err == nil {
		t.Fatal("the render of a name that stalls succeeded")
	}
	if errors.Is(err, context.DeadlineExceeded) || strings.Contains(err.Error(), "Client.Timeout") {
		t.Errorf("error %q is a timeout, want the address refusal", err)
	}
	if !strings.Contains(err.Error(), refusedAt(port)) {
		t.Errorf("error %q does not hold the refusal %q", err, refusedAt(port))
	}
}

// A registry pull whose caller's deadline falls before the dial of the allowed
// address ends reports the refusal the dial met, in place of the deadline.
func TestRenderChart_AddressCheck_OCIRefusalSurvivesTheCallersDeadline(t *testing.T) {
	useStallName(t)
	port, _ := stallListener(t)
	ctx, cancel := context.WithTimeout(context.Background(), stallDeadline)
	defer cancel()

	start := time.Now()
	_, err := RenderChart(fmt.Sprintf("oci://%s:%d/charts/testchart", stallName, port), "0.1.0", nil,
		WithContext(ctx), WithAddressCheck(allowLoopbackV4(nil)))
	requireStalled(t, start)
	requireRefused(t, err, port)
}

// An HTTP repository fetch whose client timeout falls before the dial of the
// allowed address ends reports the refusal the dial met, in place of the timeout.
func TestRenderChart_AddressCheck_HTTPRefusalSurvivesTheClientTimeout(t *testing.T) {
	useStallName(t)
	port, _ := stallListener(t)
	previous := getterTimeout
	getterTimeout = stallDeadline
	t.Cleanup(func() { getterTimeout = previous })

	start := time.Now()
	_, err := RenderChart(fmt.Sprintf("http://%s:%d/testchart", stallName, port), "0.1.0", nil,
		WithAddressCheck(allowLoopbackV4(nil)))
	requireStalled(t, start)
	requireRefused(t, err, port)
}

// A timeout after a connection was made is not reported as a refusal: the name's
// allowed address connects, after the dial met the refusal, and never answers.
func TestRenderChart_AddressCheck_ATimeoutAfterAConnectionIsNoRefusal(t *testing.T) {
	useStallName(t)
	port, release := stallListener(t)
	previous := getterTimeout
	// Over the second the connect takes to complete once it is released.
	getterTimeout = 3 * stallDeadline
	t.Cleanup(func() { getterTimeout = previous })

	start := time.Now()
	_, err := RenderChart(fmt.Sprintf("http://%s:%d/testchart", stallName, port), "0.1.0", nil,
		WithAddressCheck(allowLoopbackV4(func(netip.AddrPort) { release() })))
	if elapsed := time.Since(start); elapsed < getterTimeout {
		t.Errorf("the render ended after %v, before the client timeout of %v", elapsed, getterTimeout)
	}
	if err == nil {
		t.Fatal("the render of a server that never answers succeeded")
	}
	if strings.Contains(err.Error(), "refused") {
		t.Errorf("error %q reports a refusal after a connection was made", err)
	}
	if !strings.Contains(err.Error(), "Client.Timeout") {
		t.Errorf("error %q is not the client's timeout", err)
	}
}
