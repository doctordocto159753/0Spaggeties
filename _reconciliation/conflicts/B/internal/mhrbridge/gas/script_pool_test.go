package gas_test

import (
	"testing"
	"time"

	"falafel/internal/mhrbridge/gas"
)

func TestScriptPoolRoundRobinAndCooldown(t *testing.T) {
	pool, err := gas.NewScriptPool([]string{"id-a", "id-b"}, 10*time.Minute, 30*time.Second)
	if err != nil {
		t.Fatalf("new pool: %v", err)
	}
	now := time.Unix(1000, 0)
	first, err := pool.Pick(now)
	if err != nil {
		t.Fatalf("pick first: %v", err)
	}
	second, err := pool.Pick(now)
	if err != nil {
		t.Fatalf("pick second: %v", err)
	}
	if first == second {
		t.Fatalf("expected rotation across scripts, got %q twice", first)
	}
	pool.Report(first, 429, nil, now)
	next, err := pool.Pick(now.Add(1 * time.Second))
	if err != nil {
		t.Fatalf("pick after cooldown mark: %v", err)
	}
	if next != second {
		t.Fatalf("expected non-cooled script %q, got %q", second, next)
	}
}

func TestScriptPoolHardFail403(t *testing.T) {
	pool, err := gas.NewScriptPool([]string{"id-a"}, 10*time.Minute, 30*time.Second)
	if err != nil {
		t.Fatalf("new pool: %v", err)
	}
	now := time.Unix(1000, 0)
	pool.Report("id-a", 403, nil, now)
	if _, err := pool.Pick(now.Add(1 * time.Second)); err == nil {
		t.Fatal("expected exhausted pool after 403 hard fail")
	}
}

func TestMaskScriptID(t *testing.T) {
	got := gas.MaskScriptID("AKfycbw1234567890XYZ")
	if got == "AKfycbw1234567890XYZ" {
		t.Fatalf("mask must not return raw id")
	}
	if got == "" || got == "****" {
		t.Fatalf("mask should keep partial shape, got %q", got)
	}
}
