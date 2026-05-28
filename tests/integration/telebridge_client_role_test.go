package integration_test

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http/httptest"
	"testing"
	"time"

	"falafel/internal/telebridge"
	"falafel/testkit/faketelegram"
)

func TestIntegration_TeleBridgeClientRoleSOCKS5(t *testing.T) {
	dc, err := faketelegram.Start()
	if err != nil {
		t.Fatalf("start fake dc: %v", err)
	}
	defer dc.Close()
	host, port := splitHostPort(t, dc.Addr())

	relay := newRelayForIntegration(t, port)
	relayHTTP := httptest.NewServer(relay.Handler())
	defer relayHTTP.Close()

	socksPort := freePortTB(t)
	cfg := telebridge.TeleBridgeConfig{
		Role:       "client",
		InstanceID: "client-001",
		Client: telebridge.ClientConfig{SOCKS5: telebridge.SOCKS5ListenerConfig{
			Enabled: boolPtr(true),
			Host:    "127.0.0.1",
			Port:    socksPort,
		}},
		Session: telebridge.SessionConfig{
			MaxConcurrent: 64,
			OpenTimeout:   5 * time.Second,
			IdleTimeout:   5 * time.Minute,
			DrainTimeout:  5 * time.Second,
			MaxLifetime:   5 * time.Minute,
		},
		Carrier: telebridge.CarrierConfig{
			Preferred: "h2_post",
			H2: telebridge.H2CarrierConfig{Endpoints: []telebridge.EndpointConfig{{
				Name:       "relay-a",
				URL:        relayHTTP.URL + "/telebridge/stream",
				HostHeader: "relay.local",
				Carrier:    "h2_post",
				Weight:     100,
			}}},
		},
		Auth: telebridge.AuthConfig{
			KeyID:        "k1",
			TokenTTL:     30 * time.Second,
			ReplayWindow: 2 * time.Minute,
			ClockSkew:    5 * time.Second,
		},
		Replay: telebridge.ReplayConfig{Backend: "memory", Window: 2 * time.Minute, MaxEntries: 1000},
		Policy: telebridge.PolicyConfig{
			AllowPorts:       []int{80, 443, 5222, port},
			DenyPrivateRange: false,
			DenyLoopback:     false,
			DenyLinkLocal:    false,
			DenyMulticast:    true,
		},
	}
	svc, err := telebridge.NewService(cfg, []byte("secret"))
	if err != nil {
		t.Fatalf("new service: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	errCh := make(chan error, 1)
	go func() { errCh <- svc.Run(ctx) }()

	addr := net.JoinHostPort("127.0.0.1", strconvItoa(socksPort))
	waitForTCPTB(t, addr, 2*time.Second)
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatalf("dial socks: %v", err)
	}
	defer conn.Close()

	handshakeNoAuthTB(t, conn)
	sendConnectDomainTB(t, conn, host, port)
	assertSOCKSReplyOKTB(t, conn)

	payload := []byte("tb-client-role")
	if _, err := conn.Write(payload); err != nil {
		t.Fatalf("write payload: %v", err)
	}
	if tc, ok := conn.(*net.TCPConn); ok {
		_ = tc.CloseWrite()
	}
	resp := make([]byte, len(payload))
	if _, err := io.ReadFull(conn, resp); err != nil {
		t.Fatalf("read payload: %v", err)
	}
	if string(resp) != string(payload) {
		t.Fatalf("expected %q, got %q", payload, resp)
	}
	cancel()
	select {
	case <-time.After(2 * time.Second):
		t.Fatal("client role did not stop after cancel")
	case err := <-errCh:
		if err != nil && err != context.Canceled {
			t.Fatalf("unexpected run error: %v", err)
		}
	}
}

func boolPtr(v bool) *bool { return &v }

func strconvItoa(v int) string {
	return fmt.Sprintf("%d", v)
}
