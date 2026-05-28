package integration_test

import (
	"context"
	"io"
	"net"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"falafel/internal/telebridge"
	tbauth "falafel/internal/telebridge/auth"
	"falafel/internal/telebridge/carrier"
	"falafel/internal/telebridge/endpoint"
	"falafel/internal/transport"
	"falafel/testkit/faketelegram"
)

func TestIntegration_TeleBridge_FakeTelegramDC(t *testing.T) {
	dc, err := faketelegram.Start()
	if err != nil {
		t.Fatalf("start fake dc: %v", err)
	}
	defer dc.Close()
	host, port := splitHostPort(t, dc.Addr())

	relay := newRelayForIntegration(t, port)
	relayHTTP := httptest.NewServer(relay.Handler())
	defer relayHTTP.Close()

	codec, err := tbauth.NewAEADCodec("k1", []byte("secret"), 30*time.Second, 5*time.Second)
	if err != nil {
		t.Fatalf("codec: %v", err)
	}
	provider, err := endpoint.NewHealthAwareProvider([]endpoint.Endpoint{
		{
			Name:       "relay-a",
			URL:        relayHTTP.URL + "/telebridge/stream",
			HostHeader: "relay.local",
			Carrier:    "h2_post",
		},
	}, 50*time.Millisecond)
	if err != nil {
		t.Fatalf("provider: %v", err)
	}
	dialer, err := telebridge.NewClientDialer(telebridge.ClientOptions{
		Sessions: telebridge.NewSessionManager(telebridge.SessionLimits{
			MaxConcurrent: 32,
			MaxLifetime:   2 * time.Minute,
		}),
		Carrier:   carrier.NewH2PostCarrier(5 * time.Second),
		Auth:      codec,
		Endpoints: provider,
		Policy:    telebridge.NewClientPolicyWithRules([]int{port}, false, false, false, true),
	})
	if err != nil {
		t.Fatalf("new dialer: %v", err)
	}
	stream, err := dialer.DialStream(context.Background(), transport.Target{Host: host, Port: port})
	if err != nil {
		t.Fatalf("dial stream: %v", err)
	}
	defer stream.Close()
	payload := []byte("fake-telegram-roundtrip")
	if _, err := stream.Write(payload); err != nil {
		t.Fatalf("write: %v", err)
	}
	if hc, ok := stream.(transport.HalfCloser); ok {
		_ = hc.CloseWrite()
	}
	reply, err := io.ReadAll(stream)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if string(reply) != string(payload) {
		t.Fatalf("expected %q, got %q", payload, reply)
	}
}

func newRelayForIntegration(t *testing.T, extraPort int) *telebridge.RelayService {
	t.Helper()
	cfg := telebridge.TeleBridgeConfig{
		Role: "relay",
		Auth: telebridge.AuthConfig{
			KeyID:     "k1",
			TokenTTL:  30 * time.Second,
			ClockSkew: 5 * time.Second,
		},
		Replay: telebridge.ReplayConfig{
			MaxEntries: 1000,
		},
		Policy: telebridge.PolicyConfig{
			AllowPorts:       []int{80, 443, 5222, extraPort},
			DenyPrivateRange: false,
			DenyLoopback:     false,
			DenyLinkLocal:    false,
			DenyMulticast:    true,
		},
		Server: telebridge.RelayServerConf{
			H2Path:     "/telebridge/stream",
			HealthPath: "/health",
		},
		Limits: telebridge.RelayLimits{
			MaxConcurrentSessions: 16,
			MaxSessionDuration:    15 * time.Second,
			DialTimeout:           2 * time.Second,
		},
	}
	relay, err := telebridge.NewRelayService(cfg, []byte("secret"))
	if err != nil {
		t.Fatalf("new relay: %v", err)
	}
	return relay
}

func splitHostPort(t *testing.T, addr string) (string, int) {
	t.Helper()
	host, portRaw, err := net.SplitHostPort(addr)
	if err != nil {
		t.Fatalf("split host port: %v", err)
	}
	port, err := strconv.Atoi(portRaw)
	if err != nil {
		t.Fatalf("parse port: %v", err)
	}
	return host, port
}
