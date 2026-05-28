package observability_test

import (
	"testing"

	"falafel/internal/observability"
)

func TestMetricsCounterGaugeHistogram(t *testing.T) {
	m := observability.NewInMemoryMetrics()
	m.Counter("c", nil).Add(2)
	m.Gauge("g", nil).Set(5)
	m.Gauge("g", nil).Add(3)
	m.Histogram("h", nil).Observe(9)
	snap := m.Snapshot()
	if len(snap.Counters) != 1 || snap.Counters[0].Value != 2 {
		t.Fatalf("bad counters: %#v", snap.Counters)
	}
	if len(snap.Gauges) != 1 || snap.Gauges[0].Value != 8 {
		t.Fatalf("bad gauges: %#v", snap.Gauges)
	}
	if len(snap.Histograms) != 1 || snap.Histograms[0].Value != 9 {
		t.Fatalf("bad histograms: %#v", snap.Histograms)
	}
}

func TestMetricsRejectsHighCardinalityTargetLabel(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic for forbidden label")
		}
	}()
	m := observability.NewInMemoryMetrics()
	m.Counter("x", observability.Labels{"target_host": "example.com"}).Add(1)
}
