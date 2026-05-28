package observability_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"falafel/internal/observability"
)

type fakeDiag struct {
	name string
	run  func(context.Context) observability.DiagnosticResult
}

func (f fakeDiag) Name() string        { return f.name }
func (f fakeDiag) Description() string { return "test" }
func (f fakeDiag) Run(ctx context.Context) observability.DiagnosticResult {
	if f.run != nil {
		return f.run(ctx)
	}
	return observability.DiagnosticResult{Name: f.name, Status: "pass"}
}

func TestRegistryRejectsDuplicate(t *testing.T) {
	r := observability.NewRegistry()
	if err := r.Register(fakeDiag{name: "x"}); err != nil {
		t.Fatalf("register: %v", err)
	}
	if err := r.Register(fakeDiag{name: "x"}); !errors.Is(err, observability.ErrDiagnosticExists) {
		t.Fatalf("expected duplicate error, got %v", err)
	}
}

func TestRegistryUnknownDiagnostic(t *testing.T) {
	r := observability.NewRegistry()
	if _, err := r.Run(context.Background(), "missing"); !errors.Is(err, observability.ErrDiagnosticNotFound) {
		t.Fatalf("expected not found, got %v", err)
	}
}

func TestRegistryRunDurationPopulated(t *testing.T) {
	r := observability.NewRegistry()
	if err := r.Register(fakeDiag{name: "x", run: func(context.Context) observability.DiagnosticResult {
		time.Sleep(5 * time.Millisecond)
		return observability.DiagnosticResult{Name: "x", Status: "pass"}
	}}); err != nil {
		t.Fatalf("register: %v", err)
	}
	out, err := r.Run(context.Background(), "x")
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if out.Duration <= 0 {
		t.Fatalf("expected duration, got %v", out.Duration)
	}
}
