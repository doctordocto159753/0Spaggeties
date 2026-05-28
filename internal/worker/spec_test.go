package worker_test

import (
	"testing"

	"falafel/internal/config"
	"falafel/internal/worker"
)

// mustSpecHTTPS builds a Spec from legacy https edge_url text (config normalize).
func mustSpecHTTPS(t *testing.T, name, edgeURL string, weight int, health string) worker.Spec {
	t.Helper()
	wc := config.WorkerConfig{Name: name, EdgeURL: edgeURL, Weight: weight, HealthURL: health}
	ep, err := config.NormalizeNationalWorkerEndpoint(&wc, false, false)
	if err != nil {
		t.Fatalf("normalize %s: %v", name, err)
	}
	return worker.Spec{Name: name, Endpoint: ep, Weight: weight, HealthURL: health}
}

// mustPostchiSpecHTTP builds a Spec for http:// postchi workers (tests only).
func mustPostchiSpecHTTP(t *testing.T, name, rawURL, health string) worker.Spec {
	t.Helper()
	pw := config.PostchiWorkerConfig{Name: name, URL: rawURL, HealthURL: health}
	ep, err := config.NormalizePostchiWorkerEndpoint(&pw, true, true)
	if err != nil {
		t.Fatalf("normalize postchi %s: %v", name, err)
	}
	return worker.Spec{Name: name, Endpoint: ep, HealthURL: health}
}
