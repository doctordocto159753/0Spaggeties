package carrier

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sync"
	"time"

	"falafel/internal/fingerprint"
	"falafel/internal/telebridge/endpoint"
)

type H2PostCarrier struct {
	mu       sync.Mutex
	clients  map[string]*http.Client
	timeout  time.Duration
	idleConn time.Duration
	fp       fingerprint.Config
}

func NewH2PostCarrier(timeout time.Duration) *H2PostCarrier {
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	return &H2PostCarrier{
		clients:  make(map[string]*http.Client),
		timeout:  timeout,
		idleConn: 90 * time.Second,
		fp:       fingerprint.DefaultConfig(),
	}
}

func NewH2PostCarrierWithFingerprint(timeout time.Duration, fp fingerprint.Config) (*H2PostCarrier, error) {
	fp.ApplyDefaults()
	if err := fp.Validate(false); err != nil {
		return nil, err
	}
	c := NewH2PostCarrier(timeout)
	c.fp = fp
	return c, nil
}

func (c *H2PostCarrier) Name() string { return "h2_post" }

func (c *H2PostCarrier) Open(ctx context.Context, ep endpoint.Endpoint, spec StreamSpec) (io.ReadWriteCloser, error) {
	pr, pw := io.Pipe()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, ep.URL, pr)
	if err != nil {
		_ = pw.Close()
		return nil, err
	}
	if ep.HostHeader != "" {
		req.Host = ep.HostHeader
	}
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("Cache-Control", "no-store")
	fingerprint.ApplyConfiguredHeaders(req.Header, c.fp)
	req.Header.Set("X-TeleBridge-Route", spec.RouteToken)
	req.Header.Set("X-TeleBridge-Key-ID", spec.KeyID)
	req.Header.Set("X-TeleBridge-Wire", "telebridge-h2-v1")
	if spec.PrivacyCore {
		req.Header.Set("X-0Spaggeties-Privacy-Core", "pc_v1")
		req.Header.Set("X-0Spaggeties-Privacy-Session", spec.SessionID)
	}
	client, err := c.clientFor(ep)
	if err != nil {
		_ = pw.Close()
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		_ = pw.Close()
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_ = pw.Close()
		_ = resp.Body.Close()
		return nil, HTTPStatusError{Carrier: c.Name(), StatusCode: resp.StatusCode}
	}
	if spec.PrivacyCore && resp.Header.Get("X-0Spaggeties-Privacy-Core-Accepted") != "pc_v1" {
		_ = pw.Close()
		_ = resp.Body.Close()
		return nil, fmt.Errorf("telebridge carrier h2 privacy core was not accepted")
	}
	return &streamConn{body: resp.Body, writer: pw}, nil
}

func (c *H2PostCarrier) Health(ctx context.Context, ep endpoint.Endpoint) Health {
	start := time.Now()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ep.URL, nil)
	if err != nil {
		return Health{OK: false, Detail: err.Error()}
	}
	client, err := c.clientFor(ep)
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

func (c *H2PostCarrier) clientFor(ep endpoint.Endpoint) (*http.Client, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if cli, ok := c.clients[ep.Name]; ok {
		return cli, nil
	}
	tr := &http.Transport{
		ForceAttemptHTTP2:     true,
		DisableCompression:    true,
		IdleConnTimeout:       c.idleConn,
		ResponseHeaderTimeout: c.timeout,
		Proxy:                 nil,
	}
	u, err := url.Parse(ep.URL)
	if err == nil && u != nil && u.Scheme == "https" && ep.SNI != "" {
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
	cli := &http.Client{Transport: tr}
	c.clients[ep.Name] = cli
	return cli, nil
}

type streamConn struct {
	body   io.ReadCloser
	writer *io.PipeWriter
	closed bool
}

func (s *streamConn) Read(p []byte) (int, error)  { return s.body.Read(p) }
func (s *streamConn) Write(p []byte) (int, error) { return s.writer.Write(p) }
func (s *streamConn) CloseWrite() error           { return s.writer.Close() }

func (s *streamConn) Close() error {
	if s.closed {
		return nil
	}
	s.closed = true
	err1 := s.writer.Close()
	err2 := s.body.Close()
	if err1 != nil {
		return err1
	}
	return err2
}
