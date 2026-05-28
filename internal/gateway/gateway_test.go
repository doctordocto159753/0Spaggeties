package gateway_test

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"falafel/internal/gateway"
	"falafel/internal/logging"
	"falafel/internal/observability"
	"falafel/internal/transport"
)

// fakeDialer satisfies transport.StreamDialer. It records the target it
// was asked to dial and returns a pre-wired half of a pipe so tests can
// drive both directions.
type fakeDialer struct {
	target atomic.Pointer[transport.Target]
	pair   *fakePair
	err    error
}

type fakePair struct {
	clientSide *fakeStream
	upstream   *fakeStream
}

type fakeStream struct {
	reader *io.PipeReader
	writer *io.PipeWriter

	closedWrite atomic.Bool
	closed      atomic.Bool
}

func newFakePair() *fakePair {
	cr, uw := io.Pipe()
	ur, cw := io.Pipe()
	return &fakePair{
		clientSide: &fakeStream{reader: cr, writer: cw},
		upstream:   &fakeStream{reader: ur, writer: uw},
	}
}

func (s *fakeStream) Read(p []byte) (int, error)  { return s.reader.Read(p) }
func (s *fakeStream) Write(p []byte) (int, error) { return s.writer.Write(p) }
func (s *fakeStream) Close() error {
	s.closed.Store(true)
	_ = s.reader.Close()
	return s.writer.Close()
}
func (s *fakeStream) CloseWrite() error {
	s.closedWrite.Store(true)
	return s.writer.Close()
}

func (f *fakeDialer) DialStream(ctx context.Context, target transport.Target) (io.ReadWriteCloser, error) {
	if f.err != nil {
		return nil, f.err
	}
	f.target.Store(&target)
	return f.pair.clientSide, nil
}

func newTestGatewayWithBudget(t *testing.T, dialer transport.StreamDialer, dialBudget time.Duration) (*gateway.Gateway, string, context.CancelFunc) {
	t.Helper()
	ln := newLocalTCPListener(t)
	addr := ln.Addr().String()
	_ = ln.Close()
	g, err := gateway.New(gateway.Options{
		Addr:                 addr,
		Dialer:               dialer,
		Logger:               logging.New("test", logging.LevelInfo, false, io.Discard),
		EventSink:            observability.NoopSink{},
		Metrics:              observability.NewInMemoryMetrics(),
		MaxConnections:       8,
		IdleTimeout:          time.Second,
		ShutdownGrace:        500 * time.Millisecond,
		DialEstablishTimeout: dialBudget,
	})
	if err != nil {
		t.Fatalf("gateway.New: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	ready := make(chan struct{})
	go func() {
		close(ready)
		_ = g.Serve(ctx)
	}()
	<-ready
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		c, err := net.Dial("tcp", addr)
		if err == nil {
			_ = c.Close()
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	return g, addr, cancel
}

func TestGateway_EmitsEvents(t *testing.T) {
	pair := newFakePair()
	dialer := &fakeDialer{pair: pair}
	events := observability.NewRingBufferSink(32, true)
	metrics := observability.NewInMemoryMetrics()

	ln := newLocalTCPListener(t)
	addr := ln.Addr().String()
	_ = ln.Close()
	g, err := gateway.New(gateway.Options{
		Addr:           addr,
		Dialer:         dialer,
		Logger:         logging.New("test", logging.LevelInfo, false, io.Discard),
		EventSink:      events,
		Metrics:        metrics,
		MaxConnections: 8,
		IdleTimeout:    time.Second,
		ShutdownGrace:  500 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("gateway.New: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = g.Serve(ctx) }()

	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		c, err := net.Dial("tcp", addr)
		if err == nil {
			_ = c.Close()
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()
	_, _ = fmt.Fprintf(conn, "CONNECT example.com:443 HTTP/1.1\r\nHost: example.com:443\r\n\r\n")
	br := bufio.NewReader(conn)
	if err := readConnectEstablished(br); err != nil {
		t.Fatal(err)
	}
	_ = conn.Close()
	_ = pair.upstream.CloseWrite()
	time.Sleep(50 * time.Millisecond)

	snapshot := events.Snapshot()
	var foundStarted, foundAccepted, foundEstablished bool
	for _, evt := range snapshot {
		switch evt.Code {
		case "gateway.listen_started":
			foundStarted = true
		case "gateway.connection_accepted":
			foundAccepted = true
		case "gateway.stream_established":
			foundEstablished = true
		}
	}
	if !foundStarted || !foundAccepted || !foundEstablished {
		t.Fatalf("missing expected event codes in %+v", snapshot)
	}
}

func newTestGateway(t *testing.T, dialer transport.StreamDialer) (*gateway.Gateway, string, context.CancelFunc) {
	return newTestGatewayWithBudget(t, dialer, 0)
}

func TestGateway_CONNECTHandshakeAndStream(t *testing.T) {
	pair := newFakePair()
	dialer := &fakeDialer{pair: pair}
	_, addr, cancel := newTestGateway(t, dialer)
	defer cancel()

	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()

	_, _ = fmt.Fprintf(conn, "CONNECT example.com:443 HTTP/1.1\r\nHost: example.com:443\r\n\r\n")
	br := bufio.NewReader(conn)
	status, err := br.ReadString('\n')
	if err != nil {
		t.Fatalf("read status: %v", err)
	}
	if want := "HTTP/1.1 200 Connection Established"; !contains(status, want) {
		t.Fatalf("expected %q, got %q", want, status)
	}
	// Read the trailing blank line.
	if _, err := br.ReadString('\n'); err != nil {
		t.Fatalf("read blank line: %v", err)
	}

	// Send upstream-bound bytes; upstream side of the fake pair should see them.
	upstreamRead := make(chan []byte, 1)
	go func() {
		buf := make([]byte, 64)
		n, _ := pair.upstream.Read(buf)
		upstreamRead <- buf[:n]
	}()
	if _, err := conn.Write([]byte("hello-upstream")); err != nil {
		t.Fatalf("client write: %v", err)
	}
	select {
	case got := <-upstreamRead:
		if string(got) != "hello-upstream" {
			t.Fatalf("expected hello-upstream, got %q", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("upstream side never received bytes")
	}

	// Send downstream-bound bytes; client should read them via conn.
	if _, err := pair.upstream.Write([]byte("hello-downstream")); err != nil {
		t.Fatalf("upstream write: %v", err)
	}
	buf := make([]byte, 16)
	if _, err := io.ReadFull(br, buf); err != nil {
		t.Fatalf("client read: %v", err)
	}
	if string(buf) != "hello-downstream" {
		t.Fatalf("expected hello-downstream, got %q", buf)
	}

	got := dialer.target.Load()
	if got == nil || got.Host != "example.com" || got.Port != 443 {
		t.Fatalf("expected dialer to receive example.com:443, got %+v", got)
	}
}

func TestGateway_RejectsMalformedRequest(t *testing.T) {
	dialer := &fakeDialer{pair: newFakePair()}
	_, addr, cancel := newTestGateway(t, dialer)
	defer cancel()

	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()

	_, _ = fmt.Fprintf(conn, "GET / HTTP/1.1\r\n\r\n")
	resp, err := io.ReadAll(conn)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if !bytes.Contains(resp, []byte("400")) {
		t.Fatalf("expected 400 response, got %q", resp)
	}
}

func TestGateway_DialFailureProducesBadGateway(t *testing.T) {
	dialer := &fakeDialer{pair: newFakePair(), err: errors.New("upstream rejected")}
	_, addr, cancel := newTestGateway(t, dialer)
	defer cancel()

	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()

	_, _ = fmt.Fprintf(conn, "CONNECT example.com:443 HTTP/1.1\r\n\r\n")
	resp, err := io.ReadAll(conn)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if !bytes.Contains(resp, []byte("502")) {
		t.Fatalf("expected 502 response, got %q", resp)
	}
}

func TestGateway_BindErrorIsTypedSentinel(t *testing.T) {
	// Bind to a privileged port to provoke a bind failure on most CI
	// platforms; if we happen to be root, fall back to using a port
	// that's already taken.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skipf("could not probe: %v", err)
	}
	addr := ln.Addr().String()
	// Keep ln open so the second bind fails with "in use".
	defer ln.Close()

	g, err := gateway.New(gateway.Options{
		Addr:           addr,
		Dialer:         &fakeDialer{pair: newFakePair()},
		Logger:         logging.New("test", logging.LevelInfo, false, io.Discard),
		MaxConnections: 1,
		IdleTimeout:    time.Second,
		ShutdownGrace:  100 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("gateway.New: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	err = g.Serve(ctx)
	if err == nil {
		t.Fatal("expected bind error")
	}
	if !errors.Is(err, gateway.ErrBind) {
		t.Fatalf("expected ErrBind, got %v", err)
	}
}

// captureCtxDialer records the last context passed to DialStream.
type captureCtxDialer struct {
	inner  *fakeDialer
	stored atomic.Pointer[context.Context]
}

func (c *captureCtxDialer) DialStream(ctx context.Context, target transport.Target) (io.ReadWriteCloser, error) {
	p := ctx
	c.stored.Store(&p)
	return c.inner.DialStream(ctx, target)
}

func (c *captureCtxDialer) dialContext() context.Context {
	ptr := c.stored.Load()
	if ptr == nil {
		return nil
	}
	return *ptr
}

type blockingDialer struct{}

func (*blockingDialer) DialStream(ctx context.Context, _ transport.Target) (io.ReadWriteCloser, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

type lateSuccessDialer struct {
	pair    *fakePair
	release <-chan struct{}
}

func (d *lateSuccessDialer) DialStream(_ context.Context, _ transport.Target) (io.ReadWriteCloser, error) {
	<-d.release
	return d.pair.clientSide, nil
}

func readConnectEstablished(br *bufio.Reader) error {
	status, err := br.ReadString('\n')
	if err != nil {
		return err
	}
	if want := "HTTP/1.1 200 Connection Established"; !contains(status, want) {
		return fmt.Errorf("status: %q", status)
	}
	if _, err := br.ReadString('\n'); err != nil {
		return err
	}
	return nil
}

func TestGateway_DialContextNotCanceledImmediatelyAfterSuccess(t *testing.T) {
	pair := newFakePair()
	probe := &captureCtxDialer{inner: &fakeDialer{pair: pair}}
	_, addr, cancel := newTestGateway(t, probe)
	defer cancel()

	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()

	_, _ = fmt.Fprintf(conn, "CONNECT example.com:443 HTTP/1.1\r\nHost: example.com:443\r\n\r\n")
	br := bufio.NewReader(conn)
	if err := readConnectEstablished(br); err != nil {
		t.Fatal(err)
	}

	dctx := probe.dialContext()
	if dctx == nil {
		t.Fatal("missing dial context")
	}
	select {
	case <-dctx.Done():
		t.Fatalf("dial context canceled before live pump: %v", dctx.Err())
	default:
	}

	if _, err := conn.Write([]byte("ping")); err != nil {
		t.Fatalf("write: %v", err)
	}
	buf := make([]byte, 4)
	if _, err := io.ReadFull(pair.upstream, buf); err != nil {
		t.Fatalf("upstream read: %v", err)
	}
	if string(buf) != "ping" {
		t.Fatalf("upstream got %q", buf)
	}
}

func TestGateway_PreStreamTimeoutStillFailsHungDial(t *testing.T) {
	_, addr, cancel := newTestGatewayWithBudget(t, &blockingDialer{}, 150*time.Millisecond)
	defer cancel()

	start := time.Now()
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()
	_, _ = fmt.Fprintf(conn, "CONNECT example.com:443 HTTP/1.1\r\n\r\n")
	resp, err := io.ReadAll(conn)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if time.Since(start) > 3*time.Second {
		t.Fatal("expected bounded failure before long wait")
	}
	if !bytes.Contains(resp, []byte("502")) {
		t.Fatalf("expected 502, got %q", resp)
	}
}

func TestGateway_ClientDisconnectEventuallyTearsDownDialContext(t *testing.T) {
	pair := newFakePair()
	probe := &captureCtxDialer{inner: &fakeDialer{pair: pair}}
	_, addr, cancel := newTestGateway(t, probe)
	defer cancel()

	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	_, _ = fmt.Fprintf(conn, "CONNECT example.com:443 HTTP/1.1\r\nHost: example.com:443\r\n\r\n")
	br := bufio.NewReader(conn)
	if err := readConnectEstablished(br); err != nil {
		_ = conn.Close()
		t.Fatal(err)
	}
	dctx := probe.dialContext()
	if dctx == nil {
		_ = conn.Close()
		t.Fatal("missing dial context")
	}
	select {
	case <-dctx.Done():
		_ = conn.Close()
		t.Fatal("dial context canceled too early")
	default:
	}
	_ = conn.Close()
	// Closing the CONNECT client frees the client→stream copy goroutine but the
	// reciprocal copy waits on Reads from fake clientSide unless the upstream pipe
	// signals EOF via CloseWrite — mirror a relay sending FIN on its side.
	_ = pair.upstream.CloseWrite()
	select {
	case <-dctx.Done():
	case <-time.After(3 * time.Second):
		t.Fatal("dial context not canceled after pump teardown")
	}
}

func TestGateway_ServeCancelPropagatesToDialContext(t *testing.T) {
	pair := newFakePair()
	probe := &captureCtxDialer{inner: &fakeDialer{pair: pair}}
	_, addr, cancel := newTestGateway(t, probe)
	defer cancel()

	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()
	_, _ = fmt.Fprintf(conn, "CONNECT example.com:443 HTTP/1.1\r\nHost: example.com:443\r\n\r\n")
	br := bufio.NewReader(conn)
	if err := readConnectEstablished(br); err != nil {
		t.Fatal(err)
	}
	dctx := probe.dialContext()
	cancel()
	select {
	case <-dctx.Done():
	case <-time.After(3 * time.Second):
		t.Fatal("dial context not canceled when gateway stops")
	}
	_ = conn.Close()
}

func TestGateway_LateSuccessAfterBudgetClosesStreamWith502(t *testing.T) {
	release := make(chan struct{})
	pair := newFakePair()
	late := &lateSuccessDialer{pair: pair, release: release}
	_, addr, cancel := newTestGatewayWithBudget(t, late, 40*time.Millisecond)
	defer cancel()

	go func() {
		time.Sleep(80 * time.Millisecond)
		close(release)
	}()

	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()
	_, _ = fmt.Fprintf(conn, "CONNECT example.com:443 HTTP/1.1\r\n\r\n")
	resp, err := io.ReadAll(conn)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if !bytes.Contains(resp, []byte("502")) {
		t.Fatalf("expected 502 when establish timer wins, got %q", resp)
	}
}

func contains(haystack, needle string) bool { return bytes.Contains([]byte(haystack), []byte(needle)) }
