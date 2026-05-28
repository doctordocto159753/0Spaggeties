package app_test

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"falafel/internal/app"
	"falafel/internal/config"
	"falafel/internal/logging"
	"falafel/internal/observability"
	"falafel/internal/transport"
)

func TestRuntimeStartsSOCKS5AndPumpsBytes(t *testing.T) {
	socksPort := freePort(t)
	cfgPath := writeRuntimeConfig(t, socksPort)
	rt := app.NewRuntime(app.Options{
		DialerFactory: func(ctx context.Context, cfg *config.AppConfig, profile config.ProfileName, logger *logging.Logger) (transport.StreamDialer, func(), error) {
			dialer := transport.StreamDialerFunc(func(ctx context.Context, target transport.Target) (io.ReadWriteCloser, error) {
				left, right := net.Pipe()
				go echo(right)
				return left, nil
			})
			return dialer, func() {}, nil
		},
	})
	if err := rt.Start(cfgPath); err != nil {
		t.Fatalf("start runtime: %v", err)
	}
	defer func() { _ = rt.Stop() }()

	addr := fmt.Sprintf("127.0.0.1:%d", socksPort)
	waitForTCP(t, addr, 2*time.Second)
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatalf("dial socks5: %v", err)
	}
	defer conn.Close()

	handshakeNoAuth(t, conn)
	sendConnectDomain(t, conn, "example.com", 443)
	assertSOCKSReplyOK(t, conn)
	if _, err := conn.Write([]byte("hello-socks5")); err != nil {
		t.Fatalf("write payload: %v", err)
	}
	if tc, ok := conn.(*net.TCPConn); ok {
		_ = tc.CloseWrite()
	}
	resp := make([]byte, len("hello-socks5"))
	if _, err := io.ReadFull(conn, resp); err != nil {
		t.Fatalf("read payload: %v", err)
	}
	if string(resp) != "hello-socks5" {
		t.Fatalf("expected echoed payload, got %q", string(resp))
	}
	status := rt.Status()
	if status.State != "ready" && status.State != "closed" {
		t.Fatalf("unexpected runtime state %q", status.State)
	}
	found := false
	for _, l := range status.ListenAddrs {
		if l.Name == "socks5" {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("expected socks5 listener in runtime status")
	}
}

func TestRuntimeStartsHTTPConnectAndSOCKS5Listeners(t *testing.T) {
	httpPort := freePort(t)
	socksPort := freePort(t)
	cfgPath := writeRuntimeDualListenerConfig(t, httpPort, socksPort)
	rt := app.NewRuntime(app.Options{
		DialerFactory: func(ctx context.Context, cfg *config.AppConfig, profile config.ProfileName, logger *logging.Logger) (transport.StreamDialer, func(), error) {
			return transport.StreamDialerFunc(func(ctx context.Context, target transport.Target) (io.ReadWriteCloser, error) {
				left, right := net.Pipe()
				go echo(right)
				return left, nil
			}), func() {}, nil
		},
	})
	if err := rt.Start(cfgPath); err != nil {
		t.Fatalf("start runtime: %v", err)
	}
	defer func() { _ = rt.Stop() }()
	status := rt.Status()
	var hasHTTP, hasSOCKS bool
	for _, l := range status.ListenAddrs {
		if l.Name == "http_connect" {
			hasHTTP = true
		}
		if l.Name == "socks5" {
			hasSOCKS = true
		}
	}
	if !hasHTTP || !hasSOCKS {
		t.Fatalf("expected both listeners in status, got %+v", status.ListenAddrs)
	}
}

func TestRuntimeStartsHTTPConnectOnly(t *testing.T) {
	httpPort := freePort(t)
	cfgPath := writeRuntimeHTTPOnlyConfig(t, httpPort)
	rt := app.NewRuntime(app.Options{
		DialerFactory: func(ctx context.Context, cfg *config.AppConfig, profile config.ProfileName, logger *logging.Logger) (transport.StreamDialer, func(), error) {
			return transport.StreamDialerFunc(func(ctx context.Context, target transport.Target) (io.ReadWriteCloser, error) {
				left, right := net.Pipe()
				go echo(right)
				return left, nil
			}), func() {}, nil
		},
	})
	if err := rt.Start(cfgPath); err != nil {
		t.Fatalf("start runtime: %v", err)
	}
	defer func() { _ = rt.Stop() }()

	httpAddr := fmt.Sprintf("127.0.0.1:%d", httpPort)
	waitForTCP(t, httpAddr, 2*time.Second)
	status := rt.Status()
	if hasListener(status, "socks5") {
		t.Fatalf("did not expect socks5 listener in status: %+v", status.ListenAddrs)
	}
	if !hasListener(status, "http_connect") {
		t.Fatalf("expected http_connect listener in status: %+v", status.ListenAddrs)
	}
}

func TestRuntimeStartReturnsAfterListenerReady(t *testing.T) {
	httpPort := freePort(t)
	cfgPath := writeRuntimeHTTPOnlyConfig(t, httpPort)
	rt := app.NewRuntime(app.Options{
		DialerFactory: func(ctx context.Context, cfg *config.AppConfig, profile config.ProfileName, logger *logging.Logger) (transport.StreamDialer, func(), error) {
			return transport.StreamDialerFunc(func(ctx context.Context, target transport.Target) (io.ReadWriteCloser, error) {
				left, right := net.Pipe()
				go echo(right)
				return left, nil
			}), func() {}, nil
		},
	})
	if err := rt.Start(cfgPath); err != nil {
		t.Fatalf("start runtime: %v", err)
	}
	defer func() { _ = rt.Stop() }()
	addr := fmt.Sprintf("127.0.0.1:%d", httpPort)
	conn, err := net.DialTimeout("tcp", addr, 100*time.Millisecond)
	if err != nil {
		t.Fatalf("Start returned before listener was ready: %v", err)
	}
	_ = conn.Close()
	if got := rt.Status().State; got != observability.RuntimeStateReady {
		t.Fatalf("expected ready state after Start, got %q", got)
	}
}

type recordingDialer struct {
	mu      sync.Mutex
	targets []transport.Target
}

func (d *recordingDialer) DialStream(ctx context.Context, target transport.Target) (io.ReadWriteCloser, error) {
	d.mu.Lock()
	d.targets = append(d.targets, target)
	d.mu.Unlock()
	left, right := net.Pipe()
	go echo(right)
	return left, nil
}

func (d *recordingDialer) SnapshotTargets() []transport.Target {
	d.mu.Lock()
	defer d.mu.Unlock()
	out := make([]transport.Target, len(d.targets))
	copy(out, d.targets)
	return out
}

func TestRuntimeDualListenersShareSameDialer(t *testing.T) {
	httpPort := freePort(t)
	socksPort := freePort(t)
	cfgPath := writeRuntimeDualListenerConfig(t, httpPort, socksPort)
	shared := &recordingDialer{}
	rt := app.NewRuntime(app.Options{
		DialerFactory: func(ctx context.Context, cfg *config.AppConfig, profile config.ProfileName, logger *logging.Logger) (transport.StreamDialer, func(), error) {
			return shared, func() {}, nil
		},
	})
	if err := rt.Start(cfgPath); err != nil {
		t.Fatalf("start runtime: %v", err)
	}
	defer func() { _ = rt.Stop() }()

	httpAddr := fmt.Sprintf("127.0.0.1:%d", httpPort)
	socksAddr := fmt.Sprintf("127.0.0.1:%d", socksPort)
	waitForTCP(t, httpAddr, 2*time.Second)
	waitForTCP(t, socksAddr, 2*time.Second)

	httpConnectEcho(t, httpAddr, "example-http.local", 443, "hello-http")
	socksConnectEcho(t, socksAddr, "example-socks.local", 443, "hello-socks")

	targets := shared.SnapshotTargets()
	if len(targets) != 2 {
		t.Fatalf("expected 2 dialer calls, got %d (%+v)", len(targets), targets)
	}
	hostSet := map[string]bool{}
	for _, target := range targets {
		hostSet[target.Host] = true
	}
	if !hostSet["example-http.local"] || !hostSet["example-socks.local"] {
		t.Fatalf("expected both listener targets in shared dialer, got %+v", targets)
	}
}

func TestRuntimeDuplicateBindFailsAndCleansUp(t *testing.T) {
	conflictPort := freePort(t)
	cfgPath := writeRuntimeConflictConfig(t, conflictPort)
	rt := app.NewRuntime(app.Options{
		DialerFactory: func(ctx context.Context, cfg *config.AppConfig, profile config.ProfileName, logger *logging.Logger) (transport.StreamDialer, func(), error) {
			return transport.StreamDialerFunc(func(ctx context.Context, target transport.Target) (io.ReadWriteCloser, error) {
				left, right := net.Pipe()
				go echo(right)
				return left, nil
			}), func() {}, nil
		},
	})
	if err := rt.Start(cfgPath); err == nil {
		t.Fatal("expected duplicate bind startup failure")
	}
	status := rt.Status()
	if status.LastError == "" {
		t.Fatalf("expected failed runtime with last error, got %+v", status)
	}
	events := rt.RecentEvents()
	foundRuntimeFailed := false
	for _, evt := range events {
		if evt.Component == "runtime" && evt.Code == "runtime.failed" {
			foundRuntimeFailed = true
			break
		}
	}
	if !foundRuntimeFailed {
		t.Fatalf("expected runtime.failed event on duplicate bind, events=%+v", events)
	}
	addr := fmt.Sprintf("127.0.0.1:%d", conflictPort)
	waitForTCPClosed(t, addr, 2*time.Second)
	for i := 0; i < 2; i++ {
		err := rt.Stop()
		if err != nil && !errors.Is(err, app.ErrNotRunning) {
			t.Fatalf("stop #%d returned unexpected error: %v", i+1, err)
		}
	}
}

func echo(conn io.ReadWriteCloser) {
	defer conn.Close()
	buf := make([]byte, 4096)
	for {
		n, err := conn.Read(buf)
		if n > 0 {
			_, _ = conn.Write(buf[:n])
		}
		if err != nil {
			return
		}
	}
}

func writeRuntimeConfig(t *testing.T, socksPort int) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "runtime.yaml")
	yml := fmt.Sprintf(`
active_profile: national_server
base:
  listen_host: 127.0.0.1
  listen_port: 18080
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

func writeRuntimeHTTPOnlyConfig(t *testing.T, httpPort int) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "runtime-http-only.yaml")
	yml := fmt.Sprintf(`
active_profile: national_server
base:
  listen_host: 127.0.0.1
  listen_port: %d
  http_connect:
    enabled: true
    host: 127.0.0.1
    port: %d
  socks5:
    enabled: false
profiles:
  national_server:
    base:
      secret_env: TEST_RUNTIME_SECRET
      workers:
        - name: worker-a
          edge_url: https://edge.example/stream
`, httpPort, httpPort)
	if err := os.WriteFile(path, []byte(yml), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	return path
}

func writeRuntimeDualListenerConfig(t *testing.T, httpPort, socksPort int) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "runtime-dual.yaml")
	yml := fmt.Sprintf(`
active_profile: national_server
base:
  listen_host: 127.0.0.1
  listen_port: %d
  http_connect:
    enabled: true
    host: 127.0.0.1
    port: %d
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
`, httpPort, httpPort, socksPort)
	if err := os.WriteFile(path, []byte(yml), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	return path
}

func writeRuntimeConflictConfig(t *testing.T, port int) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "runtime-conflict.yaml")
	yml := fmt.Sprintf(`
active_profile: national_server
runtime:
  readiness_timeout: 2s
base:
  listen_host: 127.0.0.1
  listen_port: %d
  http_connect:
    enabled: true
    host: 127.0.0.1
    port: %d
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
`, port, port, port)
	if err := os.WriteFile(path, []byte(yml), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	return path
}

func freePort(t *testing.T) int {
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
	var p int
	_, _ = fmt.Sscanf(rawPort, "%d", &p)
	if p <= 0 {
		t.Fatalf("invalid free port %q", rawPort)
	}
	return p
}

func waitForTCP(t *testing.T, addr string, timeout time.Duration) {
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

func waitForTCPClosed(t *testing.T, addr string, timeout time.Duration) {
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

func waitForRuntimeState(t *testing.T, rt *app.Runtime, want observability.RuntimeState, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if rt.Status().State == want {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("runtime did not reach state %q (last=%q)", want, rt.Status().State)
}

func hasListener(status observability.RuntimeStatus, name string) bool {
	for _, l := range status.ListenAddrs {
		if l.Name == name {
			return true
		}
	}
	return false
}

func httpConnectEcho(t *testing.T, addr, targetHost string, targetPort int, payload string) {
	t.Helper()
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatalf("dial http connect listener: %v", err)
	}
	defer conn.Close()

	_, _ = fmt.Fprintf(conn, "CONNECT %s:%d HTTP/1.1\r\nHost: %s:%d\r\n\r\n", targetHost, targetPort, targetHost, targetPort)
	reader := bufio.NewReader(conn)
	status, err := reader.ReadString('\n')
	if err != nil {
		t.Fatalf("read status: %v", err)
	}
	if !strings.Contains(status, "200 Connection Established") {
		t.Fatalf("expected connect success, got %q", status)
	}
	if _, err := reader.ReadString('\n'); err != nil {
		t.Fatalf("read headers end: %v", err)
	}
	if _, err := conn.Write([]byte(payload)); err != nil {
		t.Fatalf("write payload: %v", err)
	}
	if tc, ok := conn.(*net.TCPConn); ok {
		_ = tc.CloseWrite()
	}
	buf := make([]byte, len(payload))
	if _, err := io.ReadFull(reader, buf); err != nil {
		t.Fatalf("read payload: %v", err)
	}
	if string(buf) != payload {
		t.Fatalf("expected echoed payload %q, got %q", payload, string(buf))
	}
}

func socksConnectEcho(t *testing.T, addr, host string, port int, payload string) {
	t.Helper()
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatalf("dial socks5 listener: %v", err)
	}
	defer conn.Close()
	handshakeNoAuth(t, conn)
	sendConnectDomain(t, conn, host, port)
	assertSOCKSReplyOK(t, conn)
	if _, err := conn.Write([]byte(payload)); err != nil {
		t.Fatalf("write payload: %v", err)
	}
	if tc, ok := conn.(*net.TCPConn); ok {
		_ = tc.CloseWrite()
	}
	buf := make([]byte, len(payload))
	if _, err := io.ReadFull(conn, buf); err != nil {
		t.Fatalf("read payload: %v", err)
	}
	if string(buf) != payload {
		t.Fatalf("expected echoed payload %q, got %q", payload, string(buf))
	}
}

func handshakeNoAuth(t *testing.T, conn net.Conn) {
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

func sendConnectDomain(t *testing.T, conn net.Conn, host string, port int) {
	t.Helper()
	payload := []byte{0x05, 0x01, 0x00, 0x03, byte(len(host))}
	payload = append(payload, []byte(host)...)
	payload = append(payload, byte(port>>8), byte(port))
	_, _ = conn.Write(payload)
}

func assertSOCKSReplyOK(t *testing.T, conn net.Conn) {
	t.Helper()
	resp := make([]byte, 10)
	if _, err := io.ReadFull(conn, resp); err != nil {
		t.Fatalf("connect reply: %v", err)
	}
	if resp[1] != 0x00 {
		t.Fatalf("expected socks5 success, got %x", resp[1])
	}
}
