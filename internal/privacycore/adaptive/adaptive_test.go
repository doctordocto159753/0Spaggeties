package adaptive

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestNoChangeWhenDisabled(t *testing.T) {
	ctrl, err := NewController(DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	if got := ctrl.Decide(Signals{}); got.Reason != "disabled" {
		t.Fatalf("expected disabled decision, got %#v", got)
	}
}

func TestDecisionsStayWithinBoundsAndCongestionReducesCover(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Enabled = true
	ctrl, _ := NewController(cfg)
	d := ctrl.Decide(Signals{Congested: true, QueueDepth: 100})
	if d.JitterMax > cfg.MaxJitter || d.PaddingOverhead > cfg.MaxPaddingOverhead || d.CoverProbability != 0 {
		t.Fatalf("decision out of bounds: %#v", d)
	}
}

func TestLowLatencyNeverGetsAggressiveCover(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Enabled = true
	ctrl, _ := NewController(cfg)
	d := ctrl.Decide(Signals{TrafficProfile: "low_latency"})
	if d.CoverProbability != 0 || d.JitterMax != 0 {
		t.Fatalf("low_latency got aggressive shaping: %#v", d)
	}
}

func TestControllerCancelsCleanly(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Enabled = true
	cfg.MinUpdateInterval = time.Millisecond
	ctrl, _ := NewController(cfg)
	ctx, cancel := context.WithCancel(context.Background())
	in := make(chan Signals)
	out := make(chan Decision)
	errCh := make(chan error, 1)
	go func() { errCh <- ctrl.Run(ctx, in, out) }()
	cancel()
	select {
	case err := <-errCh:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("expected context canceled, got %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("controller did not stop")
	}
}

func TestStableInputDoesNotOscillate(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Enabled = true
	ctrl, _ := NewController(cfg)
	first := ctrl.Decide(Signals{TrafficProfile: "browsing", EndpointHealthy: true})
	second := ctrl.Decide(Signals{TrafficProfile: "browsing", EndpointHealthy: true})
	if first != second {
		t.Fatalf("stable input oscillated: %#v != %#v", first, second)
	}
}

func TestGeneratedDecisionFitsPrivacyBounds(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Enabled = true
	cfg.MaxJitter = 80 * time.Millisecond
	cfg.MaxPaddingOverhead = 0.11
	cfg.MaxCoverProbability = 0.03
	ctrl, err := NewController(cfg)
	if err != nil {
		t.Fatal(err)
	}
	d := ctrl.Decide(Signals{TrafficProfile: "browsing", EndpointHealthy: true})
	if d.JitterMax > cfg.MaxJitter || d.PaddingOverhead > cfg.MaxPaddingOverhead || d.CoverProbability > cfg.MaxCoverProbability {
		t.Fatalf("decision exceeded configured bounds: %#v", d)
	}
}
