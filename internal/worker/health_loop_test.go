package worker

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

type scriptedProbe struct {
	mu      sync.Mutex
	targets []string
	results []error
}

func (p *scriptedProbe) Probe(_ context.Context, target string) (time.Duration, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.targets = append(p.targets, target)
	if len(p.results) == 0 {
		return 5 * time.Millisecond, nil
	}
	err := p.results[0]
	p.results = p.results[1:]
	return 5 * time.Millisecond, err
}

func (p *scriptedProbe) Targets() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]string, len(p.targets))
	copy(out, p.targets)
	return out
}

func TestHealthLoop_PrefersHealthURL(t *testing.T) {
	streamEP := EndpointIdentity{
		DialAddr:      "edge.example:443",
		TLSServerName: "edge.example",
		HTTPAuthority: "edge.example",
		StreamPath:    "/stream",
		UseHTTPS:      true,
	}
	pool, err := NewPool([]Spec{
		{
			Name:      "w1",
			Endpoint:  streamEP,
			HealthURL: "https://edge.example/healthz",
		},
	}, Options{Strategy: StrategyFailover, FailureThreshold: 1, RecoveryThreshold: 1})
	if err != nil {
		t.Fatalf("NewPool: %v", err)
	}
	probe := &scriptedProbe{}
	loop := &HealthLoop{
		Pool:     pool,
		Probe:    probe,
		Interval: time.Hour,
	}
	loop.tick(context.Background())
	targets := probe.Targets()
	if len(targets) != 1 || targets[0] != "https://edge.example/healthz" {
		t.Fatalf("expected health URL target, got %v", targets)
	}
}

func TestHealthLoop_UnknownStartupThenHealthyAfterThreshold(t *testing.T) {
	streamEP := EndpointIdentity{
		DialAddr:      "edge.example:443",
		TLSServerName: "edge.example",
		HTTPAuthority: "edge.example",
		StreamPath:    "/stream",
		UseHTTPS:      true,
	}
	pool, err := NewPool([]Spec{
		{Name: "w1", Endpoint: streamEP, HealthURL: "https://edge.example/health"},
	}, Options{Strategy: StrategyFailover, FailureThreshold: 1, RecoveryThreshold: 2})
	if err != nil {
		t.Fatalf("NewPool: %v", err)
	}
	probe := &scriptedProbe{}
	loop := &HealthLoop{Pool: pool, Probe: probe}

	loop.tick(context.Background())
	snap := pool.Snapshot()
	if got := snap[0].State; got != StateUnknown {
		t.Fatalf("expected startup to remain unknown after one success, got %s", got)
	}

	loop.tick(context.Background())
	snap = pool.Snapshot()
	if got := snap[0].State; got != StateHealthy {
		t.Fatalf("expected healthy after recovery threshold, got %s", got)
	}
}

func TestHealthLoop_DegradedAndUnhealthyTransitions(t *testing.T) {
	streamEP := EndpointIdentity{
		DialAddr:      "edge.example:443",
		TLSServerName: "edge.example",
		HTTPAuthority: "edge.example",
		StreamPath:    "/stream",
		UseHTTPS:      true,
	}
	pool, err := NewPool([]Spec{
		{Name: "w1", Endpoint: streamEP, HealthURL: "https://edge.example/health"},
	}, Options{Strategy: StrategyFailover, FailureThreshold: 1, RecoveryThreshold: 2})
	if err != nil {
		t.Fatalf("NewPool: %v", err)
	}
	probe := &scriptedProbe{
		results: []error{
			errors.New("boom-1"),
			errors.New("boom-2"),
			nil,
			nil,
		},
	}
	loop := &HealthLoop{Pool: pool, Probe: probe}

	loop.tick(context.Background())
	if got := pool.Snapshot()[0].State; got != StateDegraded {
		t.Fatalf("expected degraded after first failure, got %s", got)
	}

	loop.tick(context.Background())
	if got := pool.Snapshot()[0].State; got != StateUnhealthy {
		t.Fatalf("expected unhealthy after second failure, got %s", got)
	}

	loop.tick(context.Background())
	if got := pool.Snapshot()[0].State; got != StateUnhealthy {
		t.Fatalf("expected still unhealthy after one recovery success, got %s", got)
	}

	loop.tick(context.Background())
	if got := pool.Snapshot()[0].State; got != StateHealthy {
		t.Fatalf("expected healthy after recovery threshold met, got %s", got)
	}
}
