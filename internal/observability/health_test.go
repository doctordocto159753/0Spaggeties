package observability_test

import (
	"testing"

	"falafel/internal/observability"
)

func TestAggregateHealthRequiredDegraded(t *testing.T) {
	got := observability.AggregateRuntimeHealth(observability.HealthReady, []observability.Health{
		{Component: "profile", State: observability.HealthDegraded},
	}, nil)
	if got.State != observability.HealthDegraded {
		t.Fatalf("expected degraded, got %s", got.State)
	}
}

func TestAggregateHealthOptionalIgnored(t *testing.T) {
	got := observability.AggregateRuntimeHealth(observability.HealthReady, []observability.Health{
		{Component: "profile", State: observability.HealthReady},
	}, []observability.Health{
		{Component: "socks5", State: observability.HealthFailed},
	})
	if got.State != observability.HealthReady {
		t.Fatalf("expected ready, got %s", got.State)
	}
}
