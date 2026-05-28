package gas_test

import (
	"testing"

	"falafel/internal/mhrbridge/gas"
)

func TestScriptPoolRoundRobinAndCooldown(t *testing.T) {
	pool, err := gas.NewScriptPool([]string{"A1111", "B2222"})
	if err != nil {
		t.Fatalf("new pool: %v", err)
	}
	first, err := pool.Next()
	if err != nil {
		t.Fatalf("first next: %v", err)
	}
	second, err := pool.Next()
	if err != nil {
		t.Fatalf("second next: %v", err)
	}
	if first.ID == second.ID {
		t.Fatal("expected rotation across scripts")
	}
	pool.ReportFailure(first.ID, 429, nil)
	next, err := pool.Next()
	if err != nil {
		t.Fatalf("next after cooldown: %v", err)
	}
	if next.ID == first.ID {
		t.Fatal("expected cooled-down script to be skipped")
	}
}

func TestMaskScriptID(t *testing.T) {
	masked := gas.MaskScriptID("ABCDEFGHIJKL")
	if masked == "ABCDEFGHIJKL" {
		t.Fatal("expected masked id")
	}
	if len(masked) < 6 {
		t.Fatalf("unexpected mask format: %q", masked)
	}
}

func TestScriptPoolHardFailure403(t *testing.T) {
	pool, err := gas.NewScriptPool([]string{"X1"})
	if err != nil {
		t.Fatalf("new pool: %v", err)
	}
	pool.ReportFailure("X1", 403, nil)
	_, err = pool.Next()
	if err == nil {
		t.Fatal("expected pool exhaustion after hard failure")
	}
}
