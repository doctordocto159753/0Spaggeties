package worker

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"sync"
	"time"

	sharedauth "falafel/internal/auth"
	"falafel/internal/transport"
	coreworker "falafel/internal/worker"
)

type Client struct {
	pool                *coreworker.Pool
	secret              string
	tune                coreworker.HTTPTune
	codec               sharedauth.RouteCodec
	exposeTargetHeaders bool

	mu      sync.Mutex
	httpByK map[string]*http.Client
}

func NewClient(pool *coreworker.Pool, secret string, tune coreworker.HTTPTune, codec sharedauth.RouteCodec, exposeTargetHeaders bool) (*Client, error) {
	if pool == nil {
		return nil, fmt.Errorf("worker client requires pool")
	}
	if secret == "" {
		return nil, fmt.Errorf("worker client requires secret")
	}
	return &Client{
		pool:                pool,
		secret:              secret,
		tune:                tune,
		codec:               codec,
		exposeTargetHeaders: exposeTargetHeaders,
		httpByK:             make(map[string]*http.Client),
	}, nil
}

func (c *Client) DialDirect(ctx context.Context, target transport.Target) (io.ReadWriteCloser, error) {
	return c.open(ctx, target, "")
}

func (c *Client) DialViaBootstrap(ctx context.Context, target transport.Target, ticket string) (io.ReadWriteCloser, error) {
	if ticket == "" {
		return nil, fmt.Errorf("bootstrap ticket is required")
	}
	return c.open(ctx, target, ticket)
}

func (c *Client) open(ctx context.Context, target transport.Target, ticket string) (io.ReadWriteCloser, error) {
	sel, err := c.pool.Pick(ctx)
	if err != nil {
		return nil, err
	}
	ep := sel.Spec.Endpoint
	pr, pw := io.Pipe()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, ep.StreamURL(), pr)
	if err != nil {
		_ = pw.Close()
		return nil, err
	}
	req.Host = ep.HTTPAuthority
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("X-MHR-Worker-Secret", c.secret)
	if c.exposeTargetHeaders {
		req.Header.Set("X-MHR-Target-Host", target.Host)
		req.Header.Set("X-MHR-Target-Port", strconv.Itoa(target.Port))
	}
	if c.codec != nil {
		now := time.Now()
		routeToken, tokenErr := c.codec.SealRoute(sharedauth.RouteMeta{
			Version:    1,
			SessionID:  sharedauth.NewSessionID(),
			ClientID:   "falafel",
			TargetHost: target.Host,
			TargetPort: target.Port,
			IssuedAt:   now.Unix(),
			ExpiresAt:  now.Add(c.codec.TokenTTL()).Unix(),
			NonceID:    sharedauth.NewNonceID(),
			KeyID:      c.codec.KeyID(),
			Profile:    "mhr_bridge",
			Purpose:    "mhr_worker_stream",
			Audience:   "mhr-worker",
		})
		if tokenErr != nil {
			_ = pw.Close()
			c.pool.ReportFailure(sel)
			return nil, tokenErr
		}
		req.Header.Set("X-Falafel-Route", routeToken)
		req.Header.Set("X-Falafel-Key-ID", c.codec.KeyID())
		req.Header.Set("X-Falafel-Wire", "mhr_fused_v1")
	}
	if ticket != "" {
		req.Header.Set("X-MHR-Bootstrap-Ticket", ticket)
	}
	resp, err := c.httpClient(ep).Do(req)
	if err != nil {
		_ = pw.Close()
		c.pool.ReportFailure(sel)
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_ = pw.Close()
		_ = resp.Body.Close()
		c.pool.ReportFailure(sel)
		return nil, fmt.Errorf("worker returned status %d", resp.StatusCode)
	}
	c.pool.ReportSuccess(sel, 0)
	return &streamConn{body: resp.Body, writer: pw}, nil
}

func (c *Client) httpClient(ep coreworker.EndpointIdentity) *http.Client {
	key := ep.CacheKey()
	c.mu.Lock()
	defer c.mu.Unlock()
	if client, ok := c.httpByK[key]; ok {
		return client
	}
	client := coreworker.NewHTTPClient(ep, c.tune)
	c.httpByK[key] = client
	return client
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
