package gateway_test

import (
	"context"
	"io"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"falafel/internal/gateway"
	"falafel/internal/logging"
	"falafel/internal/transport"
)

type fakeSOCKSPair struct {
	clientSide io.ReadWriteCloser
	upstream   io.ReadWriteCloser
}

func newFakeSOCKSPair() *fakeSOCKSPair {
	left, right := net.Pipe()
	return &fakeSOCKSPair{clientSide: left, upstream: right}
}

type fakeSOCKSDialer struct {
	target atomic.Pointer[transport.Target]
	pair   *fakeSOCKSPair
	err    error
}

func (d *fakeSOCKSDialer) DialStream(ctx context.Context, target transport.Target) (io.ReadWriteCloser, error) {
	if d.err != nil {
		return nil, d.err
	}
	d.target.Store(&target)
	return d.pair.clientSide, nil
}

func startSOCKS5(t *testing.T, opts gateway.SOCKS5Options) (string, context.CancelFunc) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen probe: %v", err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()
	opts.Addr = addr
	opts.Logger = logging.New("test", logging.LevelInfo, false, io.Discard)
	if opts.MaxConnections == 0 {
		opts.MaxConnections = 8
	}
	gw, err := gateway.NewSOCKS5(opts)
	if err != nil {
		t.Fatalf("NewSOCKS5: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		_ = gw.Serve(ctx)
	}()
	waitDeadline := time.Now().Add(time.Second)
	for time.Now().Before(waitDeadline) {
		c, err := net.Dial("tcp", addr)
		if err == nil {
			_ = c.Close()
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	return addr, cancel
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
	p := []byte{0x05, 0x01, 0x00, 0x03, byte(len(host))}
	p = append(p, []byte(host)...)
	p = append(p, byte(port>>8), byte(port))
	_, _ = conn.Write(p)
}

func TestSOCKS5_NoAuth_ConnectDomain(t *testing.T) {
	pair := newFakeSOCKSPair()
	dialer := &fakeSOCKSDialer{pair: pair}
	addr, cancel := startSOCKS5(t, gateway.SOCKS5Options{Dialer: dialer, AuthMode: gateway.SOCKS5AuthNone})
	defer cancel()

	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()
	handshakeNoAuth(t, conn)
	sendConnectDomain(t, conn, "example.com", 443)
	resp := make([]byte, 10)
	if _, err := io.ReadFull(conn, resp); err != nil {
		t.Fatalf("connect reply read: %v", err)
	}
	if resp[1] != 0x00 {
		t.Fatalf("expected success, got %x", resp[1])
	}
	got := dialer.target.Load()
	if got == nil || got.Host != "example.com" || got.Port != 443 {
		t.Fatalf("unexpected target: %+v", got)
	}
}

func TestSOCKS5_UserPass_Failure(t *testing.T) {
	addr, cancel := startSOCKS5(t, gateway.SOCKS5Options{
		Dialer:         &fakeSOCKSDialer{pair: newFakeSOCKSPair()},
		AuthMode:       gateway.SOCKS5AuthPassword,
		Username:       "u",
		Password:       "p",
		MaxConnections: 8,
	})
	defer cancel()
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()

	_, _ = conn.Write([]byte{0x05, 0x01, 0x02})
	r := make([]byte, 2)
	_, _ = io.ReadFull(conn, r)
	if r[1] != 0x02 {
		t.Fatalf("expected password method, got %x", r[1])
	}
	// auth v1, ulen=1 'x', plen=1 'y'
	_, _ = conn.Write([]byte{0x01, 0x01, 'x', 0x01, 'y'})
	authReply := make([]byte, 2)
	_, _ = io.ReadFull(conn, authReply)
	if authReply[1] == 0x00 {
		t.Fatal("expected auth failure")
	}
}

func TestSOCKS5_DialFailureReturnsFailureReply(t *testing.T) {
	addr, cancel := startSOCKS5(t, gateway.SOCKS5Options{
		Dialer: &fakeSOCKSDialer{pair: newFakeSOCKSPair(), err: context.DeadlineExceeded},
	})
	defer cancel()
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()
	handshakeNoAuth(t, conn)
	sendConnectDomain(t, conn, "example.com", 443)
	resp := make([]byte, 10)
	_, _ = io.ReadFull(conn, resp)
	if resp[1] == 0x00 {
		t.Fatal("expected failure reply")
	}
}

func TestSOCKS5_NoEarlySuccessBeforeDial(t *testing.T) {
	block := make(chan struct{})
	dialer := transport.StreamDialerFunc(func(ctx context.Context, target transport.Target) (io.ReadWriteCloser, error) {
		<-block
		return nil, context.DeadlineExceeded
	})
	addr, cancel := startSOCKS5(t, gateway.SOCKS5Options{Dialer: dialer})
	defer cancel()
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()
	handshakeNoAuth(t, conn)
	sendConnectDomain(t, conn, "example.com", 443)
	_ = conn.SetReadDeadline(time.Now().Add(200 * time.Millisecond))
	one := make([]byte, 1)
	_, err = conn.Read(one)
	if err == nil {
		t.Fatal("expected no early reply before dial completion")
	}
	close(block)
}
