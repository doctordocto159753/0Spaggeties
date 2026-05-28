package gateway

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"sync"
	"time"

	"falafel/internal/logging"
	"falafel/internal/transport"
)

const (
	socksVer5       = 0x05
	socksAuthNone   = 0x00
	socksAuthUserPw = 0x02
	socksAuthNoAcc  = 0xff

	socksCmdConnect = 0x01
	socksCmdBind    = 0x02
	socksCmdUDP     = 0x03

	socksAtypIPv4   = 0x01
	socksAtypDomain = 0x03
	socksAtypIPv6   = 0x04

	socksRepOK          = 0x00
	socksRepGeneralFail = 0x01
	socksRepNotAllowed  = 0x02
	socksRepHostUnreach = 0x04
	socksRepConnRefused = 0x05
	socksRepCmdNotSup   = 0x07
	socksRepATypNotSup  = 0x08
)

type SOCKS5AuthMode string

const (
	SOCKS5AuthNone     SOCKS5AuthMode = "none"
	SOCKS5AuthPassword SOCKS5AuthMode = "password"
)

type SOCKS5Options struct {
	Addr                 string
	Dialer               transport.StreamDialer
	Logger               *logging.Logger
	MaxConnections       int
	IdleTimeout          time.Duration
	ShutdownGrace        time.Duration
	HandshakeTimeout     time.Duration
	DialEstablishTimeout time.Duration
	BufferPool           *transport.BufferPool
	AuthMode             SOCKS5AuthMode
	Username             string
	Password             string
	OnReady              func(name, addr string)
}

type SOCKS5Gateway struct {
	opts SOCKS5Options
}

func NewSOCKS5(opts SOCKS5Options) (*SOCKS5Gateway, error) {
	if opts.Dialer == nil {
		return nil, errors.New("socks5 gateway requires a StreamDialer")
	}
	if opts.Logger == nil {
		return nil, errors.New("socks5 gateway requires a logger")
	}
	if opts.MaxConnections <= 0 {
		return nil, errors.New("socks5 gateway max_connections must be > 0")
	}
	if opts.BufferPool == nil {
		opts.BufferPool = transport.NewBufferPool(0)
	}
	if opts.HandshakeTimeout <= 0 {
		opts.HandshakeTimeout = 10 * time.Second
	}
	if opts.DialEstablishTimeout < 0 {
		return nil, errors.New("socks5 dial establish timeout must be >= 0")
	}
	if opts.AuthMode == "" {
		opts.AuthMode = SOCKS5AuthNone
	}
	if opts.AuthMode == SOCKS5AuthPassword {
		if opts.Username == "" || opts.Password == "" {
			return nil, errors.New("socks5 password auth requires non-empty username and password")
		}
	}
	if opts.AuthMode != SOCKS5AuthNone && opts.AuthMode != SOCKS5AuthPassword {
		return nil, errors.New("unsupported socks5 auth mode")
	}
	return &SOCKS5Gateway{opts: opts}, nil
}

func (g *SOCKS5Gateway) Serve(ctx context.Context) error {
	lc := net.ListenConfig{}
	ln, err := lc.Listen(ctx, "tcp", g.opts.Addr)
	if err != nil {
		return fmt.Errorf("%w: listen %s: %v", ErrBind, g.opts.Addr, err)
	}
	defer ln.Close()
	g.opts.Logger.Info("gateway listening", map[string]any{"gateway": "socks5", "addr": g.opts.Addr})
	if g.opts.OnReady != nil {
		g.opts.OnReady("socks5", g.opts.Addr)
	}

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
				g.opts.Logger.Warn("accept error", map[string]any{"gateway": "socks5", "error": err.Error()})
				continue
			}
			select {
			case sem <- struct{}{}:
			case <-ctx.Done():
				_ = conn.Close()
				return
			}
			wg.Add(1)
			go func() {
				defer wg.Done()
				defer func() { <-sem }()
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
		g.opts.Logger.Warn("gateway shutdown grace expired; active streams force-closed", map[string]any{"gateway": "socks5"})
	}
	<-acceptDone
	return nil
}

func (g *SOCKS5Gateway) handle(ctx context.Context, client net.Conn) {
	defer client.Close()
	tuneTCP(client)
	_ = client.SetDeadline(time.Now().Add(g.opts.HandshakeTimeout))
	if err := g.negotiateAuth(client); err != nil {
		g.opts.Logger.Warn("socks5 auth/handshake failed", map[string]any{"gateway": "socks5", "error": err.Error()})
		return
	}
	target, rep, err := g.readConnectTarget(client)
	if err != nil {
		_ = writeSOCKS5Reply(client, rep)
		g.opts.Logger.Warn("socks5 request rejected", map[string]any{"gateway": "socks5", "error": err.Error()})
		return
	}
	_ = client.SetDeadline(time.Time{})

	dialCtx, dialCancel := context.WithCancel(ctx)
	timer := time.AfterFunc(g.dialEstablishDuration(), dialCancel)
	stream, err := g.opts.Dialer.DialStream(dialCtx, target)
	if err != nil {
		timer.Stop()
		dialCancel()
		_ = writeSOCKS5Reply(client, mapDialError(err))
		return
	}
	if !timer.Stop() {
		_ = stream.Close()
		dialCancel()
		_ = writeSOCKS5Reply(client, socksRepHostUnreach)
		return
	}
	defer func() {
		_ = stream.Close()
		dialCancel()
	}()
	if err := writeSOCKS5Reply(client, socksRepOK); err != nil {
		return
	}
	wrapped := wrapIdle(client, g.opts.IdleTimeout, nil)
	streamCtx, streamCancel := context.WithCancel(ctx)
	defer streamCancel()
	_ = transport.Pump(streamCtx, wrapped, stream, g.opts.BufferPool)
}

func (g *SOCKS5Gateway) dialEstablishDuration() time.Duration {
	if g.opts.DialEstablishTimeout > 0 {
		return g.opts.DialEstablishTimeout
	}
	return defaultDialEstablishTimeout
}

func (g *SOCKS5Gateway) negotiateAuth(conn net.Conn) error {
	var head [2]byte
	if _, err := io.ReadFull(conn, head[:]); err != nil {
		return err
	}
	if head[0] != socksVer5 {
		return errors.New("unsupported socks version")
	}
	nMethods := int(head[1])
	if nMethods <= 0 {
		return errors.New("empty auth methods")
	}
	methods := make([]byte, nMethods)
	if _, err := io.ReadFull(conn, methods); err != nil {
		return err
	}
	want := byte(socksAuthNone)
	if g.opts.AuthMode == SOCKS5AuthPassword {
		want = socksAuthUserPw
	}
	selected := byte(socksAuthNoAcc)
	for _, m := range methods {
		if m == want {
			selected = want
			break
		}
	}
	if _, err := conn.Write([]byte{socksVer5, selected}); err != nil {
		return err
	}
	if selected == socksAuthNoAcc {
		return errors.New("no acceptable auth method")
	}
	if selected == socksAuthUserPw {
		return g.readUserPass(conn)
	}
	return nil
}

func (g *SOCKS5Gateway) readUserPass(conn net.Conn) error {
	var head [2]byte
	if _, err := io.ReadFull(conn, head[:]); err != nil {
		return err
	}
	if head[0] != 0x01 {
		return errors.New("invalid auth packet version")
	}
	uLen := int(head[1])
	if uLen <= 0 || uLen > 255 {
		return errors.New("invalid username length")
	}
	user := make([]byte, uLen)
	if _, err := io.ReadFull(conn, user); err != nil {
		return err
	}
	var pLen [1]byte
	if _, err := io.ReadFull(conn, pLen[:]); err != nil {
		return err
	}
	passLen := int(pLen[0])
	if passLen <= 0 || passLen > 255 {
		return errors.New("invalid password length")
	}
	pass := make([]byte, passLen)
	if _, err := io.ReadFull(conn, pass); err != nil {
		return err
	}
	ok := string(user) == g.opts.Username && string(pass) == g.opts.Password
	status := byte(0x00)
	if !ok {
		status = 0x01
	}
	_, _ = conn.Write([]byte{0x01, status})
	if !ok {
		return errors.New("invalid credentials")
	}
	return nil
}

func (g *SOCKS5Gateway) readConnectTarget(conn net.Conn) (transport.Target, byte, error) {
	var reqHead [4]byte
	if _, err := io.ReadFull(conn, reqHead[:]); err != nil {
		return transport.Target{}, socksRepGeneralFail, err
	}
	if reqHead[0] != socksVer5 {
		return transport.Target{}, socksRepGeneralFail, errors.New("invalid request version")
	}
	cmd := reqHead[1]
	if cmd != socksCmdConnect {
		if cmd == socksCmdBind || cmd == socksCmdUDP {
			return transport.Target{}, socksRepCmdNotSup, errors.New("unsupported command")
		}
		return transport.Target{}, socksRepCmdNotSup, errors.New("unknown command")
	}
	atyp := reqHead[3]
	host, err := readSOCKS5Host(conn, atyp)
	if err != nil {
		rep := socksRepGeneralFail
		if errors.Is(err, errAddrType) {
			rep = socksRepATypNotSup
		}
		return transport.Target{}, byte(rep), err
	}
	var portBytes [2]byte
	if _, err := io.ReadFull(conn, portBytes[:]); err != nil {
		return transport.Target{}, socksRepGeneralFail, err
	}
	port := int(binary.BigEndian.Uint16(portBytes[:]))
	if port < 1 || port > 65535 {
		return transport.Target{}, socksRepGeneralFail, errors.New("invalid port")
	}
	return transport.Target{Host: host, Port: port}, socksRepOK, nil
}

var errAddrType = errors.New("unsupported address type")

func readSOCKS5Host(conn net.Conn, atyp byte) (string, error) {
	switch atyp {
	case socksAtypIPv4:
		var ip [4]byte
		if _, err := io.ReadFull(conn, ip[:]); err != nil {
			return "", err
		}
		return net.IP(ip[:]).String(), nil
	case socksAtypIPv6:
		var ip [16]byte
		if _, err := io.ReadFull(conn, ip[:]); err != nil {
			return "", err
		}
		return net.IP(ip[:]).String(), nil
	case socksAtypDomain:
		var n [1]byte
		if _, err := io.ReadFull(conn, n[:]); err != nil {
			return "", err
		}
		l := int(n[0])
		if l < 1 || l > 255 {
			return "", errors.New("invalid domain length")
		}
		buf := make([]byte, l)
		if _, err := io.ReadFull(conn, buf); err != nil {
			return "", err
		}
		return string(buf), nil
	default:
		return "", errAddrType
	}
}

func writeSOCKS5Reply(conn net.Conn, rep byte) error {
	// BND.ADDR/BND.PORT are placeholders in this local proxy model.
	reply := []byte{socksVer5, rep, 0x00, socksAtypIPv4, 0, 0, 0, 0, 0, 0}
	_, err := conn.Write(reply)
	return err
}

func mapDialError(err error) byte {
	if err == nil {
		return socksRepOK
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return socksRepHostUnreach
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return socksRepHostUnreach
	}
	msg := err.Error()
	if containsStr(msg, "refused") {
		return socksRepConnRefused
	}
	if containsStr(msg, "not allowed") || containsStr(msg, "policy") {
		return socksRepNotAllowed
	}
	return socksRepGeneralFail
}

func containsStr(s, sub string) bool {
	return strings.Contains(strings.ToLower(s), strings.ToLower(sub))
}

type SOCKS5Service struct {
	addr string
	gw   *SOCKS5Gateway
}

func NewSOCKS5Service(opts SOCKS5Options) (*SOCKS5Service, error) {
	gw, err := NewSOCKS5(opts)
	if err != nil {
		return nil, err
	}
	return &SOCKS5Service{addr: opts.Addr, gw: gw}, nil
}

func (s *SOCKS5Service) Name() string                    { return "socks5" }
func (s *SOCKS5Service) Addr() string                    { return s.addr }
func (s *SOCKS5Service) Serve(ctx context.Context) error { return s.gw.Serve(ctx) }
