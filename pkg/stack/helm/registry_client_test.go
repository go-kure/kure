package helm

import (
	"context"
	"encoding/base64"
	stderrors "errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"helm.sh/helm/v4/pkg/chart/common"
	"helm.sh/helm/v4/pkg/registry"
	"oras.land/oras-go/v2/registry/remote/auth"

	"github.com/go-kure/kure/pkg/errors"
)

// basicRegistry is a fake registry that asks for basic authentication and
// records the user agent of every request.
type basicRegistry struct {
	fr     *fakeRegistry
	srv    *httptest.Server
	mu     sync.Mutex
	agents []string
}

// newBasicRegistry serves a chart to requests that carry entry, a "name:value"
// pair, and challenges the rest. An empty entry challenges nothing.
func newBasicRegistry(t *testing.T, entry string) *basicRegistry {
	t.Helper()
	br := &basicRegistry{fr: newFakeRegistry(t, "1")}
	br.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		br.mu.Lock()
		br.agents = append(br.agents, r.UserAgent())
		br.mu.Unlock()
		if entry != "" && r.Header.Get("Authorization") != "Basic "+base64.StdEncoding.EncodeToString([]byte(entry)) {
			w.Header().Set("WWW-Authenticate", `Basic realm="fake"`)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		br.fr.serve(w, r)
	}))
	t.Cleanup(br.srv.Close)
	return br
}

// seenAgents returns the user agents recorded so far, each once, and forgets
// them.
func (br *basicRegistry) seenAgents() []string {
	br.mu.Lock()
	defer br.mu.Unlock()
	slices.Sort(br.agents)
	agents := slices.Compact(br.agents)
	br.agents = nil
	return agents
}

// pullPaths renders br's chart through each way kure builds a registry client:
// an oci:// chart URL with and without an option that brings an HTTP client of
// the render's own, and an oci:// archive an HTTP repository's index names.
func (br *basicRegistry) pullPaths(t *testing.T) map[string]func() error {
	t.Helper()
	chartURL := "oci://" + hostOf(br.srv) + "/" + br.fr.repo
	repo, _ := countingServer(t, chartFiles(nil, chartURL+":0.1.0"))
	render := func(url string, opts ...RenderOption) func() error {
		return func() error {
			_, err := RenderChart(url, "0.1.0", nil, opts...)
			return err
		}
	}
	return map[string]func() error{
		"no option":           render(chartURL),
		"context":             render(chartURL, WithContext(context.Background())),
		"index-named archive": render(repo.URL + "/testchart"),
	}
}

// writeRegistryConfig writes a registry config file at path with one basic
// authentication entry, a "name:value" pair, for host.
func writeRegistryConfig(t *testing.T, path, host, entry string) {
	t.Helper()
	data := `{"auths":{"` + host + `":{"auth":"` + base64.StdEncoding.EncodeToString([]byte(entry)) + `"}}}`
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatalf("make config directory: %v", err)
	}
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatalf("write registry config: %v", err)
	}
}

// registryConfigs points Helm's and Docker's registry configs at empty
// directories and returns the paths their config files have there.
func registryConfigs(t *testing.T) (helmConfig, dockerConfig string) {
	t.Helper()
	helmHome, dockerHome := t.TempDir(), t.TempDir()
	t.Setenv("HELM_CONFIG_HOME", helmHome)
	t.Setenv("DOCKER_CONFIG", dockerHome)
	return filepath.Join(helmHome, "registry", "config.json"), filepath.Join(dockerHome, "config.json")
}

// A registry that asks for authentication gets the entry of Helm's registry
// config, and Docker's when Helm's store returns none for the host.
func TestRenderChart_OCI_RegistryConfigs(t *testing.T) {
	const fromHelm, fromDocker = "helm-user:helm-value", "docker-user:docker-value"
	cases := map[string]struct {
		admits     string
		helmHost   bool
		dockerHost bool
		wantErr    bool
	}{
		"Helm's config before Docker's": {admits: fromHelm, helmHost: true, dockerHost: true},
		"Docker's config":               {admits: fromDocker, dockerHost: true},
		// The control: the registry does refuse a request without the entry.
		"neither config": {admits: fromHelm, wantErr: true},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			usePlainHTTPRegistry(t)
			helmConfig, dockerConfig := registryConfigs(t)
			br := newBasicRegistry(t, tc.admits)
			// A file with no entry for the registry names another host, so that
			// it is not read as unconfigured and sent to a credential helper.
			hostOr := func(named bool) string {
				if named {
					return hostOf(br.srv)
				}
				return "other.invalid"
			}
			writeRegistryConfig(t, helmConfig, hostOr(tc.helmHost), fromHelm)
			writeRegistryConfig(t, dockerConfig, hostOr(tc.dockerHost), fromDocker)

			for path, render := range br.pullPaths(t) {
				err := render()
				switch {
				case !tc.wantErr && err != nil:
					t.Errorf("%s: RenderChart: %v", path, err)
				case tc.wantErr && !stderrors.Is(err, auth.ErrBasicCredentialNotFound):
					t.Errorf("%s: RenderChart error = %v, want the registry's challenge unanswered", path, err)
				}
				if len(br.seenAgents()) == 0 {
					t.Errorf("%s: the registry got no request", path)
				}
			}
		})
	}
}

// hostHandlers answers a request with the handler of its host, with no network,
// so that a test can name hosts on any address.
type hostHandlers map[string]http.Handler

func (h hostHandlers) RoundTrip(req *http.Request) (*http.Response, error) {
	handler, ok := h[req.URL.Host]
	if !ok {
		return nil, errors.Errorf("no handler for host %q", req.URL.Host)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	resp := rec.Result()
	resp.Request = req
	return resp, nil
}

// A registry's token realm is used when its address is public, and refused when
// it is private or shared, a redirect of the token request included.
func TestPullClient_TokenRealmAddress(t *testing.T) {
	const registryHost, publicHost = "203.0.113.5", "203.0.113.7"
	cases := map[string]struct {
		realmHost string
		// redirect, when set, is the host the realm redirects the token
		// request to.
		redirect string
		refused  bool
	}{
		"public":                      {realmHost: publicHost},
		"loopback":                    {realmHost: "127.0.0.1", refused: true},
		"IPv6 loopback":               {realmHost: "[::1]", refused: true},
		"link-local":                  {realmHost: "169.254.169.254", refused: true},
		"IPv6 link-local":             {realmHost: "[fe80::1]", refused: true},
		"link-local multicast":        {realmHost: "[ff02::1]", refused: true},
		"flagged link-local group":    {realmHost: "[ff12::1]", refused: true},
		"10.0.0.0/8":                  {realmHost: "10.0.0.1", refused: true},
		"172.16.0.0/12":               {realmHost: "172.16.0.1", refused: true},
		"192.168.0.0/16":              {realmHost: "192.168.0.1", refused: true},
		"100.64.0.0/10":               {realmHost: "100.64.0.1", refused: true},
		"fc00::/7":                    {realmHost: "[fd00::1]", refused: true},
		"public redirecting to 10/8":  {realmHost: publicHost, redirect: "10.0.0.1", refused: true},
		"public redirecting publicly": {realmHost: publicHost, redirect: "203.0.113.9"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			usePlainHTTPRegistry(t)
			fr := newFakeRegistry(t, "1")
			fr.tokenRealm = "http://" + tc.realmHost + "/token"

			tokens := newFakeTokenService(t).Config.Handler
			var asked atomic.Int32
			counted := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				asked.Add(1)
				tokens.ServeHTTP(w, r)
			})
			hosts := hostHandlers{registryHost: http.HandlerFunc(fr.serve), tc.realmHost: counted}
			if tc.redirect != "" {
				hosts[tc.redirect] = counted
				hosts[tc.realmHost] = http.RedirectHandler("http://"+tc.redirect+"/token", http.StatusFound)
			}

			client, err := pullClient(&http.Client{Transport: hosts})
			if err != nil {
				t.Fatalf("pullClient: %v", err)
			}
			_, err = client.Pull(registryHost + "/" + fr.repo + ":0.1.0")
			if !tc.refused {
				if err != nil {
					t.Fatalf("pull: %v", err)
				}
				return
			}
			assertRealmRefused(t, err)
			if n := asked.Load(); n != 0 {
				t.Errorf("the refused token service got %d requests, want 0", n)
			}
		})
	}
}

// assertRealmRefused checks that err is the refusal of a token realm's address.
func assertRealmRefused(t *testing.T, err error) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), "bearer realm host") || !strings.Contains(err.Error(), "blocked prefix") {
		t.Fatalf("error = %v, want the refusal of the token realm's address", err)
	}
}

// Every way kure builds a registry client refuses a private token realm.
func TestRenderChart_OCI_PrivateTokenRealm(t *testing.T) {
	usePlainHTTPRegistry(t)
	br := newBasicRegistry(t, "")
	br.fr.tokenRealm = "http://[fd00::1]/token"
	for path, render := range br.pullPaths(t) {
		t.Run(path, func(t *testing.T) {
			assertRealmRefused(t, render())
		})
	}
}

// A chart is pulled with the user agent a stock Helm registry client sends,
// also when the application has changed the Helm version its templates see.
func TestRenderChart_OCI_UserAgentIsHelms(t *testing.T) {
	built := common.DefaultCapabilities.HelmVersion.Version
	t.Cleanup(func() { common.DefaultCapabilities.HelmVersion.Version = built })
	common.DefaultCapabilities.HelmVersion.Version = "v0.0.0-application"

	usePlainHTTPRegistry(t)
	br := newBasicRegistry(t, "")
	stock, err := registry.NewClient(registry.ClientOptPlainHTTP(), registry.ClientOptWriter(io.Discard))
	if err != nil {
		t.Fatalf("new stock client: %v", err)
	}
	if _, err := stock.Pull(hostOf(br.srv) + "/" + br.fr.repo + ":0.1.0"); err != nil {
		t.Fatalf("pull with the stock client: %v", err)
	}
	want := br.seenAgents()
	if len(want) != 1 || want[0] == "" {
		t.Fatalf("the stock client sent user agents %q, want one", want)
	}

	for path, render := range br.pullPaths(t) {
		if err := render(); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		if got := br.seenAgents(); !slices.Equal(got, want) {
			t.Errorf("%s: user agents = %q, want Helm's %q", path, got, want)
		}
	}
}
