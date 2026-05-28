package security_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"falafel/internal/telebridge"
	cdnserver "falafel/server/cdn_finalizer"
)

func TestSecurity_TeleBridgeRejectsUnauthenticatedStream(t *testing.T) {
	cfg := telebridge.TeleBridgeConfig{
		Role: "relay",
		Auth: telebridge.AuthConfig{
			KeyID:     "k1",
			TokenTTL:  30 * time.Second,
			ClockSkew: 5 * time.Second,
		},
		Replay: telebridge.ReplayConfig{MaxEntries: 100},
		Policy: telebridge.PolicyConfig{
			AllowPorts:       []int{80, 443, 5222},
			DenyPrivateRange: true,
			DenyLoopback:     true,
			DenyLinkLocal:    true,
			DenyMulticast:    true,
		},
		Server: telebridge.RelayServerConf{
			H2Path:     "/telebridge/stream",
			HealthPath: "/health",
		},
		Limits: telebridge.RelayLimits{
			MaxConcurrentSessions: 8,
			MaxSessionDuration:    10 * time.Second,
			DialTimeout:           2 * time.Second,
		},
	}
	relay, err := telebridge.NewRelayService(cfg, []byte("secret"))
	if err != nil {
		t.Fatalf("new relay: %v", err)
	}
	srv := httptest.NewServer(relay.Handler())
	defer srv.Close()

	resp, err := http.Post(srv.URL+"/telebridge/stream", "application/octet-stream", nil)
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected generic 403, got %d", resp.StatusCode)
	}
	if string(body) != "not found\n" {
		t.Fatalf("expected generic body, got %q", string(body))
	}
}

func TestSecurity_CDNFinalizerRejectsUnauthenticatedStream(t *testing.T) {
	cfg := cdnserver.Config{
		Server: cdnserver.ServerConfig{
			Listen:      "127.0.0.1:0",
			StreamPath:  "/stream",
			HealthPath:  "/health",
			MetricsPath: "/metrics",
			FinalizerID: "finalizer-prod-1",
		},
		Auth: cdnserver.AuthConfig{
			KeyID:     "k1",
			TokenTTL:  30 * time.Second,
			ClockSkew: 5 * time.Second,
		},
		Replay: cdnserver.ReplayConfig{
			Enabled:    true,
			MaxEntries: 100,
		},
		Policy: cdnserver.PolicyConfig{
			AllowPorts:        []int{80, 443},
			DenyPrivateRanges: true,
			DenyLoopback:      true,
			DenyLinkLocal:     true,
			DenyMulticast:     true,
		},
		Limits: cdnserver.LimitsConfig{
			MaxConcurrentSessions: 8,
			MaxSessionDuration:    10 * time.Second,
			DialTimeout:           2 * time.Second,
		},
	}
	server, err := cdnserver.NewServer(cfg, []byte("secret"))
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	srv := httptest.NewServer(server.Handler())
	defer srv.Close()

	resp, err := http.Post(srv.URL+"/stream", "application/octet-stream", nil)
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected generic 403, got %d", resp.StatusCode)
	}
	if string(body) != "not found\n" {
		t.Fatalf("expected generic body, got %q", string(body))
	}
}
