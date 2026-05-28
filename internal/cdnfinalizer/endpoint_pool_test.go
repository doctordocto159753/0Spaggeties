package cdnfinalizer_test

import (
	"context"
	"testing"
	"time"

	"falafel/internal/cdnfinalizer"
)

func TestEndpointPoolSkipsDisabledAndCooldown(t *testing.T) {
	pool, err := cdnfinalizer.NewEndpointPool([]cdnfinalizer.Endpoint{
		{Name: "a", Enabled: false},
		{Name: "b", Enabled: true},
	}, 100*time.Millisecond)
	if err != nil {
		t.Fatalf("new pool: %v", err)
	}
	ep, err := pool.Pick(context.Background())
	if err != nil {
		t.Fatalf("pick: %v", err)
	}
	if ep.Name != "b" {
		t.Fatalf("expected endpoint b, got %q", ep.Name)
	}
	pool.Report(ep, context.DeadlineExceeded)
	if _, err := pool.Pick(context.Background()); err == nil {
		t.Fatal("expected no healthy endpoint while in cooldown")
	}
	time.Sleep(120 * time.Millisecond)
	if _, err := pool.Pick(context.Background()); err != nil {
		t.Fatalf("expected endpoint to recover after cooldown, got %v", err)
	}
}
