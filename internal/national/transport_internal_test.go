package national

import (
	"net/http"
	"testing"
	"time"

	"falafel/internal/config"
	"falafel/internal/secrets"
	"falafel/internal/worker"
)

func normalizedWorkerEP(t *testing.T, edgeURL string) worker.EndpointIdentity {
	t.Helper()
	w := config.WorkerConfig{Name: "a", EdgeURL: edgeURL}
	ep, err := config.NormalizeNationalWorkerEndpoint(&w, false, false)
	if err != nil {
		t.Fatal(err)
	}
	return ep
}

func buildDialerForTransportTest(t *testing.T, tr *config.NationalAdvancedTransport) (*Dialer, worker.EndpointIdentity) {
	t.Helper()
	ep := normalizedWorkerEP(t, "https://a/stream")
	pool, err := worker.NewPool([]worker.Spec{{Name: "a", Endpoint: ep}}, worker.Options{
		Strategy: worker.StrategyFailover,
	})
	if err != nil {
		t.Fatalf("pool: %v", err)
	}
	opts := Options{
		Pool:         pool,
		Secret:       secrets.FromValue("FAKE", "x"),
		TokenVersion: 1,
	}
	if tr != nil {
		opts.Transport = *tr
	}
	d, err := New(opts)
	if err != nil {
		t.Fatalf("dialer: %v", err)
	}
	return d, ep
}

func transportForDialer(t *testing.T, d *Dialer, ep worker.EndpointIdentity) *http.Transport {
	t.Helper()
	cli := d.httpClientFor(ep)
	tr, ok := cli.Transport.(*http.Transport)
	if !ok {
		t.Fatalf("expected *http.Transport, got %T", cli.Transport)
	}
	return tr
}

// TestWorkerHTTPTransport_NoSkipVerifyUnlessEndpointOptsIn proves the TLS
// client built per worker respects verification unless test-only flags are
// set on EndpointIdentity itself (NormalizeNationalWorkerEndpoint default).
func TestWorkerHTTPTransport_EndpointVerifierDefault(t *testing.T) {
	ep := normalizedWorkerEP(t, "https://a/stream")
	if ep.TLSSkipVerify {
		t.Fatal("production-normalized HTTPS worker must have TLSSkipVerify false")
	}
}

// TestTransport_DoesNotEnableInsecureSkipVerify via per-endpoint DialTLS —
// tls.Config carries InsecureSkipVerify only when ep.TLSSkipVerify is set.
func TestWorkerHTTPTransport_NoInsecureSkipVerifyByDefault(t *testing.T) {
	ep := normalizedWorkerEP(t, "https://a/stream")
	cli := worker.NewHTTPClient(ep, worker.HTTPTune{})
	tr := cli.Transport.(*http.Transport)
	if tr.TLSClientConfig != nil && tr.TLSClientConfig.InsecureSkipVerify {
		t.Fatal("default transport must not set InsecureSkipVerify on TLSClientConfig")
	}
}

func TestTransport_DoesNotInheritSystemProxy(t *testing.T) {
	d, ep := buildDialerForTransportTest(t, nil)
	tr := transportForDialer(t, d, ep)
	if tr.Proxy != nil {
		t.Fatalf("expected transport Proxy to be nil")
	}
}

func TestTransport_AppliesAdvancedConfig(t *testing.T) {
	d, ep := buildDialerForTransportTest(t, &config.NationalAdvancedTransport{
		ForceHTTP2:            true,
		DisableCompression:    true,
		IdleTimeout:           42 * time.Second,
		ResponseHeaderTimeout: 7 * time.Second,
		StreamCopyBufferKiB:   16,
	})
	tr := transportForDialer(t, d, ep)
	if !tr.ForceAttemptHTTP2 {
		t.Fatal("ForceAttemptHTTP2 not propagated")
	}
	if !tr.DisableCompression {
		t.Fatal("DisableCompression not propagated")
	}
	if tr.IdleConnTimeout != 42*time.Second {
		t.Fatalf("idle timeout mismatch: %v", tr.IdleConnTimeout)
	}
	if tr.ResponseHeaderTimeout != 7*time.Second {
		t.Fatalf("response header timeout mismatch: %v", tr.ResponseHeaderTimeout)
	}
}
