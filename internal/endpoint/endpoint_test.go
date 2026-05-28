package endpoint

import (
	"context"
	"testing"
	"time"
)

func TestEndpointFailureTriggersCooldown(t *testing.T) {
	cfg := DefaultRotationConfig()
	cfg.Cooldown = time.Minute
	cfg.FailureThreshold = 1
	pool, err := NewPool([]Endpoint{{Name: "a"}}, cfg)
	if err != nil {
		t.Fatal(err)
	}
	pool.Report("a", Result{Kind: ResultNetworkTimeout})
	if got := pool.State("a"); got != StateCooldown {
		t.Fatalf("expected cooldown, got %s", got)
	}
	if _, err := pool.Pick(context.Background(), "s2"); err == nil {
		t.Fatal("expected cooldown endpoint to be skipped")
	}
}

func TestPolicyDeniedDoesNotDegradeEndpoint(t *testing.T) {
	pool, err := NewPool([]Endpoint{{Name: "a"}}, DefaultRotationConfig())
	if err != nil {
		t.Fatal(err)
	}
	pool.Report("a", Result{Kind: ResultPolicyDenied})
	if got := pool.State("a"); got != StateUnknown {
		t.Fatalf("policy denied must not degrade endpoint, got %s", got)
	}
}

func TestTLSFailureHardDegradesEndpoint(t *testing.T) {
	pool, err := NewPool([]Endpoint{{Name: "a"}}, DefaultRotationConfig())
	if err != nil {
		t.Fatal(err)
	}
	pool.Report("a", Result{Kind: ResultTLSFailure})
	if got := pool.State("a"); got != StateUnhealthy {
		t.Fatalf("TLS failure should hard-degrade endpoint, got %s", got)
	}
}

func TestSessionStickinessPreserved(t *testing.T) {
	cfg := DefaultRotationConfig()
	cfg.StickySession = true
	pool, err := NewPool([]Endpoint{{Name: "a"}, {Name: "b"}}, cfg)
	if err != nil {
		t.Fatal(err)
	}
	first, err := pool.Pick(context.Background(), "session-1")
	if err != nil {
		t.Fatal(err)
	}
	second, err := pool.Pick(context.Background(), "session-1")
	if err != nil {
		t.Fatal(err)
	}
	if first.Name != second.Name {
		t.Fatalf("endpoint rotated mid-stream: %q -> %q", first.Name, second.Name)
	}
}
