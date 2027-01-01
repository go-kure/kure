package helm

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/json"
	stderrors "errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

// quoteJSON returns s as a JSON string, which is also a string of a template.
func quoteJSON(t *testing.T, s string) string {
	t.Helper()
	data, err := json.Marshal(s)
	if err != nil {
		t.Fatalf("marshal %q: %v", s, err)
	}
	return string(data)
}

// buildTemplateChartTar is the archive of a chart, testchart 0.1.0, whose one
// template file holds template.
func buildTemplateChartTar(t *testing.T, template string) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for path, content := range map[string]string{
		"testchart/Chart.yaml":        "apiVersion: v2\nname: testchart\nversion: 0.1.0\n",
		"testchart/templates/cm.yaml": template,
	} {
		if err := tw.WriteHeader(&tar.Header{Name: path, Mode: 0o600, Size: int64(len(content))}); err != nil {
			t.Fatalf("tar header: %v", err)
		}
		if _, err := tw.Write([]byte(content)); err != nil {
			t.Fatalf("tar write: %v", err)
		}
	}
	if err := stderrors.Join(tw.Close(), gz.Close()); err != nil {
		t.Fatalf("close archive: %v", err)
	}
	return buf.Bytes()
}

// tokenRealmText is the whole of a TokenRealmError's own text.
const tokenRealmText = "the registry names a token service on an address, or over a scheme, that kure does not use; " +
	"its name is in the wrapped error"

// assertTokenRealmError checks that err is a *TokenRealmError whose own text is
// the fixed one, with the registry library's words, want, below it.
func assertTokenRealmError(t *testing.T, err error, want ...string) {
	t.Helper()
	var refusal *TokenRealmError
	if !stderrors.As(err, &refusal) {
		t.Fatalf("error = %v, want a *TokenRealmError", err)
	}
	if got := refusal.Error(); got != tokenRealmText {
		t.Errorf("TokenRealmError text = %q, want %q", got, tokenRealmText)
	}
	below := stderrors.Unwrap(refusal)
	if below == nil {
		t.Fatal("TokenRealmError holds no error of the registry library")
	}
	for _, w := range want {
		if !strings.Contains(below.Error(), w) {
			t.Errorf("error below = %q, want it to hold %q", below, w)
		}
	}
}

// assertNoTokenRealmError checks that err is a failure, and no *TokenRealmError.
func assertNoTokenRealmError(t *testing.T, err error) {
	t.Helper()
	var refusal *TokenRealmError
	if err == nil || stderrors.As(err, &refusal) {
		t.Fatalf("error = %v, want a failure that is no *TokenRealmError", err)
	}
}

// A realm refused for its scheme is a TokenRealmError too: plain http for a
// registry contacted over https, in the challenge or on a redirect of the token
// request, and a scheme that is not http or https.
func TestPullChart_TokenRealmScheme(t *testing.T) {
	const registryHost, publicHost = "203.0.113.5", "203.0.113.7"
	cases := map[string]struct {
		realm, redirect, want string
	}{
		"http realm": {realm: "http://" + publicHost + "/token", want: "uses http but registry was contacted over https"},
		"http redirect": {
			realm:    "https://" + publicHost + "/token",
			redirect: "http://" + publicHost + "/token",
			want:     "redirect of token request rejected",
		},
		"other scheme": {realm: "ftp://" + publicHost + "/token", want: "uses unsupported scheme"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			// A token of the developer's own would leave the realm unasked.
			registryConfigs(t)
			fr := newFakeRegistry(t, "1")
			fr.tokenRealm = tc.realm
			hosts := hostHandlers{registryHost: http.HandlerFunc(fr.serve)}
			if tc.redirect != "" {
				hosts[publicHost] = http.RedirectHandler(tc.redirect, http.StatusFound)
			}
			client, err := pullClient(&http.Client{Transport: hosts})
			if err != nil {
				t.Fatalf("pullClient: %v", err)
			}
			_, err = pullChart(client, registryHost+"/"+fr.repo+":0.1.0")
			assertTokenRealmError(t, err, "bearer realm", tc.want)
		})
	}
}

// A 307 redirect to another origin of a token request that carries an identity
// token is refused by the library before it looks at the target, even one on a
// blocked address: an ordinary pull failure.
func TestPullChart_TokenRequestBodyRedirect(t *testing.T) {
	const registryHost, publicHost = "203.0.113.5", "203.0.113.7"
	helmConfig, _ := registryConfigs(t)
	if err := os.MkdirAll(filepath.Dir(helmConfig), 0o700); err != nil {
		t.Fatalf("make config directory: %v", err)
	}
	if err := os.WriteFile(helmConfig, []byte(`{"auths":{"`+registryHost+`":{"identitytoken":"identity"}}}`), 0o600); err != nil {
		t.Fatalf("write registry config: %v", err)
	}
	fr := newFakeRegistry(t, "1")
	fr.tokenRealm = "https://" + publicHost + "/token"
	client, err := pullClient(&http.Client{Transport: hostHandlers{
		registryHost: http.HandlerFunc(fr.serve),
		publicHost:   http.RedirectHandler("http://10.0.0.1/token", http.StatusTemporaryRedirect),
	}})
	if err != nil {
		t.Fatalf("pullClient: %v", err)
	}
	_, err = pullChart(client, registryHost+"/"+fr.repo+":0.1.0")
	assertNoTokenRealmError(t, err)
	if !strings.Contains(err.Error(), "refusing to resend a token request body to another origin") {
		t.Errorf("error = %v, want the library's refusal of the redirected body", err)
	}
}

// The second pull of a render, of an image index's child, returns the type too.
func TestRenderChart_OCI_TokenRealmOnIndexChild(t *testing.T) {
	usePlainHTTPRegistry(t)
	child := chartChild(t, "testchart", "0.1.0")
	fr := newFakeIndexRegistry(t, child)
	childDigest := sha256Digest(child.data)
	doc, err := readManifest(child.data)
	if err != nil {
		t.Fatalf("read child manifest: %v", err)
	}
	layer := doc.Layers[0].Digest
	// The tag's pull fetches the child and then its chart layer, unchallenged.
	// The child's own pull, which asks for it again, is challenged.
	var layerSent atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if layerSent.Load() && strings.HasSuffix(r.URL.Path, "/manifests/"+childDigest) {
			w.Header().Set("WWW-Authenticate", `Bearer realm="http://[fd00::1]/token",service="fake"`)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/blobs/"+layer) {
			layerSent.Store(true)
		}
		fr.serve(w, r)
	}))
	t.Cleanup(srv.Close)

	_, err = RenderChart("oci://"+hostOf(srv)+"/"+fr.repo, fr.tag, nil)
	assertTokenRealmError(t, err, "bearer realm host", "blocked prefix")
	if !strings.Contains(err.Error(), "pull index child "+childDigest) {
		t.Errorf("error = %v, want the child's pull named", err)
	}
	if strings.Contains(err.Error(), "fd00::1") {
		t.Errorf("error = %v, want no address of the realm", err)
	}
}

// Nothing a registry answers or a chart holds makes a TokenRealmError, the
// library's own words included, and neither does a realm that cannot be read.
func TestRenderChart_OCI_NoTokenRealmError(t *testing.T) {
	const words = `bearer realm host "10.0.0.1" is 10.0.0.1, in blocked prefix 10.0.0.0/8`

	t.Run("registry's response body", func(t *testing.T) {
		usePlainHTTPRegistry(t)
		fr := newFakeRegistry(t, "1")
		// The words open the body's error code, and with it the error's text.
		body := `{"errors":[{"code":` + quoteJSON(t, words) + `,"message":` + quoteJSON(t, words) + `}]}`
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/blobs/") {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusForbidden)
				_, _ = w.Write([]byte(body))
				return
			}
			fr.serve(w, r)
		}))
		t.Cleanup(srv.Close)
		_, err := RenderChart("oci://"+hostOf(srv)+"/"+fr.repo, fr.tag, nil)
		assertNoTokenRealmError(t, err)
		if !strings.Contains(err.Error(), "blocked prefix") {
			t.Fatalf("error = %v, want the registry's own words in it", err)
		}
	})

	t.Run("chart template", func(t *testing.T) {
		usePlainHTTPRegistry(t)
		chartTar := buildTemplateChartTar(t, "{{ fail "+quoteJSON(t, words)+" }}")
		fr := newFakeRegistryWithChart(t, "1", "0.1.0", "0.1.0", chartTar)
		_, err := RenderChart(fr.chartURL(), fr.tag, nil)
		assertNoTokenRealmError(t, err)
		if !strings.Contains(err.Error(), "blocked prefix") {
			t.Fatalf("error = %v, want the template's own words in it", err)
		}
	})

	t.Run("unreadable realm", func(t *testing.T) {
		usePlainHTTPRegistry(t)
		fr := newFakeRegistry(t, "1")
		fr.tokenRealm = "http://[::1/token"
		_, err := RenderChart(fr.chartURL(), fr.tag, nil)
		assertNoTokenRealmError(t, err)
		if !strings.Contains(err.Error(), "failed to parse bearer realm") {
			t.Fatalf("error = %v, want the library's parse error", err)
		}
	})
}
