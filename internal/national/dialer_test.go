package national_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"falafel/internal/config"
	"falafel/internal/national"
	"falafel/internal/secrets"
	"falafel/internal/transport"
	"falafel/internal/worker"
)

// fakeRoundTripper lets tests drive the dialer without using sockets or
// HTTP/1.1's awkward streaming-body behaviour. It records the routing
// header per attempt so assertions can verify that selection happened
// before the request was issued.
type fakeRoundTripper struct {
	mu       sync.Mutex
	requests []recorded
	respond  func(req *http.Request) (*http.Response, error)
}

type recorded struct {
	URL       string
	ReqHost   string
	Authority string // URL-derived host (:authority semantics)
	Token     string
}

func (f *fakeRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	auth := ""
	if req.URL != nil {
		auth = req.URL.Host
	}
	reqHost := req.Host
	if reqHost == "" {
		reqHost = auth
	}
	f.mu.Lock()
	f.requests = append(f.requests, recorded{
		URL:       req.URL.String(),
		ReqHost:   reqHost,
		Authority: auth,
		Token:     req.Header.Get("Falafel-Routing"),
	})
	f.mu.Unlock()
	if f.respond == nil {
		return nil, errors.New("no responder configured")
	}
	return f.respond(req)
}

// echoResponse mimics a worker that sends 200 OK plus the request body
// back as the response body. It is used to exercise the happy path.
func echoResponse(req *http.Request) (*http.Response, error) {
	// In tests we don't actually need the upstream bytes; returning a
	// deterministic body proves the dialer handed us a stream and that
	// post-handoff reads land in the caller.
	return &http.Response{
		StatusCode: http.StatusOK,
		Body:       io.NopCloser(bytes.NewBufferString("tunneled-bytes")),
		Request:    req,
		Header:     make(http.Header),
	}, nil
}

func failResponse(req *http.Request) (*http.Response, error) {
	return &http.Response{
		StatusCode: http.StatusBadGateway,
		Body:       io.NopCloser(strings.NewReader("")),
		Request:    req,
		Header:     make(http.Header),
	}, nil
}

func newDialer(t *testing.T, urls []string, retry config.NationalPreRetry, rt http.RoundTripper) *national.Dialer {
	t.Helper()
	specs := make([]worker.Spec, 0, len(urls))
	for i, u := range urls {
		name := fmt.Sprintf("w%c", rune('a'+i))
		wc := config.WorkerConfig{Name: name, EdgeURL: u}
		ep, err := config.NormalizeNationalWorkerEndpoint(&wc, false, false)
		if err != nil {
			t.Fatalf("normalize worker %s: %v", name, err)
		}
		specs = append(specs, worker.Spec{Name: name, Endpoint: ep})
	}
	pool, err := worker.NewPool(specs, worker.Options{
		Strategy:          worker.StrategyFailover,
		FailureThreshold:  2,
		RecoveryThreshold: 1,
	})
	if err != nil {
		t.Fatalf("pool: %v", err)
	}
	d, err := national.New(national.Options{
		Pool:         pool,
		Secret:       secrets.FromValue("FAKE", "test-secret-do-not-log"),
		Transport:    config.NationalAdvancedTransport{StreamCopyBufferKiB: 32},
		Retry:        retry,
		TokenVersion: 1,
		HTTPClient:   &http.Client{Transport: rt},
	})
	if err != nil {
		t.Fatalf("dialer: %v", err)
	}
	return d
}

func TestNational_DialReturnsStreamFromHealthyWorker(t *testing.T) {
	rt := &fakeRoundTripper{respond: echoResponse}
	d := newDialer(t, []string{"https://worker-a.example/stream"}, config.NationalPreRetry{
		MaxAttempts:       1,
		PerAttemptTimeout: 2 * time.Second,
	}, rt)
	stream, err := d.DialStream(context.Background(), transport.Target{Host: "example.com", Port: 443})
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer stream.Close()
	got, err := io.ReadAll(stream)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if string(got) != "tunneled-bytes" {
		t.Fatalf("expected tunneled-bytes, got %q", got)
	}
	if len(rt.requests) != 1 {
		t.Fatalf("expected one attempt, got %d", len(rt.requests))
	}
	if rt.requests[0].Token == "" {
		t.Fatalf("expected routing token to be set")
	}
	if rt.requests[0].ReqHost != "worker-a.example" {
		t.Fatalf("expected HTTP authority worker-a.example, got %q", rt.requests[0].ReqHost)
	}
	u, err := url.Parse(rt.requests[0].URL)
	if err != nil {
		t.Fatalf("parse request url: %v", err)
	}
	if u.Hostname() == "example.com" {
		t.Fatal("worker stream URL hostname must not be the SOCKS target hostname")
	}
}

func TestNational_PreStreamRetryTriesBackupWorker(t *testing.T) {
	var calls atomic.Int32
	rt := &fakeRoundTripper{respond: func(req *http.Request) (*http.Response, error) {
		n := calls.Add(1)
		if n == 1 {
			return failResponse(req)
		}
		return echoResponse(req)
	}}
	d := newDialer(t, []string{
		"https://worker-a.example/stream",
		"https://worker-b.example/stream",
	}, config.NationalPreRetry{
		MaxAttempts:       2,
		PerAttemptTimeout: 2 * time.Second,
	}, rt)
	stream, err := d.DialStream(context.Background(), transport.Target{Host: "example.com", Port: 443})
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer stream.Close()
	if calls.Load() != 2 {
		t.Fatalf("expected 2 attempts, got %d", calls.Load())
	}
	if !strings.Contains(rt.requests[0].URL, "worker-a.example") {
		t.Fatalf("expected first attempt on worker-a, got %q", rt.requests[0].URL)
	}
	if !strings.Contains(rt.requests[1].URL, "worker-b.example") {
		t.Fatalf("expected second attempt on worker-b, got %q", rt.requests[1].URL)
	}
}

func TestNational_NoRetryAfterStreamHandoff(t *testing.T) {
	var calls atomic.Int32
	rt := &fakeRoundTripper{respond: func(req *http.Request) (*http.Response, error) {
		calls.Add(1)
		// The worker accepts the stream then drops it. The dialer
		// must propagate the resulting read error rather than try
		// another worker.
		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       &flakeyBody{data: []byte("partial"), errAfter: true},
			Request:    req,
			Header:     make(http.Header),
		}, nil
	}}
	d := newDialer(t, []string{
		"https://worker-a.example/stream",
		"https://worker-b.example/stream",
	}, config.NationalPreRetry{
		MaxAttempts:       5,
		PerAttemptTimeout: 2 * time.Second,
	}, rt)
	stream, err := d.DialStream(context.Background(), transport.Target{Host: "example.com", Port: 443})
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer stream.Close()
	buf := make([]byte, 7)
	if n, err := io.ReadFull(stream, buf); err != nil || n != 7 || string(buf) != "partial" {
		t.Fatalf("expected partial chunk, got %q (n=%d, err=%v)", buf, n, err)
	}
	more := make([]byte, 8)
	if _, err := stream.Read(more); err == nil {
		t.Fatal("expected read error after worker hang-up; no retry should mask it")
	}
	if calls.Load() != 1 {
		t.Fatalf("expected exactly one attempt — the dialer must not retry after handoff; got %d", calls.Load())
	}
}

func TestNational_AllUnhealthyFailsCleanly(t *testing.T) {
	rt := &fakeRoundTripper{respond: failResponse}
	d := newDialer(t, []string{"https://worker-a.example/stream"}, config.NationalPreRetry{
		MaxAttempts:       3,
		PerAttemptTimeout: 500 * time.Millisecond,
	}, rt)
	_, err := d.DialStream(context.Background(), transport.Target{Host: "example.com", Port: 443})
	if err == nil {
		t.Fatal("expected dial to fail when all workers are unhealthy")
	}
	if !errors.Is(err, national.ErrRelayRejected) {
		t.Fatalf("expected ErrRelayRejected, got %v", err)
	}
	if strings.Contains(err.Error(), "test-secret-do-not-log") {
		t.Fatalf("error leaked secret material: %v", err)
	}
}

func TestNational_DialPicksOneWorkerThenPinsIt(t *testing.T) {
	rt := &fakeRoundTripper{respond: echoResponse}
	d := newDialer(t, []string{
		"https://worker-a.example/stream",
		"https://worker-b.example/stream",
	}, config.NationalPreRetry{
		MaxAttempts:       3,
		PerAttemptTimeout: time.Second,
	}, rt)
	stream, err := d.DialStream(context.Background(), transport.Target{Host: "example.com", Port: 443})
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer stream.Close()
	if len(rt.requests) != 1 {
		t.Fatalf("expected exactly one HTTP request, got %d", len(rt.requests))
	}
}

func TestNational_ContextCancelStopsRetries(t *testing.T) {
	rt := &fakeRoundTripper{respond: failResponse}
	d := newDialer(t, []string{"https://worker-a.example/stream"}, config.NationalPreRetry{
		MaxAttempts:       100,
		PerAttemptTimeout: time.Second,
	}, rt)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := d.DialStream(ctx, transport.Target{Host: "example.com", Port: 443})
	if err == nil {
		t.Fatal("expected cancellation error")
	}
}

// flakeyBody returns one chunk of data then errors on the next read,
// simulating a worker that establishes the stream then drops out.
type flakeyBody struct {
	mu       sync.Mutex
	data     []byte
	errAfter bool
	sent     bool
}

func (f *flakeyBody) Read(p []byte) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.sent {
		n := copy(p, f.data)
		f.data = f.data[n:]
		if len(f.data) == 0 {
			f.sent = true
		}
		return n, nil
	}
	if f.errAfter {
		return 0, io.ErrUnexpectedEOF
	}
	return 0, io.EOF
}

func (f *flakeyBody) Close() error { return nil }
