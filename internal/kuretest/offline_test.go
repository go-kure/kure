package kuretest

import (
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
)

// An https request through the refusing proxy, the way the Flux download goes,
// fails with the reason and is recorded.
func TestRefusingProxyNamesTheCause(t *testing.T) {
	proxy, asked := refusingProxy()
	u, err := url.Parse(proxy)
	if err != nil {
		t.Fatal(err)
	}
	// The transport is given the proxy, so the test sets no variable.
	client := &http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(u)}}

	resp, err := client.Get("https://releases.invalid/manifests.tar.gz")
	if err == nil {
		resp.Body.Close()
		t.Fatal("the request succeeded, want it refused")
	}
	if !strings.Contains(err.Error(), offlineRefusal) {
		t.Errorf("error = %v, want it to contain %q", err, offlineRefusal)
	}
	if got, want := asked(), []string{"releases.invalid:443"}; !slices.Equal(got, want) {
		t.Errorf("asked = %v, want %v", got, want)
	}
}
