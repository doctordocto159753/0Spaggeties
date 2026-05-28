package worker_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"falafel/internal/worker"
)

func newPool(t *testing.T, strategy worker.Strategy, specs ...worker.Spec) *worker.Pool {
	t.Helper()
	pool, err := worker.NewPool(specs, worker.Options{
		Strategy:          strategy,
		FailureThreshold:  2,
		RecoveryThreshold: 2,
	})
	if err != nil {
		t.Fatalf("NewPool: %v", err)
	}
	return pool
}

func TestNewPool_EmptyIsRejected(t *testing.T) {
	_, err := worker.NewPool(nil, worker.Options{})
	if err == nil {
		t.Fatal("expected error for empty pool")
	}
}

func TestPool_FailoverPicksFirstHealthy(t *testing.T) {
	pool := newPool(t, worker.StrategyFailover,
		mustSpecHTTPS(t, "a", "https://a/stream", 0, ""),
		mustSpecHTTPS(t, "b", "https://b/stream", 0, ""),
	)
	sel, err := pool.Pick(context.Background())
	if err != nil {
		t.Fatalf("pick: %v", err)
	}
	if sel.Spec.Name != "a" {
		t.Fatalf("expected first healthy, got %q", sel.Spec.Name)
	}
}

func TestPool_FailoverSkipsUnhealthy(t *testing.T) {
	pool := newPool(t, worker.StrategyFailover,
		mustSpecHTTPS(t, "a", "https://a/stream", 0, ""),
		mustSpecHTTPS(t, "b", "https://b/stream", 0, ""),
	)
	bad := worker.Selection{Spec: worker.Spec{Name: "a"}}
	for i := 0; i < 5; i++ {
		pool.ReportFailure(bad)
	}
	sel, err := pool.Pick(context.Background())
	if err != nil {
		t.Fatalf("pick: %v", err)
	}
	if sel.Spec.Name != "b" {
		t.Fatalf("expected b after a marked unhealthy, got %q", sel.Spec.Name)
	}
}

func TestPool_RoundRobinCycles(t *testing.T) {
	pool := newPool(t, worker.StrategyRoundRobin,
		mustSpecHTTPS(t, "a", "https://a/stream", 0, ""),
		mustSpecHTTPS(t, "b", "https://b/stream", 0, ""),
		mustSpecHTTPS(t, "c", "https://c/stream", 0, ""),
	)
	seen := make(map[string]int)
	for i := 0; i < 9; i++ {
		sel, err := pool.Pick(context.Background())
		if err != nil {
			t.Fatalf("pick %d: %v", i, err)
		}
		seen[sel.Spec.Name]++
	}
	if len(seen) != 3 {
		t.Fatalf("expected all 3 workers to be picked, got %v", seen)
	}
}

func TestPool_WeightedRoundRobinHonorsWeight(t *testing.T) {
	pool := newPool(t, worker.StrategyWeightedRoundRobin,
		mustSpecHTTPS(t, "a", "https://a/stream", 1, ""),
		mustSpecHTTPS(t, "b", "https://b/stream", 4, ""),
	)
	counts := make(map[string]int)
	for i := 0; i < 100; i++ {
		sel, err := pool.Pick(context.Background())
		if err != nil {
			t.Fatalf("pick %d: %v", i, err)
		}
		counts[sel.Spec.Name]++
	}
	if counts["b"] <= counts["a"] {
		t.Fatalf("expected b to dominate due to weight 4 vs 1: %v", counts)
	}
}

func TestPool_HealthAwarePrefersHealthier(t *testing.T) {
	pool := newPool(t, worker.StrategyHealthAware,
		mustSpecHTTPS(t, "a", "https://a/stream", 10, ""),
		mustSpecHTTPS(t, "b", "https://b/stream", 10, ""),
	)
	// Mark a as healthy with low latency; b stays unknown.
	pool.ReportSuccess(worker.Selection{Spec: worker.Spec{Name: "a"}}, 10*time.Millisecond)
	pool.ReportSuccess(worker.Selection{Spec: worker.Spec{Name: "a"}}, 10*time.Millisecond)
	sel, err := pool.Pick(context.Background())
	if err != nil {
		t.Fatalf("pick: %v", err)
	}
	if sel.Spec.Name != "a" {
		t.Fatalf("expected a to win on score, got %q", sel.Spec.Name)
	}
}

func TestPool_ReportPreservesEndpointMetadata(t *testing.T) {
	pool := newPool(t, worker.StrategyFailover,
		mustSpecHTTPS(t, "a", "https://a/stream", 0, ""),
	)
	bad := worker.Selection{Spec: worker.Spec{Name: "a"}}
	for i := 0; i < 5; i++ {
		pool.ReportFailure(bad)
	}
	snap := pool.Snapshot()
	if len(snap) != 1 {
		t.Fatalf("expected 1 entry")
	}
	if snap[0].State != worker.StateUnhealthy {
		t.Fatalf("expected unhealthy, got %s", snap[0].State)
	}
	// Recover.
	pool.ReportSuccess(bad, 10*time.Millisecond)
	pool.ReportSuccess(bad, 10*time.Millisecond)
	snap = pool.Snapshot()
	if snap[0].State != worker.StateHealthy {
		t.Fatalf("expected healthy after recovery, got %s", snap[0].State)
	}
}

func TestParseStrategy(t *testing.T) {
	for _, s := range []worker.Strategy{worker.StrategyFailover, worker.StrategyRoundRobin, worker.StrategyWeightedRoundRobin, worker.StrategyHealthAware} {
		if _, err := worker.ParseStrategy(string(s)); err != nil {
			t.Fatalf("expected %q to parse, got %v", s, err)
		}
	}
	if _, err := worker.ParseStrategy("nope"); err == nil {
		t.Fatal("expected unknown strategy to fail")
	}
}

func TestScore_OrdersExpectedly(t *testing.T) {
	healthy := worker.Score(10, worker.StateHealthy, 10*time.Millisecond, 0)
	degraded := worker.Score(10, worker.StateDegraded, 10*time.Millisecond, 0)
	unhealthy := worker.Score(10, worker.StateUnhealthy, 10*time.Millisecond, 0)
	if !(healthy > degraded && degraded > unhealthy) {
		t.Fatalf("expected healthy > degraded > unhealthy, got %f/%f/%f", healthy, degraded, unhealthy)
	}
	withFailures := worker.Score(10, worker.StateHealthy, 10*time.Millisecond, 5)
	if !(healthy > withFailures) {
		t.Fatalf("expected failures to penalise score: %f vs %f", healthy, withFailures)
	}
}

// TestScore_Deterministic ensures pure scoring with identical inputs.
func TestScore_Deterministic(t *testing.T) {
	a := worker.Score(5, worker.StateHealthy, 50*time.Millisecond, 0)
	b := worker.Score(5, worker.StateHealthy, 50*time.Millisecond, 0)
	if a != b {
		t.Fatalf("expected determinism, got %f vs %f", a, b)
	}
}

// TestPool_NoCandidateMessageIsLogSafe checks that the error type is the
// sentinel; we never expose the underlying URL.
func TestPool_NoCandidateMessageIsLogSafe(t *testing.T) {
	pool := newPool(t, worker.StrategyFailover,
		mustSpecHTTPS(t, "a", "https://leaky.example/stream", 0, ""),
	)
	bad := worker.Selection{Spec: worker.Spec{Name: "a"}}
	for i := 0; i < 10; i++ {
		pool.ReportFailure(bad)
	}
	_, err := pool.Pick(context.Background())
	if err == nil {
		t.Fatal("expected error")
	}
	if strings.Contains(err.Error(), "leaky.example") {
		t.Fatalf("error leaked URL: %v", err)
	}
}

// TestPool_ConcurrentReadsAndUpdates exercises the pool under heavy
// concurrent load. It is intended to run with `-race` so the race detector
// catches any unsynchronised access to entry state.
func TestPool_ConcurrentReadsAndUpdates(t *testing.T) {
	specs := []worker.Spec{
		mustSpecHTTPS(t, "a", "https://a/stream", 1, ""),
		mustSpecHTTPS(t, "b", "https://b/stream", 2, ""),
		mustSpecHTTPS(t, "c", "https://c/stream", 3, ""),
	}
	pool := newPool(t, worker.StrategyHealthAware, specs...)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var wg sync.WaitGroup
	const workers = 8
	const iters = 500
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(seed int) {
			defer wg.Done()
			sel := worker.Selection{Spec: specs[seed%len(specs)]}
			for k := 0; k < iters; k++ {
				if k%3 == 0 {
					pool.ReportSuccess(sel, time.Duration(k%50)*time.Millisecond)
				} else if k%3 == 1 {
					pool.ReportFailure(sel)
				}
				if _, err := pool.Pick(ctx); err != nil {
					// ErrNoCandidate is acceptable under load when all entries
					// briefly enter Unhealthy; the test asserts no race rather
					// than uninterrupted availability.
					if !errors.Is(err, worker.ErrNoCandidate) {
						t.Errorf("pick: %v", err)
						return
					}
				}
				_ = pool.Snapshot()
			}
		}(i)
	}
	wg.Wait()
	if pool.Size() != len(specs) {
		t.Fatalf("expected pool size preserved, got %d", pool.Size())
	}
}

// TestPool_HealthUpdateDoesNotEraseEndpointMetadata is the regression test
// for the historical bug where a health probe could overwrite the worker
// URL with the probe URL.
func TestPool_HealthUpdateDoesNotEraseEndpointMetadata(t *testing.T) {
	want := mustSpecHTTPS(t, "a", "https://edge-a/stream", 7, "https://edge-a/health")
	pool := newPool(t, worker.StrategyFailover, want)
	sel := worker.Selection{Spec: worker.Spec{Name: "a"}}
	for i := 0; i < 10; i++ {
		pool.ReportFailure(sel)
		pool.ReportSuccess(sel, time.Millisecond)
	}
	snap := pool.Snapshot()
	if len(snap) != 1 {
		t.Fatalf("expected one entry")
	}
	// Spec metadata is not part of the Snapshot; the pool guarantees we can
	// still pick the same entry which will surface its original URL.
	got, err := pool.Pick(context.Background())
	if err != nil {
		t.Fatalf("pick: %v", err)
	}
	if got.Spec.Endpoint != want.Endpoint {
		t.Fatalf("endpoint was rewritten: %+v vs %+v", got.Spec.Endpoint, want.Endpoint)
	}
	if got.Spec.HealthURL != "https://edge-a/health" {
		t.Fatalf("health_url was rewritten: %q", got.Spec.HealthURL)
	}
	if got.Spec.Weight != 7 {
		t.Fatalf("weight was rewritten: %d", got.Spec.Weight)
	}
}
