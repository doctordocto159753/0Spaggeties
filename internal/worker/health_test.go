package worker_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"falafel/internal/worker"
)

func TestHTTPHealthProbe_2xxWithOkBodyPasses(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()
	p := worker.NewHTTPHealthProbe(time.Second)
	if _, err := p.Probe(context.Background(), srv.URL); err != nil {
		t.Fatalf("expected success, got %v", err)
	}
}

func TestHTTPHealthProbe_2xxWithWrongBodyFails(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("not-ok"))
	}))
	defer srv.Close()
	p := worker.NewHTTPHealthProbe(time.Second)
	if _, err := p.Probe(context.Background(), srv.URL); err == nil {
		t.Fatal("expected wrong body to fail")
	}
}

func TestHTTPHealthProbe_RejectsNon2xx(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()
	p := worker.NewHTTPHealthProbe(time.Second)
	if _, err := p.Probe(context.Background(), srv.URL); err == nil {
		t.Fatal("expected 503 to fail")
	}
}

func TestHTTPHealthProbe_ContextCancellationStopsRequest(t *testing.T) {
	ready := make(chan struct{})
	hang := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(ready)
		<-hang
	}))
	defer func() {
		close(hang)
		srv.Close()
	}()
	p := worker.NewHTTPHealthProbe(5 * time.Second)
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		<-ready
		cancel()
	}()
	if _, err := p.Probe(ctx, srv.URL); err == nil {
		t.Fatal("expected context cancellation to surface as error")
	}
}

// fakeProbe simulates a deterministic probe so we can drive the loop
// without sockets.
type fakeProbe struct {
	mu      sync.Mutex
	calls   int
	respond func(target string) (time.Duration, error)
}

func (f *fakeProbe) Probe(ctx context.Context, target string) (time.Duration, error) {
	f.mu.Lock()
	f.calls++
	f.mu.Unlock()
	if f.respond == nil {
		return time.Millisecond, nil
	}
	return f.respond(target)
}

func TestHealthLoop_StopsOnContextCancel(t *testing.T) {
	pool, err := worker.NewPool([]worker.Spec{
		mustSpecHTTPS(t, "a", "https://a/stream", 0, "https://a/health"),
	}, worker.Options{Strategy: worker.StrategyFailover})
	if err != nil {
		t.Fatalf("new pool: %v", err)
	}
	probe := &fakeProbe{}
	loop := &worker.HealthLoop{
		Pool:     pool,
		Probe:    probe,
		Interval: 10 * time.Millisecond,
	}
	ctx, cancel := context.WithCancel(context.Background())
	startGoroutines := runtime.NumGoroutine()
	done := make(chan struct{})
	go func() {
		loop.Run(ctx)
		close(done)
	}()
	time.Sleep(50 * time.Millisecond)
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("health loop did not exit after context cancel")
	}
	// Allow the runtime to reclaim probe goroutines spawned per tick.
	deadline := time.Now().Add(time.Second)
	for runtime.NumGoroutine() > startGoroutines+1 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if probe.calls == 0 {
		t.Fatalf("expected probe to run at least once")
	}
}

func TestHealthLoop_FailedProbesMarkWorkerDegraded(t *testing.T) {
	pool, err := worker.NewPool([]worker.Spec{
		mustSpecHTTPS(t, "a", "https://a/stream", 0, "https://a/health"),
	}, worker.Options{
		Strategy:          worker.StrategyFailover,
		FailureThreshold:  2,
		RecoveryThreshold: 1,
	})
	if err != nil {
		t.Fatalf("new pool: %v", err)
	}
	var failing atomic.Bool
	failing.Store(true)
	probe := &fakeProbe{respond: func(target string) (time.Duration, error) {
		if failing.Load() {
			return 0, http.ErrServerClosed
		}
		return time.Millisecond, nil
	}}
	loop := &worker.HealthLoop{
		Pool:     pool,
		Probe:    probe,
		Interval: 5 * time.Millisecond,
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go loop.Run(ctx)
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		snap := pool.Snapshot()
		if len(snap) == 1 && snap[0].State == worker.StateUnhealthy {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if got := pool.Snapshot()[0].State; got != worker.StateUnhealthy {
		t.Fatalf("expected eventual Unhealthy, got %s", got)
	}
	failing.Store(false)
	deadline = time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		snap := pool.Snapshot()
		if len(snap) == 1 && snap[0].State == worker.StateHealthy {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if got := pool.Snapshot()[0].State; got != worker.StateHealthy {
		t.Fatalf("expected recovery to Healthy, got %s", got)
	}
}
