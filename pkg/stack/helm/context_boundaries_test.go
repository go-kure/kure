package helm

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"oras.land/oras-go/v2/content"
)

// Step boundaries of a stopped render (go-kure/kure#1394): where a step ends
// with a context's stop, RenderChart returns an error that matches the
// context's own, and starts nothing the stop should have prevented.

// cancelOnLookup is a ContentSource whose Lookup cancels the render's context
// and returns its error, as a source that waits for the context does when the
// context ends.
type cancelOnLookup struct{ cancel context.CancelFunc }

func (s cancelOnLookup) Lookup(ctx context.Context, _ ContentKey) (Content, bool, error) {
	s.cancel()
	return Content{}, false, ctx.Err()
}

func (cancelOnLookup) Store(context.Context, ContentKey, Content) error { return nil }

// A context that ends during Lookup is read by the source as a miss, and the
// render must not go on to fetch the repository index: that request has no
// context to stop it with.
func TestRenderChart_WithContext_StoppedDuringHTTPLookupSendsNoRequest(t *testing.T) {
	var requests atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		http.Error(w, "no index here", http.StatusInternalServerError)
	}))
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	out, err := RenderChart(srv.URL+"/testchart", "0.1.0", nil, WithContext(ctx), WithContentSource(cancelOnLookup{cancel}))

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want one matching context.Canceled", err)
	}
	if out != nil {
		t.Errorf("got %d bytes from a stopped render", len(out))
	}
	if n := requests.Load(); n != 0 {
		t.Errorf("a render stopped during the lookup sent %d request(s) to the repository", n)
	}
}

// RenderChartFromArchive checks the context before it loads the archive, so a
// done context wins over what the archive holds: a malformed one returns the
// context's error and not its load error.
func TestRenderChartFromArchive_WithContext_CheckedBeforeTheArchiveLoads(t *testing.T) {
	for name, archive := range map[string][]byte{
		"valid archive":     buildLabelledChartTar(t, "0.1.0"),
		"malformed archive": []byte("these bytes are no chart archive"),
	} {
		t.Run(name, func(t *testing.T) {
			out, err := RenderChartFromArchive(archive, nil, WithContext(cancelledCtx()))
			if !errors.Is(err, context.Canceled) {
				t.Fatalf("error = %v, want one matching context.Canceled", err)
			}
			if out != nil {
				t.Errorf("got %d bytes from a stopped render", len(out))
			}
		})
	}
}

// A registry that has sent the whole declared blob and stalls before the last
// chunk of its chunked response leaves the pull reading to the end of the
// blob. oras-go reads one more byte there, and turns the read error that the
// caller's stop causes into content.ErrTrailingData. The caller still gets
// its own error.
func TestRenderChart_WithContext_StoppedBeforeTheLastChunkOfABlob(t *testing.T) {
	usePlainHTTPRegistry(t)
	chartTar := buildLabelledChartTar(t, "0.1.0")
	manifest, blobs := chartManifest(t, "1", "testchart", "0.1.0", chartTar)
	fr := &fakeRegistry{repo: "charts/testchart", tag: "0.1.0", manifest: manifest, blobs: blobs}
	layerPath := "/v2/" + fr.repo + "/blobs/" + sha256Digest(chartTar)

	fr.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != layerPath {
			fr.serve(w, r)
			return
		}
		// No Content-Length, so the response is chunked: the whole blob goes
		// out and the terminating chunk never does.
		_, _ = w.Write(chartTar)
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	defer fr.srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	stop := make(chan struct{})
	polled := make(chan struct{})
	var reached atomic.Bool
	go func() {
		defer close(polled)
		// Cancel only once the pull is stuck in the extra-byte read of the
		// chart layer, so the stop falls where the test says it does.
		reached.Store(stuckInTrailingDataRead(stop))
		cancel()
	}()
	// Every way out of the test ends the poller first: it reports nothing.
	defer func() {
		close(stop)
		<-polled
	}()

	_, err := RenderChart(fr.chartURL(), fr.tag, nil, WithContext(ctx))

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want one matching context.Canceled", err)
	}
	if errors.Is(err, content.ErrTrailingData) {
		t.Errorf("error %v also names trailing data", err)
	}
	<-polled
	if !reached.Load() {
		t.Errorf("the pull never got stuck in oras-go's check for trailing data, so the stop fell somewhere else")
	}
}

// blockedInTrailingDataCheck reports whether a goroutine is inside oras-go's
// check for trailing data and waiting on the network there, which Go's
// traceback shows as the state "IO wait". The manifest and the config pass
// through the same check, but they come with a length, so the body reader
// answers the byte after the end from that length, with no read on the
// connection: only the chunked chart layer, whose end the registry never
// sends, waits on the network inside it.
//
// The test fails when this never holds, and never skips or passes: a rename of
// ensureEOF in a later oras-go, or a change in how the body is read, shows up
// as that failure, to be read against the new version.
func blockedInTrailingDataCheck() bool {
	buf := make([]byte, 1<<20)
	for _, g := range strings.Split(string(buf[:runtime.Stack(buf, true)]), "\n\n") {
		header, _, _ := strings.Cut(g, "\n")
		if strings.Contains(header, "[IO wait") && strings.Contains(g, "content.ensureEOF") {
			return true
		}
	}
	return false
}

// stuckInTrailingDataRead polls blockedInTrailingDataCheck until it holds, and
// reports whether it did. It gives up after 10 s, or at stop.
func stuckInTrailingDataRead(stop <-chan struct{}) bool {
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); {
		select {
		case <-stop:
			return false
		case <-time.After(20 * time.Millisecond):
		}
		if blockedInTrailingDataCheck() {
			return true
		}
	}
	return false
}

// stopped puts the context's error in place of a trailing-data error only
// when the context is done: with no stop, trailing data is a defect of the
// blob and is returned as it is. With a stop it cannot tell a stopped read
// from real trailing data, since the registry client reports both alike, and
// it reports the stop.
func TestRenderOptions_Stopped_TrailingData(t *testing.T) {
	err := errors.Join(errors.New("pull"), content.ErrTrailingData)

	if got := (renderOptions{ctx: cancelledCtx()}).stopped(err); !errors.Is(got, context.Canceled) {
		t.Errorf("with a done context, got %v, want one matching context.Canceled", got)
	}
	if got := (renderOptions{}).stopped(err); !errors.Is(got, err) {
		t.Errorf("with no context, got %v, want the error as it was", got)
	}
	live, cancel := context.WithCancel(context.Background())
	defer cancel()
	if got := (renderOptions{ctx: live}).stopped(err); !errors.Is(got, err) {
		t.Errorf("with a live context, got %v, want the error as it was", got)
	}
}
