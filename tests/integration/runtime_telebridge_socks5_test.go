package integration_test

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"falafel/internal/app"
	"falafel/internal/config"
	"falafel/internal/logging"
	"falafel/internal/telebridge"
	tbauth "falafel/internal/telebridge/auth"
	"falafel/internal/telebridge/carrier"
	"falafel/internal/telebridge/endpoint"
	"falafel/internal/transport"
	"falafel/testkit/faketelegram"
)

func TestIntegration_RuntimeSOCKS5ToTeleBridgeFakeTelegram(t *testing.T) {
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
	provider, err := endpoint.NewHealthAwareProvider([]endpoint.Endpoint{{
		Name:       "relay-a",
		URL:        relayHTTP.URL + "/telebridge/stream",
		HostHeader: "relay.local",
		Carrier:    "h2_post",
	}}, 50*time.Millisecond)
	if err != nil {
		t.Fatalf("provider: %v", err)
	}
	tbDialer, err := telebridge.NewClientDialer(telebridge.ClientOptions{
		Sessions:  telebridge.NewSessionManager(telebridge.SessionLimits{MaxConcurrent: 32, MaxLifetime: 2 * time.Minute}),
		Carrier:   carrier.NewH2PostCarrier(5 * time.Second),
		Auth:      codec,
		Endpoints: provider,
		Policy:    telebridge.NewClientPolicyWithRules([]int{port}, false, false, false, true),
	})
	if err != nil {
		t.Fatalf("new telebridge dialer: %v", err)
	}

	socksPort := freePortTB(t)
	cfgPath := writeRuntimeSOCKSConfig(t, socksPort)
	rt := app.NewRuntime(app.Options{
		DialerFactory: func(ctx context.Context, cfg *config.AppConfig, profile config.ProfileName, logger *logging.Logger) (transport.StreamDialer, func(), error) {
			return transport.StreamDialerFunc(tbDialer.DialStream), func() {}, nil
		},
	})
	if err := rt.Start(cfgPath); err != nil {
		t.Fatalf("start runtime: %v", err)
	}
	defer func() { _ = rt.Stop() }()

	socksAddr := fmt.Sprintf("127.0.0.1:%d", socksPort)
	waitForTCPTB(t, socksAddr, 2*time.Second)
	conn, err := net.Dial("tcp", socksAddr)
	if err != nil {
		t.Fatalf("dial socks: %v", err)
	}
	defer conn.Close()

	handshakeNoAuthTB(t, conn)
	sendConnectDomainTB(t, conn, host, port)
	assertSOCKSReplyOKTB(t, conn)

	payload := []byte("runtime-telebridge-roundtrip")
	if _, err := conn.Write(payload); err != nil {
		t.Fatalf("write payload: %v", err)
	}
	if tc, ok := conn.(*net.TCPConn); ok {
		_ = tc.CloseWrite()
	}
	reply := make([]byte, len(payload))
	if _, err := io.ReadFull(conn, reply); err != nil {
		t.Fatalf("read payload: %v", err)
	}
	if string(reply) != string(payload) {
		t.Fatalf("expected %q, got %q", payload, reply)
	}
}

func writeRuntimeSOCKSConfig(t *testing.T, socksPort int) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "runtime-socks.yaml")
	yml := fmt.Sprintf(`
active_profile: national_server
base:
  listen_host: 127.0.0.1
  listen_port: 18180
  http_connect:
    enabled: false
  socks5:
    enabled: true
    host: 127.0.0.1
    port: %d
profiles:
  national_server:
    base:
      secret_env: TEST_RUNTIME_SECRET
      workers:
        - name: worker-a
          edge_url: https://edge.example/stream
`, socksPort)
	if err := os.WriteFile(path, []byte(yml), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	return path
}

func freePortTB(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen free port: %v", err)
	}
	defer ln.Close()
	_, rawPort, err := net.SplitHostPort(ln.Addr().String())
	if err != nil {
		t.Fatalf("split host port: %v", err)
	}
	port, err := strconv.Atoi(rawPort)
	if err != nil {
		t.Fatalf("atoi port: %v", err)
	}
	return port
}

func waitForTCPTB(t *testing.T, addr string, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		conn, err := net.DialTimeout("tcp", addr, 50*time.Millisecond)
		if err == nil {
			_ = conn.Close()
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("listener did not open: %s", addr)
}

func handshakeNoAuthTB(t *testing.T, conn net.Conn) {
	t.Helper()
	_, _ = conn.Write([]byte{0x05, 0x01, 0x00})
	resp := make([]byte, 2)
	if _, err := io.ReadFull(conn, resp); err != nil {
		t.Fatalf("handshake read: %v", err)
	}
	if resp[1] != 0x00 {
		t.Fatalf("expected no-auth selection, got %x", resp[1])
	}
}

func sendConnectDomainTB(t *testing.T, conn net.Conn, host string, port int) {
	t.Helper()
	payload := []byte{0x05, 0x01, 0x00, 0x03, byte(len(host))}
	payload = append(payload, []byte(host)...)
	payload = append(payload, byte(port>>8), byte(port))
	_, _ = conn.Write(payload)
}

func assertSOCKSReplyOKTB(t *testing.T, conn net.Conn) {
	t.Helper()
	resp := make([]byte, 10)
	if _, err := io.ReadFull(conn, resp); err != nil {
		t.Fatalf("connect reply: %v", err)
	}
	if resp[1] != 0x00 {
		t.Fatalf("expected success, got %x", resp[1])
	}
}
