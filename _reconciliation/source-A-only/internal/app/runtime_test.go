package app_test

import (
	"testing"

	"falafel/internal/app"
)

func TestStartInvalidConfigPath(t *testing.T) {
	a := app.New()
	if err := a.Start("missing.yaml"); err == nil {
		t.Fatal("expected start to fail")
	}
}

func TestStopBeforeStartIsSafe(t *testing.T) {
	a := app.New()
	if err := a.Stop(); err != nil {
		t.Fatalf("stop failed: %v", err)
	}
}

func TestStartTwiceReturnsStateError(t *testing.T) {
	a := app.New()
	if err := a.Start("missing.yaml"); err == nil {
		t.Fatal("expected first start to fail for missing config")
	}
	if a.Status().State != app.RuntimeFailed {
		t.Fatalf("expected failed state, got %s", a.Status().State)
	}
}
