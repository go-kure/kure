package kuretest

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
)

// offlineRefusal is the reason the refusing proxy gives. Go's HTTP client
// reports it as the error of the request, so it names the cause and the fix.
const offlineRefusal = "tests run without network: set FluxVersion to fluxcd.GotkVersion or leave it unset"

// RunOffline calls run, a test binary's m.Run, with requests off the host
// refused, and returns the exit code (go-kure/kure#1495). Call it from
// TestMain: a gotk bootstrap that asks for a Flux release other than the
// vendored one then fails instead of downloading it. A request fails the
// binary even when the test ignores its error.
//
// It works through the proxy variables, so it stops the clients that read
// them, the Flux download among them. Loopback is never sent to a proxy.
func RunOffline(run func() int) int {
	proxy, asked := refusingProxy()
	for _, name := range []string{"HTTP_PROXY", "http_proxy", "HTTPS_PROXY", "https_proxy"} {
		if err := os.Setenv(name, proxy); err != nil {
			fmt.Println("kuretest:", err)
			return 1
		}
	}
	for _, name := range []string{"NO_PROXY", "no_proxy"} {
		if err := os.Unsetenv(name); err != nil {
			fmt.Println("kuretest:", err)
			return 1
		}
	}
	code := run()
	if hosts := asked(); len(hosts) > 0 {
		fmt.Printf("FAIL: a test asked the network for %s; %s\n", strings.Join(hosts, ", "), offlineRefusal)
		if code == 0 {
			code = 1
		}
	}
	return code
}

// refusingProxy starts a proxy that refuses every request with
// offlineRefusal. It returns the proxy's URL and a function that lists the
// hosts it was asked for. It serves until the process ends.
func refusingProxy() (string, func() []string) {
	var mu sync.Mutex
	var hosts []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		hosts = append(hosts, r.Host)
		mu.Unlock()
		// Only a hand-written status line carries a reason of our own.
		conn, _, err := http.NewResponseController(w).Hijack()
		if err != nil {
			return
		}
		// The client reads the reply or reports the closed connection: a
		// failed write or close changes nothing here.
		defer func() { _ = conn.Close() }()
		_, _ = fmt.Fprintf(conn, "HTTP/1.1 403 %s\r\nContent-Length: 0\r\nConnection: close\r\n\r\n", offlineRefusal)
	}))
	return srv.URL, func() []string {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(hosts)
	}
}
