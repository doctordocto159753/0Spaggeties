package transport_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"falafel/internal/transport"
)

// newLocalTCPConnPair returns two endpoints of a localhost TCP connection.
// Unlike net.Pipe, *net.TCPConn exposes CloseWrite on all supported Falafel
// targets (including Windows), which keeps Pump half-close coverage portable.
func newLocalTCPConnPair(tb testing.TB) (net.Conn, net.Conn) {
	tb.Helper()
	ln := newLocalTCPListener(tb)

	type acceptResult struct {
		c   net.Conn
		err error
	}
	ch := make(chan acceptResult, 1)
	go func() {
		defer ln.Close()
		c, err := ln.Accept()
		ch <- acceptResult{c: c, err: err}
	}()

	dialer, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		tb.Fatalf("dial: %v", err)
	}

	res := <-ch
	if res.err != nil {
		_ = dialer.Close()
		tb.Fatalf("accept: %v", res.err)
	}
	peer := res.c

	for _, c := range []net.Conn{dialer, peer} {
		if tcp, ok := c.(*net.TCPConn); ok {
			_ = tcp.SetLinger(0)
			_ = tcp.SetNoDelay(true)
		}
	}
	return dialer, peer
}

// duplexPair mirrors gateway wiring: RelayClient/RelayUpstream are the halves Pump owns,
// while Browser and UpstreamPeer simulate the respective remote endpoints under test control.
type duplexPair struct {
	RelayClient   net.Conn
	RelayUpstream net.Conn
	Browser       net.Conn
	UpstreamPeer  net.Conn
}

func newDuplexPair(tb testing.TB) *duplexPair {
	tb.Helper()
	rc, browser := newLocalTCPConnPair(tb)
	ru, upstreamPeer := newLocalTCPConnPair(tb)
	tb.Cleanup(func() {
		_ = rc.Close()
		_ = ru.Close()
		_ = browser.Close()
		_ = upstreamPeer.Close()
	})
	return &duplexPair{RelayClient: rc, RelayUpstream: ru, Browser: browser, UpstreamPeer: upstreamPeer}
}

func halfCloseNet(tb testing.TB, c net.Conn) {
	tb.Helper()
	type halfCloser interface {
		CloseWrite() error
	}
	hc, ok := c.(halfCloser)
	if !ok {
		tb.Fatalf("CloseWrite unsupported on %T — cannot exercise pump half-close semantics", c)
	}
	if err := hc.CloseWrite(); err != nil {
		tb.Fatalf("CloseWrite: %v", err)
	}
}

// meterConn wraps a net.Conn so tests assert pump traffic totals without touching relay halves directly.
type meterConn struct {
	net.Conn
	readBytes  atomic.Uint64
	writeBytes atomic.Uint64
}

func wrapMeterConn(c net.Conn) *meterConn { return &meterConn{Conn: c} }

func (m *meterConn) Read(p []byte) (int, error) {
	n, err := m.Conn.Read(p)
	if n > 0 {
		m.readBytes.Add(uint64(n))
	}
	return n, err
}

func (m *meterConn) Write(p []byte) (int, error) {
	n, err := m.Conn.Write(p)
	if n > 0 {
		m.writeBytes.Add(uint64(n))
	}
	return n, err
}

func (m *meterConn) Close() error { return m.Conn.Close() }

func (m *meterConn) CloseWrite() error {
	type halfCloser interface {
		CloseWrite() error
	}
	if hc, ok := m.Conn.(halfCloser); ok {
		return hc.CloseWrite()
	}
	return nil
}

type closeWriteSpy struct {
	net.Conn
	closeWrites atomic.Int32
}

func wrapCloseWriteSpy(c net.Conn) *closeWriteSpy { return &closeWriteSpy{Conn: c} }

func (s *closeWriteSpy) CloseWrite() error {
	s.closeWrites.Add(1)
	type halfCloser interface {
		CloseWrite() error
	}
	if hc, ok := s.Conn.(halfCloser); ok {
		return hc.CloseWrite()
	}
	return nil
}

func (s *closeWriteSpy) Close() error { return s.Conn.Close() }

type closeSpy struct {
	net.Conn
	closes atomic.Int32
}

func wrapCloseSpy(c net.Conn) *closeSpy { return &closeSpy{Conn: c} }

func (s *closeSpy) Close() error {
	s.closes.Add(1)
	return s.Conn.Close()
}

func (s *closeSpy) CloseWrite() error {
	type halfCloser interface {
		CloseWrite() error
	}
	if hc, ok := s.Conn.(halfCloser); ok {
		return hc.CloseWrite()
	}
	return nil
}

// runNetPumpCycle executes one idle Pump iteration between independent duplex pipes.
// Every conn is closed before returning — callers use this for goroutine / FD budgets.
func runNetPumpCycle(tb testing.TB, pool *transport.BufferPool) {
	tb.Helper()
	rc, browser := newLocalTCPConnPair(tb)
	ru, upstreamPeer := newLocalTCPConnPair(tb)
	defer func() {
		_ = rc.Close()
		_ = ru.Close()
		_ = browser.Close()
		_ = upstreamPeer.Close()
	}()
	done := make(chan error, 1)
	go func() {
		done <- transport.Pump(context.Background(), rc, ru, pool)
	}()
	halfCloseNet(tb, browser)
	halfCloseNet(tb, upstreamPeer)
	select {
	case err := <-done:
		if err != nil {
			tb.Fatalf("Pump returned unexpected error: %v", err)
		}
	case <-time.After(5 * time.Second):
		tb.Fatal("Pump did not exit")
	}
}

func TestPump_BidirectionalCopy(t *testing.T) {
	d := newDuplexPair(t)
	pool := transport.NewBufferPool(0)

	clientMeter := wrapMeterConn(d.RelayClient)
	upstreamMeter := wrapMeterConn(d.RelayUpstream)

	clientReads := make(chan pumpSegment, 128)
	upReads := make(chan pumpSegment, 128)
	clientSeen := instrumentReads(clientMeter, clientReads)
	upSeen := instrumentReads(upstreamMeter, upReads)

	pumpDone := make(chan error, 1)
	go func() {
		pumpDone <- transport.Pump(context.Background(), clientSeen, upSeen, pool)
	}()

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		if _, err := d.Browser.Write([]byte("hello")); err != nil {
			t.Errorf("browser write hello: %v", err)
			return
		}
		halfCloseNet(t, d.Browser)
	}()
	go func() {
		defer wg.Done()
		if _, err := d.UpstreamPeer.Write([]byte("world")); err != nil {
			t.Errorf("upstream peer write world: %v", err)
			return
		}
		halfCloseNet(t, d.UpstreamPeer)
	}()

	bufPeerUpstream := make([]byte, 5)
	if _, err := io.ReadFull(d.UpstreamPeer, bufPeerUpstream); err != nil {
		t.Fatalf("upstream peer must observe forwarded hello before EOF: %v", err)
	}
	if string(bufPeerUpstream) != "hello" {
		t.Fatalf("upstream peer expected hello, got %q", bufPeerUpstream)
	}

	bufBrowser := make([]byte, 5)
	if _, err := io.ReadFull(d.Browser, bufBrowser); err != nil {
		t.Fatalf("browser must observe forwarded world before EOF: %v", err)
	}
	if string(bufBrowser) != "world" {
		t.Fatalf("browser expected world, got %q", bufBrowser)
	}

	wg.Wait()

	var pumpErr error
	select {
	case pumpErr = <-pumpDone:
	case <-time.After(5 * time.Second):
		t.Fatal("Pump did not return after full duplex EOF")
	}
	if pumpErr != nil {
		t.Fatalf("Pump returned error: %v", pumpErr)
	}

	drainCopyTaps(t, clientReads, upReads, []byte("hello"), []byte("world"))

	if clientMeter.readBytes.Load() != 5 || clientMeter.writeBytes.Load() != 5 {
		t.Fatalf("relay-client meter mismatch: read=%d write=%d", clientMeter.readBytes.Load(), clientMeter.writeBytes.Load())
	}
	if upstreamMeter.readBytes.Load() != 5 || upstreamMeter.writeBytes.Load() != 5 {
		t.Fatalf("relay-upstream meter mismatch: read=%d write=%d", upstreamMeter.readBytes.Load(), upstreamMeter.writeBytes.Load())
	}
}

type pumpSegment struct {
	payload []byte
	err     error
}

func instrumentReads(inner net.Conn, sink chan<- pumpSegment) net.Conn {
	return &readTapConn{Conn: inner, sink: sink}
}

type readTapConn struct {
	net.Conn
	sink chan<- pumpSegment
}

func (r *readTapConn) Read(p []byte) (int, error) {
	n, err := r.Conn.Read(p)
	if n > 0 {
		buf := append([]byte(nil), p[:n]...)
		r.sink <- pumpSegment{payload: buf}
	}
	if err != nil && !errors.Is(err, io.EOF) {
		r.sink <- pumpSegment{err: err}
	}
	return n, err
}

func (r *readTapConn) Write(p []byte) (int, error) { return r.Conn.Write(p) }
func (r *readTapConn) Close() error                { return r.Conn.Close() }

func (r *readTapConn) CloseWrite() error {
	type halfCloser interface {
		CloseWrite() error
	}
	if hc, ok := r.Conn.(halfCloser); ok {
		return hc.CloseWrite()
	}
	return nil
}

func drainCopyTaps(tb testing.TB, clientReads, upReads <-chan pumpSegment, wantHello, wantWorld []byte) {
	tb.Helper()
	deadline := time.After(3 * time.Second)
	gotHello := make([]byte, 0, len(wantHello))
	gotWorld := make([]byte, 0, len(wantWorld))

	for len(gotHello) < len(wantHello) || len(gotWorld) < len(wantWorld) {
		select {
		case seg := <-clientReads:
			if seg.err != nil {
				tb.Fatalf("unexpected client-path tap error: %v", seg.err)
			}
			gotHello = append(gotHello, seg.payload...)
			if len(gotHello) > len(wantHello) {
				tb.Fatalf("tap read excess bytes on client relay side")
			}
		case seg := <-upReads:
			if seg.err != nil {
				tb.Fatalf("unexpected upstream-path tap error: %v", seg.err)
			}
			gotWorld = append(gotWorld, seg.payload...)
			if len(gotWorld) > len(wantWorld) {
				tb.Fatalf("tap read excess bytes on upstream relay side")
			}
		case <-deadline:
			tb.Fatalf("timed out draining taps (hello=%q world=%q)", gotHello, gotWorld)
		}
	}

	if !bytes.Equal(gotHello, wantHello) || !bytes.Equal(gotWorld, wantWorld) {
		tb.Fatalf("tap mismatch hello=%q world=%q", gotHello, gotWorld)
	}
}

func TestPump_OneSidedEOFTriggersHalfClose(t *testing.T) {
	d := newDuplexPair(t)
	pool := transport.NewBufferPool(0)

	upstreamSpy := wrapCloseWriteSpy(d.RelayUpstream)

	pumpDone := make(chan error, 1)
	go func() {
		pumpDone <- transport.Pump(context.Background(), d.RelayClient, upstreamSpy, pool)
	}()

	halfCloseNet(t, d.Browser)

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		if _, err := d.UpstreamPeer.Write([]byte("late")); err != nil {
			t.Errorf("upstream peer write: %v", err)
			return
		}
		halfCloseNet(t, d.UpstreamPeer)
	}()

	got, err := io.ReadAll(d.Browser)
	if err != nil {
		t.Fatalf("browser read: %v", err)
	}
	if string(got) != "late" {
		t.Fatalf("expected late, got %q", got)
	}

	wg.Wait()

	select {
	case err := <-pumpDone:
		if err != nil {
			t.Fatalf("Pump returned: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Pump did not return after EOF propagation")
	}

	if upstreamSpy.closeWrites.Load() == 0 {
		t.Fatal("expected Pump to invoke CloseWrite on upstream relay conn after client EOF")
	}
}

func TestPump_ContextCancellationClosesStreams(t *testing.T) {
	rc, browser := newLocalTCPConnPair(t)
	ru, upstreamPeer := newLocalTCPConnPair(t)
	clientSpy := wrapCloseSpy(rc)
	upstreamSpy := wrapCloseSpy(ru)
	defer func() {
		_ = browser.Close()
		_ = upstreamPeer.Close()
	}()

	pool := transport.NewBufferPool(0)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- transport.Pump(ctx, clientSpy, upstreamSpy, pool)
	}()

	cancel()

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Pump did not return after context cancel")
	}

	if clientSpy.closes.Load() == 0 || upstreamSpy.closes.Load() == 0 {
		t.Fatalf("expected Pump to Close both relay halves on cancellation (client=%d upstream=%d)",
			clientSpy.closes.Load(), upstreamSpy.closes.Load())
	}
}

func TestPump_NoGoroutineLeak(t *testing.T) {
	startGoroutines := runtime.NumGoroutine()
	pool := transport.NewBufferPool(0)
	for i := 0; i < 25; i++ {
		runNetPumpCycle(t, pool)
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if runtime.NumGoroutine() <= startGoroutines+2 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("goroutine leak: started with %d, now %d", startGoroutines, runtime.NumGoroutine())
}

func TestBufferPool_ReturnsCorrectSize(t *testing.T) {
	pool := transport.NewBufferPool(1024)
	b := pool.Get()
	if len(b) != 1024 {
		t.Fatalf("expected 1024 bytes, got %d", len(b))
	}
	pool.Put(b)
	pool.Put(make([]byte, 7))
}

func TestPump_FallsBackToFullCloseWithoutHalfCloser(t *testing.T) {
	d := newDuplexPair(t)
	pool := transport.NewBufferPool(0)

	done := make(chan error, 1)
	go func() {
		done <- transport.Pump(context.Background(), rwcOnly{d.RelayClient}, rwcOnly{d.RelayUpstream}, pool)
	}()

	if _, err := d.Browser.Write([]byte("hi")); err != nil {
		t.Fatalf("browser write: %v", err)
	}

	buf := make([]byte, len("hi"))
	if _, err := io.ReadFull(d.UpstreamPeer, buf); err != nil {
		t.Fatalf("upstream peer read full: %v", err)
	}
	if string(buf) != "hi" {
		t.Fatalf("expected forwarded hi, got %q", buf)
	}

	// Close user leg so Pump's relay→upstream copy observes EOF client-side.
	_ = d.Browser.Close()

	go func() { _ = d.UpstreamPeer.Close() }()

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Pump did not return when stream closed without HalfCloser")
	}
}

// rwcOnly hides HalfCloser so Pump exercises the TCP-less fallback path.
type rwcOnly struct {
	io.ReadWriteCloser
}
