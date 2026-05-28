package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"falafel/internal/telebridge"
	"falafel/testkit/faketelegram"
)

func TestRunClientRoleStartsSOCKS5AndForwardsToFakeTelegram(t *testing.T) {
	dc, err := faketelegram.Start()
	if err != nil {
		t.Fatalf("start fake telegram dc: %v", err)
	}
	defer dc.Close()
	host, dcPort := splitNodeHostPort(t, dc.Addr())

	relay := newRelayForNodeTest(t, dcPort)
	relayHTTP := httptest.NewServer(relay.Handler())
	defer relayHTTP.Close()

	socksPort := freeNodePort(t)
	cfgPath := writeNodeClientConfig(t, relayHTTP.URL, socksPort, dcPort)
	t.Setenv("TELEBRIDGE_AUTH_KEY", "secret")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	done := make(chan int, 1)
	go func() {
		done <- run(ctx, []string{"-config", cfgPath, "-role", "client"}, &stdout, &stderr)
	}()

	addr := net.JoinHostPort("127.0.0.1", strconv.Itoa(socksPort))
	waitNodeTCP(t, addr, 2*time.Second)
	if !strings.Contains(stdout.String(), addr) {
		t.Fatalf("expected startup output to include socks address %s, got %q", addr, stdout.String())
	}

	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatalf("dial socks: %v", err)
	}
	defer conn.Close()

	nodeHandshakeNoAuth(t, conn)
	nodeSendConnectDomain(t, conn, host, dcPort)
	nodeAssertSOCKSReplyOK(t, conn)

	payload := []byte("telebridge-node-client")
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

	cancel()
	select {
	case code := <-done:
		if code != 0 {
			t.Fatalf("expected exit code 0, got %d stderr=%q", code, stderr.String())
		}
	case <-time.After(3 * time.Second):
		t.Fatal("telebridge node did not stop after cancel")
	}
	waitNodeTCPClosed(t, addr, 2*time.Second)
}

func TestRunClientRoleShutdownClosesListener(t *testing.T) {
	dc, err := faketelegram.Start()
	if err != nil {
		t.Fatalf("start fake telegram dc: %v", err)
	}
	defer dc.Close()
	_, dcPort := splitNodeHostPort(t, dc.Addr())

	relay := newRelayForNodeTest(t, dcPort)
	relayHTTP := httptest.NewServer(relay.Handler())
	defer relayHTTP.Close()

	socksPort := freeNodePort(t)
	cfgPath := writeNodeClientConfig(t, relayHTTP.URL, socksPort, dcPort)
	t.Setenv("TELEBRIDGE_AUTH_KEY", "secret")

	ctx, cancel := context.WithCancel(context.Background())
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	done := make(chan int, 1)
	go func() {
		done <- run(ctx, []string{"-config", cfgPath, "-role", "client"}, &stdout, &stderr)
	}()
	addr := net.JoinHostPort("127.0.0.1", strconv.Itoa(socksPort))
	waitNodeTCP(t, addr, 2*time.Second)
	cancel()
	select {
	case code := <-done:
		if code != 0 {
			t.Fatalf("expected exit code 0, got %d stderr=%q", code, stderr.String())
		}
	case <-time.After(3 * time.Second):
		t.Fatal("telebridge node did not stop after cancel")
	}
	waitNodeTCPClosed(t, addr, 2*time.Second)
}

func writeNodeClientConfig(t *testing.T, relayBaseURL string, socksPort, allowedPort int) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "telebridge-client.yaml")
	yml := fmt.Sprintf(`
telebridge:
  role: client
  instance_id: client-test
  client:
    socks5:
      enabled: true
      host: 127.0.0.1
      port: %d
      auth_mode: none
  session:
    max_concurrent: 64
    open_timeout: 5s
    idle_timeout: 5m
    drain_timeout: 5s
    max_lifetime: 30m
  carrier:
    preferred: h2_post
    h2:
      endpoints:
        - name: relay-a
          url: %q
          host_header: relay.local
          carrier: h2_post
          weight: 100
  auth:
    key_id: k1
    key_env: TELEBRIDGE_AUTH_KEY
    token_ttl: 30s
    replay_window: 2m
    clock_skew: 5s
  replay:
    backend: memory
    window: 2m
    max_entries: 1000
  policy:
    allow_ports: [80, 443, 5222, %d]
    deny_private_ranges: false
    deny_loopback: false
    deny_link_local: false
    deny_multicast: true
`, socksPort, relayBaseURL+"/telebridge/stream", allowedPort)
	if err := os.WriteFile(path, []byte(yml), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	return path
}

func newRelayForNodeTest(t *testing.T, allowedPort int) *telebridge.RelayService {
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
			AllowPorts:       []int{80, 443, 5222, allowedPort},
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
			MaxSessionDuration:    10 * time.Second,
			DialTimeout:           2 * time.Second,
		},
	}
	relay, err := telebridge.NewRelayService(cfg, []byte("secret"))
	if err != nil {
		t.Fatalf("new relay: %v", err)
	}
	return relay
}

func freeNodePort(t *testing.T) int {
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

func waitNodeTCP(t *testing.T, addr string, timeout time.Duration) {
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
	t.Fatalf("listener did not open on %s", addr)
}

func waitNodeTCPClosed(t *testing.T, addr string, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		conn, err := net.DialTimeout("tcp", addr, 50*time.Millisecond)
		if err != nil {
			return
		}
		_ = conn.Close()
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("listener still reachable on %s", addr)
}

func splitNodeHostPort(t *testing.T, addr string) (string, int) {
	t.Helper()
	host, rawPort, err := net.SplitHostPort(addr)
	if err != nil {
		t.Fatalf("split host port: %v", err)
	}
	port, err := strconv.Atoi(rawPort)
	if err != nil {
		t.Fatalf("atoi port: %v", err)
	}
	return host, port
}

func nodeHandshakeNoAuth(t *testing.T, conn net.Conn) {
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

func nodeSendConnectDomain(t *testing.T, conn net.Conn, host string, port int) {
	t.Helper()
	payload := []byte{0x05, 0x01, 0x00, 0x03, byte(len(host))}
	payload = append(payload, []byte(host)...)
	payload = append(payload, byte(port>>8), byte(port))
	_, _ = conn.Write(payload)
}

func nodeAssertSOCKSReplyOK(t *testing.T, conn net.Conn) {
	t.Helper()
	resp := make([]byte, 10)
	if _, err := io.ReadFull(conn, resp); err != nil {
		t.Fatalf("connect reply: %v", err)
	}
	if resp[1] != 0x00 {
		t.Fatalf("expected success, got %x", resp[1])
	}
}
