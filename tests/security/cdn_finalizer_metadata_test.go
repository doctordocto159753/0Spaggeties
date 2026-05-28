package security_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"falafel/internal/cdnfinalizer"
	"falafel/internal/secrets"
	"falafel/internal/transport"
)

func TestSecurity_CDNFinalizerDoesNotLeakPlaintextTargetMetadata(t *testing.T) {
	var gotTargetHost string
	var gotTargetPort string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotTargetHost = r.Header.Get("X-Falafel-Target-Host")
		gotTargetPort = r.Header.Get("X-Falafel-Target-Port")
		if err := http.NewResponseController(w).EnableFullDuplex(); err != nil {
			http.Error(w, "no duplex", http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusOK)
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		_, _ = io.Copy(w, r.Body)
	}))
	defer server.Close()

	parsed, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("parse server url: %v", err)
	}
	endpoint := cdnfinalizer.Endpoint{
		Name:          "ep1",
		DialAddr:      parsed.Host,
		TLSServerName: parsed.Hostname(),
		HTTPAuthority: parsed.Host,
		StreamPath:    "/",
		UseHTTPS:      false,
		Enabled:       true,
	}
	dialer, err := cdnfinalizer.NewDialer(cdnfinalizer.Options{
		FinalizerID:   "finalizer-prod-1",
		Secret:        secrets.FromValue("FALAFEL_CDN_FINALIZER_SECRET", "secret"),
		KeyID:         "k1",
		TokenTTL:      30 * time.Second,
		ReplayWindow:  10 * time.Second,
		PoolCooldown:  100 * time.Millisecond,
		AllowedPorts:  []int{443},
		DenyPrivateIP: false,
		DenyLoopback:  false,
		DenyLinkLocal: false,
		Endpoints:     []cdnfinalizer.Endpoint{endpoint},
	})
	if err != nil {
		t.Fatalf("new dialer: %v", err)
	}
	stream, err := dialer.DialStream(context.Background(), transport.Target{Host: "example.com", Port: 443})
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer stream.Close()
	if _, err := stream.Write([]byte("ping")); err != nil {
		t.Fatalf("write: %v", err)
	}
	if hc, ok := stream.(transport.HalfCloser); ok {
		_ = hc.CloseWrite()
	}
	if _, err := io.ReadAll(stream); err != nil {
		t.Fatalf("read: %v", err)
	}
	if gotTargetHost != "" {
		t.Fatalf("plaintext target host leaked in header: %q", gotTargetHost)
	}
	if gotTargetPort != "" {
		t.Fatalf("plaintext target port leaked in header: %q", gotTargetPort)
	}
}
