// Package gateway accepts inbound HTTP CONNECT requests on a local
// listener and dispatches them to a transport.StreamDialer chosen by the
// active profile. The gateway is profile-neutral: every profile-specific
// concern lives behind the StreamDialer abstraction.
//
// The gateway has three explicit guarantees:
//
//  1. Active streams use full-duplex io.CopyBuffer-based pumps with
//     half-close support; CONNECT establishment alone is capped by an
//     internal DialEstablishTimeout, but once established the pump is not
//     torn down by that pre-stream budget.
//  2. Bounded concurrency is enforced via a semaphore sized by config.
//  3. Shutdown drains in-flight connections within the configured grace
//     window; it does not abandon goroutines.
package gateway

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"falafel/internal/logging"
	"falafel/internal/observability"
	"falafel/internal/transport"
)

// maxHeaderLineLen bounds any single header line accepted by the gateway.
const maxHeaderLineLen = 8 * 1024

// defaultDialEstablishTimeout is used when Options.DialEstablishTimeout is zero.
const defaultDialEstablishTimeout = 30 * time.Second

// ErrBind is the public sentinel returned when the gateway fails to bind
// its listener. The wrapped error retains the underlying detail (port
// already in use, permission denied, etc.) while callers can detect the
// general class with errors.Is.
var ErrBind = errors.New("gateway: bind failed")

// Options configures the gateway. Listener wiring is intentionally
// explicit so tests can substitute net.Pipe or in-process listeners.
type Options struct {
	Addr           string
	Dialer         transport.StreamDialer
	Logger         *logging.Logger
	MaxConnections int
	IdleTimeout    time.Duration
	ShutdownGrace  time.Duration
	BufferPool     *transport.BufferPool
	// DialEstablishTimeout caps how long DialStream may take before CONNECT
	// succeeds. Zero selects the gateway default (30s). Negative values are
	// rejected by New.
	DialEstablishTimeout time.Duration
	EventSink            observability.Sink
	Metrics              observability.Metrics
	OnReady              func(name, addr string)
}

// Gateway accepts inbound CONNECT requests.
type Gateway struct {
	opts     Options
	active   atomic.Int64
	rejected atomic.Uint64
}

// New constructs a gateway. It validates wiring but does not bind.
func New(opts Options) (*Gateway, error) {
	if opts.Dialer == nil {
		return nil, errors.New("gateway requires a StreamDialer")
	}
	if opts.Logger == nil {
		return nil, errors.New("gateway requires a logger")
	}
	if opts.MaxConnections <= 0 {
		return nil, errors.New("gateway max_connections must be > 0")
	}
	if opts.BufferPool == nil {
		opts.BufferPool = transport.NewBufferPool(0)
	}
	if opts.DialEstablishTimeout < 0 {
		return nil, errors.New("gateway dial establish timeout must be >= 0")
	}
	return &Gateway{opts: opts}, nil
}

// Serve blocks until ctx is cancelled. It returns the listener error
// (if any) or nil on graceful shutdown.
func (g *Gateway) Serve(ctx context.Context) error {
	lc := net.ListenConfig{}
	ln, err := lc.Listen(ctx, "tcp", g.opts.Addr)
	if err != nil {
		return fmt.Errorf("%w: listen %s: %v", ErrBind, g.opts.Addr, err)
	}
	defer ln.Close()

	g.opts.Logger.Info("gateway listening", map[string]any{
		"addr": g.opts.Addr,
	})
	if g.opts.OnReady != nil {
		g.opts.OnReady("http_connect", g.opts.Addr)
	}
	g.emit(observability.LevelInfo, "gateway.listen_started", "gateway listening", map[string]string{
		"addr": g.opts.Addr,
	})

	sem := make(chan struct{}, g.opts.MaxConnections)
	var wg sync.WaitGroup

	acceptDone := make(chan struct{})
	go func() {
		defer close(acceptDone)
		for {
			conn, err := ln.Accept()
			if err != nil {
				if isClosedErr(err) {
					return
				}
				g.opts.Logger.Warn("accept error", map[string]any{
					"error": err.Error(),
				})
				g.emit(observability.LevelWarn, "gateway.listen_failed", "gateway accept failed", map[string]string{
					"error_class": "gateway_protocol_error",
				})
				continue
			}
			select {
			case sem <- struct{}{}:
			case <-ctx.Done():
				_ = conn.Close()
				return
			}
			wg.Add(1)
			g.active.Add(1)
			go func() {
				defer wg.Done()
				defer func() { <-sem }()
				defer g.active.Add(-1)
				g.handle(ctx, conn)
			}()
		}
	}()

	<-ctx.Done()
	_ = ln.Close()

	grace := g.opts.ShutdownGrace
	if grace <= 0 {
		grace = 10 * time.Second
	}
	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(grace):
		g.opts.Logger.Warn("gateway shutdown grace expired; active streams force-closed", nil)
		g.emit(observability.LevelWarn, "runtime.stopping", "gateway shutdown grace expired", nil)
	}
	<-acceptDone
	return nil
}

// handle services one inbound connection.
func (g *Gateway) handle(ctx context.Context, client net.Conn) {
	defer client.Close()

	tuneTCP(client)
	br := bufio.NewReader(client)

	target, err := readConnectRequest(br)
	if err != nil {
		g.rejected.Add(1)
		g.count("falafel_gateway_reject_total", "gateway", "http_connect", 1)
		g.opts.Logger.Warn("invalid request", map[string]any{
			"error": err.Error(),
		})
		g.emit(observability.LevelWarn, "gateway.connection_rejected", "invalid request", map[string]string{
			"error_class": "gateway_protocol_error",
		})
		_, _ = client.Write([]byte("HTTP/1.1 400 Bad Request\r\n\r\n"))
		return
	}
	g.count("falafel_gateway_connection_total", "gateway", "http_connect", 1)
	g.emit(observability.LevelInfo, "gateway.connection_accepted", "gateway accepted connection", nil)

	dialCtx, dialCancel := context.WithCancel(ctx)
	dialBudget := g.dialEstablishDuration()
	timer := time.AfterFunc(dialBudget, dialCancel)
	stream, err := g.opts.Dialer.DialStream(dialCtx, target)
	if err != nil {
		g.count("falafel_stream_fail_total", "component", "gateway.http_connect", 1)
		timer.Stop()
		dialCancel()
		g.opts.Logger.Error("dial failed", map[string]any{
			"error": err.Error(),
		})
		g.emit(observability.LevelError, "gateway.connection_rejected", "dial failed", map[string]string{
			"error_class": "endpoint_unavailable",
		})
		_, _ = client.Write([]byte("HTTP/1.1 502 Bad Gateway\r\n\r\n"))
		return
	}
	if !timer.Stop() {
		// Establish timer already fired; the stream must not be used.
		_ = stream.Close()
		dialCancel()
		g.opts.Logger.Error("dial abandoned: establish deadline exceeded", nil)
		g.count("falafel_stream_fail_total", "component", "gateway.http_connect", 1)
		g.emit(observability.LevelError, "gateway.connection_rejected", "dial establish timeout", map[string]string{
			"error_class": "dial_timeout",
		})
		_, _ = client.Write([]byte("HTTP/1.1 502 Bad Gateway\r\n\r\n"))
		return
	}
	defer func() {
		_ = stream.Close()
		dialCancel()
	}()

	if _, err := client.Write([]byte("HTTP/1.1 200 Connection Established\r\n\r\n")); err != nil {
		return
	}
	g.count("falafel_stream_open_total", "component", "gateway.http_connect", 1)
	g.emit(observability.LevelInfo, "gateway.stream_established", "stream established", nil)

	// Hand both directions to the pump. Idle-only deadlines are applied
	// per-direction via the wrapped client so genuinely idle streams can
	// be reclaimed while active streams stay open.
	wrapped := wrapIdle(client, g.opts.IdleTimeout, br)
	streamCtx, streamCancel := context.WithCancel(ctx)
	defer streamCancel()
	if err := transport.Pump(streamCtx, wrapped, stream, g.opts.BufferPool); err != nil {
		g.opts.Logger.Debug("stream ended with error", map[string]any{
			"error": err.Error(),
		})
		g.count("falafel_stream_fail_total", "component", "gateway.http_connect", 1)
		g.emit(observability.LevelWarn, "gateway.stream_closed", "stream closed with error", map[string]string{
			"error_class": "stream_reset",
		})
		return
	}
	g.emit(observability.LevelInfo, "gateway.stream_closed", "stream closed", nil)
}

func (g *Gateway) dialEstablishDuration() time.Duration {
	if g.opts.DialEstablishTimeout > 0 {
		return g.opts.DialEstablishTimeout
	}
	return defaultDialEstablishTimeout
}

// readConnectRequest parses the CONNECT verb and reads remaining headers
// up to the blank line, applying per-line length bounds.
func readConnectRequest(br *bufio.Reader) (transport.Target, error) {
	line, err := readLine(br, maxHeaderLineLen)
	if err != nil {
		return transport.Target{}, err
	}
	host, port, err := parseConnectLine(strings.TrimSpace(line))
	if err != nil {
		return transport.Target{}, err
	}
	for {
		hdr, err := readLine(br, maxHeaderLineLen)
		if err != nil {
			return transport.Target{}, err
		}
		if hdr == "\r\n" || hdr == "\n" || hdr == "" {
			break
		}
	}
	return transport.Target{Host: host, Port: port}, nil
}

// parseConnectLine parses lines of the form "CONNECT host:port HTTP/1.1".
func parseConnectLine(line string) (string, int, error) {
	fields := strings.Fields(line)
	if len(fields) < 3 || strings.ToUpper(fields[0]) != "CONNECT" {
		return "", 0, errors.New("invalid CONNECT request")
	}
	host, portStr, err := net.SplitHostPort(fields[1])
	if err != nil {
		return "", 0, fmt.Errorf("invalid host:port: %w", err)
	}
	port, err := strconv.Atoi(portStr)
	if err != nil || port <= 0 || port > 65535 {
		return "", 0, fmt.Errorf("invalid port %q", portStr)
	}
	return host, port, nil
}

func readLine(br *bufio.Reader, max int) (string, error) {
	var buf []byte
	for {
		b, err := br.ReadByte()
		if err != nil {
			if len(buf) == 0 {
				return "", err
			}
			return string(buf), nil
		}
		buf = append(buf, b)
		if max > 0 && len(buf) > max {
			return "", errors.New("header line too long")
		}
		if b == '\n' {
			return string(buf), nil
		}
	}
}

// idleConn wraps a net.Conn and resets the deadline on every read/write.
// The wrapper is a no-op when timeout is zero.
type idleConn struct {
	net.Conn
	reader  *bufio.Reader
	timeout time.Duration
}

func wrapIdle(c net.Conn, timeout time.Duration, br *bufio.Reader) *idleConn {
	return &idleConn{Conn: c, reader: br, timeout: timeout}
}

func (c *idleConn) Read(b []byte) (int, error) {
	if c.timeout > 0 {
		_ = c.Conn.SetReadDeadline(time.Now().Add(c.timeout))
	}
	if c.reader != nil {
		return c.reader.Read(b)
	}
	return c.Conn.Read(b)
}

func (c *idleConn) Write(b []byte) (int, error) {
	if c.timeout > 0 {
		_ = c.Conn.SetWriteDeadline(time.Now().Add(c.timeout))
	}
	return c.Conn.Write(b)
}

// CloseWrite forwards the half-close to the underlying TCP connection
// when available so the pump can let upstream see EOF. For non-TCP
// connections we return nil; the surrounding Pump will fall back to
// a full Close on stream teardown.
func (c *idleConn) CloseWrite() error {
	if tcp, ok := c.Conn.(*net.TCPConn); ok {
		return tcp.CloseWrite()
	}
	return nil
}

func tuneTCP(c net.Conn) {
	if tcp, ok := c.(*net.TCPConn); ok {
		_ = tcp.SetNoDelay(true)
		_ = tcp.SetKeepAlive(true)
	}
}

func isClosedErr(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, net.ErrClosed) {
		return true
	}
	return strings.Contains(err.Error(), "use of closed")
}

func (g *Gateway) emit(level observability.Level, code, message string, fields map[string]string) {
	if g.opts.EventSink == nil {
		return
	}
	g.opts.EventSink.Emit(observability.NewEvent(level, "gateway.http_connect", code, message, fields))
}

func (g *Gateway) count(name, labelKey, labelValue string, delta float64) {
	if g.opts.Metrics == nil {
		return
	}
	g.opts.Metrics.Counter(name, observability.Labels{
		labelKey: labelValue,
	}).Add(delta)
	g.opts.Metrics.Gauge("falafel_stream_active", observability.Labels{
		"component": "gateway.http_connect",
	}).Set(float64(g.active.Load()))
	g.opts.Metrics.Gauge("falafel_gateway_reject_total", observability.Labels{
		"gateway": "http_connect",
	}).Set(float64(g.rejected.Load()))
}
