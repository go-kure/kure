package helm

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"testing"
	"time"
)

// Cancellation of a chart render (go-kure/kure#1336): WithContext stops
// RenderChart between its steps and hands the context to the content source
// and to the registry pull.

type helmCtxKey struct{}

// ctxSource is a memSource that records the context each call received.
type ctxSource struct {
	*memSource
	lookupCtx, storeCtx context.Context
}

func (s *ctxSource) Lookup(ctx context.Context, key ContentKey) (Content, bool, error) {
	s.lookupCtx = ctx
	return s.memSource.Lookup(ctx, key)
}

func (s *ctxSource) Store(ctx context.Context, key ContentKey, c Content) error {
	s.storeCtx = ctx
	return s.memSource.Store(ctx, key, c)
}

func cancelledCtx() context.Context {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	return ctx
}

func settleGoroutines(t *testing.T, before int) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for runtime.NumGoroutine() > before {
		if time.Now().After(deadline) {
			buf := make([]byte, 1<<20)
			t.Fatalf("goroutines left running: %d now, %d before\n%s", runtime.NumGoroutine(), before, buf[:runtime.Stack(buf, true)])
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestRenderChart_WithContext_CancelledBeforeAnyRequest(t *testing.T) {
	usePlainHTTPRegistry(t)
	fr := newFakeRegistryWithChart(t, "1", "0.1.0", "0.1.0", buildLabelledChartTar(t, "0.1.0"))

	out, err := RenderChart(fr.chartURL(), fr.tag, nil, WithContext(cancelledCtx()))
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want one matching context.Canceled", err)
	}
	if out != nil {
		t.Errorf("got %d bytes from a cancelled render", len(out))
	}
	if n := fr.requests.Load(); n != 0 {
		t.Errorf("a cancelled render sent %d request(s) to the registry", n)
	}
}

func TestRenderChart_WithContext_CancelledBeforeHTTPDownload(t *testing.T) {
	var requests int
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { requests++ }))
	defer srv.Close()

	_, err := RenderChart(srv.URL+"/testchart", "0.1.0", nil, WithContext(cancelledCtx()))
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want one matching context.Canceled", err)
	}
	if requests != 0 {
		t.Errorf("a cancelled render sent %d request(s) to the repository", requests)
	}
}

func TestRenderChart_WithContext_Deadline(t *testing.T) {
	ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer cancel()
	_, err := RenderChart("oci://registry.invalid/charts/testchart", "0.1.0", nil, WithContext(ctx))
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("error = %v, want one matching context.DeadlineExceeded", err)
	}
}

// A render with WithContext(context.Background()) is the render without it.
func TestRenderChart_WithContext_BackgroundEqualsPlain(t *testing.T) {
	usePlainHTTPRegistry(t)
	fr := newFakeRegistryWithChart(t, "1", "0.1.0", "0.1.0", buildLabelledChartTar(t, "0.1.0"))

	want := mustRender(t, fr.chartURL(), fr.tag)
	got := mustRender(t, fr.chartURL(), fr.tag, WithContext(context.Background()))
	if len(want) == 0 || string(got) != string(want) {
		t.Errorf("WithContext(Background) render differs from the plain one:\n%s\nwant:\n%s", got, want)
	}
}

// The content source is asked, and handed the chart, with the caller's own
// context, not a fresh one.
func TestRenderChart_WithContext_SourceReceivesContext(t *testing.T) {
	usePlainHTTPRegistry(t)
	fr := newFakeRegistryWithChart(t, "1", "0.1.0", "0.1.0", buildLabelledChartTar(t, "0.1.0"))
	src := &ctxSource{memSource: newMemSource()}
	ctx := context.WithValue(context.Background(), helmCtxKey{}, "caller")

	mustRender(t, fr.chartURL(), fr.tag, WithContext(ctx), WithContentSource(src))
	if src.lookupCtx == nil || src.lookupCtx.Value(helmCtxKey{}) != "caller" {
		t.Errorf("Lookup did not receive the caller's context")
	}
	if src.storeCtx == nil || src.storeCtx.Value(helmCtxKey{}) != "caller" {
		t.Errorf("Store did not receive the caller's context")
	}

	// Without WithContext the source still gets a usable, non-nil context.
	plain := &ctxSource{memSource: newMemSource()}
	mustRender(t, fr.chartURL(), fr.tag, WithContentSource(plain))
	if plain.lookupCtx == nil || plain.storeCtx == nil {
		t.Errorf("a source got a nil context without WithContext")
	}
}

// A deadline that expires while a pull is stalled returns an error that
// matches context.DeadlineExceeded, not context.Canceled.
func TestRenderChart_WithContext_DeadlineDuringPull(t *testing.T) {
	usePlainHTTPRegistry(t)
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	chartURL := "oci://" + strings.TrimPrefix(srv.URL, "http://") + "/charts/testchart"

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	_, err := RenderChart(chartURL, "0.1.0", nil, WithContext(ctx))
	close(release)
	srv.Close()

	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("error = %v, want one matching context.DeadlineExceeded", err)
	}
	if errors.Is(err, context.Canceled) {
		t.Errorf("error %v also matches context.Canceled", err)
	}
}

// stopped replaces an error with the context's own only when that error is the
// request stopping: one that wraps context.Canceled or context.DeadlineExceeded.
// An independent failure of the pull, a pinned digest an index does not list
// say, is returned as it is even when the context is done.
func TestRenderOptions_Stopped(t *testing.T) {
	independent := errors.New("pinned digest is not listed by the index")

	done, cancel := context.WithCancel(context.Background())
	cancel()
	expired, cancelExpired := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer cancelExpired()

	for name, tc := range map[string]struct {
		ctx  context.Context
		err  error
		want error
	}{
		"independent error, context done":      {done, independent, independent},
		"independent error, no context":        {nil, independent, independent},
		"request cancelled, context done":      {done, fmt.Errorf("pull: %w", context.Canceled), context.Canceled},
		"request cancelled, deadline expired":  {expired, fmt.Errorf("pull: %w", context.Canceled), context.DeadlineExceeded},
		"request timed out, deadline expired":  {expired, fmt.Errorf("pull: %w", context.DeadlineExceeded), context.DeadlineExceeded},
		"request cancelled, context still ok":  {context.Background(), fmt.Errorf("pull: %w", context.Canceled), context.Canceled},
		"nil error stays nil, context done":    {done, nil, nil},
		"cancel wrapped with others, done ctx": {done, errors.Join(independent, context.Canceled), context.Canceled},
	} {
		t.Run(name, func(t *testing.T) {
			got := renderOptions{ctx: tc.ctx}.stopped(tc.err)
			switch {
			case tc.want == nil:
				if got != nil {
					t.Errorf("stopped = %v, want nil", got)
				}
			case name == "request cancelled, context still ok":
				// The context is not done: the request's own error stays.
				if !errors.Is(got, tc.want) {
					t.Errorf("stopped = %v, want one matching %v", got, tc.want)
				}
			case !errors.Is(got, tc.want):
				t.Errorf("stopped = %v, want one matching %v", got, tc.want)
			case !errors.Is(tc.want, independent) && errors.Is(got, independent):
				t.Errorf("stopped = %v keeps the independent error beside the context's", got)
			}
		})
	}
}

// thirdCheckCtx reports context.Canceled from its third Err call on.
type thirdCheckCtx struct {
	context.Context
	calls int
}

func (c *thirdCheckCtx) Err() error {
	c.calls++
	if c.calls >= 3 {
		return context.Canceled
	}
	return nil
}

// Rendering the templates cannot be stopped, so a context that went done during
// it is reported once it ends: the render returns the context's error and no
// output. The first check (before the archive loads) and the second (before the
// render) pass, the third (after) fires.
func TestRenderChartFromArchive_WithContext_ReportsAStopAfterRendering(t *testing.T) {
	ctx := &thirdCheckCtx{Context: context.Background()}
	out, err := RenderChartFromArchive(buildLabelledChartTar(t, "0.1.0"), nil, WithContext(ctx))
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want one matching context.Canceled", err)
	}
	if out != nil {
		t.Errorf("got %d bytes of output from a render stopped after it ran", len(out))
	}
	if ctx.calls != 3 {
		t.Errorf("the render checked its context %d time(s), want 3 (before the load, before the render, after it)", ctx.calls)
	}
}

// recordingRT is a RoundTripper that serves a fixed body and keeps the request
// it was given.
type recordingRT struct{ req *http.Request }

func (rt *recordingRT) RoundTrip(req *http.Request) (*http.Response, error) {
	rt.req = req
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader("body")), Request: req}, nil
}

// A response read to its end and never closed releases its hold on the
// caller's context: the request context is cancelled and the registration
// with the caller's context is gone.
func TestContextTransport_ReleasesAtEOFWithoutClose(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	base := &recordingRT{}
	tr := &contextTransport{ctx: ctx, base: base}

	req, err := http.NewRequest(http.MethodGet, "http://registry.invalid/v2/", http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	// The body is read to its end and deliberately never closed: that is what
	// the test is about.
	resp, err := tr.RoundTrip(req) //nolint:bodyclose
	if err != nil {
		t.Fatalf("RoundTrip: %v", err)
	}
	if base.req.Context().Err() != nil {
		t.Fatalf("the request context was done before the body was read")
	}
	if _, err := io.ReadAll(resp.Body); err != nil {
		t.Fatalf("read body: %v", err)
	}
	if base.req.Context().Err() == nil {
		t.Errorf("a body read to EOF and not closed still holds its request context")
	}
}

// A registry that never answers is let go of when the caller cancels, and
// nothing of the render keeps running.
func TestRenderChart_WithContext_StopsAStalledPull(t *testing.T) {
	usePlainHTTPRegistry(t)
	before := runtime.NumGoroutine()
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	chartURL := "oci://" + strings.TrimPrefix(srv.URL, "http://") + "/charts/testchart"

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	time.AfterFunc(100*time.Millisecond, cancel)

	start := time.Now()
	_, err := RenderChart(chartURL, "0.1.0", nil, WithContext(ctx))
	took := time.Since(start)
	close(release)
	srv.Close()

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want one matching context.Canceled", err)
	}
	if took > 3*time.Second {
		t.Errorf("stopping took %s", took)
	}
	settleGoroutines(t, before)
}
