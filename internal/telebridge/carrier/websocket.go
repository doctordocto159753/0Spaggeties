package carrier

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"falafel/internal/fingerprint"
	"falafel/internal/telebridge/endpoint"
)

type WebSocketCarrier struct {
	timeout time.Duration
	fp      fingerprint.Config
}

func NewWebSocketCarrier(timeout time.Duration) *WebSocketCarrier {
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	return &WebSocketCarrier{timeout: timeout, fp: fingerprint.DefaultConfig()}
}

func NewWebSocketCarrierWithFingerprint(timeout time.Duration, fp fingerprint.Config) (*WebSocketCarrier, error) {
	fp.ApplyDefaults()
	if fp.Profile == fingerprint.ProfileChromeLike && fp.TLS.Library != "utls" {
		return nil, fingerprint.ErrUTLSUnavailable
	}
	if err := fingerprint.ValidateALPN(fp, "websocket"); err != nil {
		return nil, err
	}
	c := NewWebSocketCarrier(timeout)
	c.fp = fp
	return c, nil
}

func (c *WebSocketCarrier) Name() string { return "websocket" }

func (c *WebSocketCarrier) Open(ctx context.Context, ep endpoint.Endpoint, spec StreamSpec) (io.ReadWriteCloser, error) {
	u, err := url.Parse(ep.URL)
	if err != nil {
		return nil, err
	}
	if u.RawQuery != "" {
		return nil, fmt.Errorf("telebridge websocket endpoint URL must not contain query parameters")
	}
	header := http.Header{}
	header.Set("Cache-Control", "no-store")
	fingerprint.ApplyConfiguredHeaders(header, c.fp)
	header.Set("X-TeleBridge-Route", spec.RouteToken)
	header.Set("X-TeleBridge-Key-ID", spec.KeyID)
	header.Set("X-TeleBridge-Wire", "telebridge-ws-v1")
	if spec.PrivacyCore {
		header.Set("X-0Spaggeties-Privacy-Core", "pc_v1")
		header.Set("X-0Spaggeties-Privacy-Session", spec.SessionID)
	}
	dialer := websocket.Dialer{
		HandshakeTimeout:  c.timeout,
		EnableCompression: false,
		Proxy:             nil,
	}
	if err := c.applyTLS(&dialer, u, ep); err != nil {
		return nil, err
	}
	if ep.HostHeader != "" {
		header.Set("Host", ep.HostHeader)
	}
	conn, resp, err := dialer.DialContext(ctx, ep.URL, header)
	if err != nil {
		if resp != nil {
			return nil, HTTPStatusError{Carrier: c.Name(), StatusCode: resp.StatusCode}
		}
		return nil, err
	}
	if spec.PrivacyCore && resp != nil && resp.Header.Get("X-0Spaggeties-Privacy-Core-Accepted") != "pc_v1" {
		_ = conn.Close()
		return nil, fmt.Errorf("telebridge websocket privacy core was not accepted")
	}
	return &websocketConn{conn: conn}, nil
}

func (c *WebSocketCarrier) applyTLS(dialer *websocket.Dialer, u *url.URL, ep endpoint.Endpoint) error {
	if u.Scheme != "wss" || ep.SNI == "" {
		return nil
	}
	tlsCfg, err := fingerprint.TLSClientConfigForCarrier(c.fp, fingerprint.EndpointIdentity{
		DialAddr:      u.Host,
		TLSServerName: ep.SNI,
		HTTPAuthority: ep.HostHeader,
	}, c.Name())
	if err != nil {
		return err
	}
	dialer.TLSClientConfig = tlsCfg
	return nil
}

func (c *WebSocketCarrier) Health(ctx context.Context, ep endpoint.Endpoint) Health {
	start := time.Now()
	u, err := url.Parse(ep.URL)
	if err != nil {
		return Health{OK: false, Detail: err.Error()}
	}
	if u.RawQuery != "" {
		return Health{OK: false, Detail: "websocket endpoint URL has query"}
	}
	healthURL := *u
	switch healthURL.Scheme {
	case "wss":
		healthURL.Scheme = "https"
	case "ws":
		healthURL.Scheme = "http"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, healthURL.String(), nil)
	if err != nil {
		return Health{OK: false, Detail: err.Error()}
	}
	if ep.HostHeader != "" {
		req.Host = ep.HostHeader
	}
	req.Header.Set("Cache-Control", "no-store")
	fingerprint.ApplyConfiguredHeaders(req.Header, c.fp)
	client, err := c.healthClientFor(u, ep)
	if err != nil {
		return Health{OK: false, Latency: time.Since(start), Detail: err.Error()}
	}
	resp, err := client.Do(req)
	if err != nil {
		return Health{OK: false, Latency: time.Since(start), Detail: err.Error()}
	}
	_ = resp.Body.Close()
	return Health{OK: resp.StatusCode < 500, Latency: time.Since(start), Detail: resp.Status}
}

func (c *WebSocketCarrier) healthClientFor(u *url.URL, ep endpoint.Endpoint) (*http.Client, error) {
	tr := &http.Transport{
		DisableCompression:    true,
		ResponseHeaderTimeout: c.timeout,
		Proxy:                 nil,
	}
	if u.Scheme == "wss" && ep.SNI != "" {
		tlsCfg, err := fingerprint.TLSClientConfigForCarrier(c.fp, fingerprint.EndpointIdentity{
			DialAddr:      u.Host,
			TLSServerName: ep.SNI,
			HTTPAuthority: ep.HostHeader,
		}, c.Name())
		if err != nil {
			return nil, err
		}
		tr.TLSClientConfig = tlsCfg
	}
	if u.Scheme == "wss" || u.Scheme == "ws" {
		targetHost := u.Host
		tr.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
			return (&net.Dialer{Timeout: c.timeout}).DialContext(ctx, network, targetHost)
		}
	}
	return &http.Client{Transport: tr}, nil
}

type websocketConn struct {
	conn   *websocket.Conn
	mu     sync.Mutex
	reader io.Reader
}

func (c *websocketConn) Read(p []byte) (int, error) {
	for c.reader == nil {
		mt, r, err := c.conn.NextReader()
		if err != nil {
			return 0, err
		}
		if mt != websocket.BinaryMessage {
			continue
		}
		c.reader = r
	}
	n, err := c.reader.Read(p)
	if errors.Is(err, io.EOF) {
		c.reader = nil
		if n > 0 {
			return n, nil
		}
		return c.Read(p)
	}
	return n, err
}

func (c *websocketConn) Write(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.conn.WriteMessage(websocket.BinaryMessage, p); err != nil {
		return 0, err
	}
	return len(p), nil
}

func (c *websocketConn) CloseWrite() error {
	return nil
}

func (c *websocketConn) Close() error { return c.conn.Close() }

type HTTPStatusError struct {
	Carrier    string
	StatusCode int
}

func (e HTTPStatusError) Error() string {
	return fmt.Sprintf("telebridge carrier %s status %d", e.Carrier, e.StatusCode)
}

func (e HTTPStatusError) AuthOrPolicyFailure() bool {
	return e.StatusCode == http.StatusUnauthorized || e.StatusCode == http.StatusForbidden
}
