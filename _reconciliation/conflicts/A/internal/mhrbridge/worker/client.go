package worker

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"

	"falafel/internal/transport"
	coreworker "falafel/internal/worker"
)

type Client struct {
	pool       *coreworker.Pool
	httpByKey  map[string]*http.Client
	httpMu     sync.Mutex
	specByName map[string]Endpoint
	tune       coreworker.HTTPTune
}

type Endpoint struct {
	Name         string
	Weight       int
	HealthURL    string
	StreamURL    string
	BootstrapURL string
	LegacyURL    string
	Identity     coreworker.EndpointIdentity
}

func NewClient(endpoints []Endpoint, strategy coreworker.Strategy, tune coreworker.HTTPTune) (*Client, error) {
	specs := make([]coreworker.Spec, 0, len(endpoints))
	specMap := make(map[string]Endpoint, len(endpoints))
	for _, endpoint := range endpoints {
		specs = append(specs, coreworker.Spec{
			Name:      endpoint.Name,
			Endpoint:  endpoint.Identity,
			HealthURL: endpoint.HealthURL,
			Weight:    endpoint.Weight,
		})
		specMap[endpoint.Name] = endpoint
	}
	pool, err := coreworker.NewPool(specs, coreworker.Options{
		Strategy:          strategy,
		FailureThreshold:  3,
		RecoveryThreshold: 2,
	})
	if err != nil {
		return nil, err
	}
	return &Client{
		pool:       pool,
		httpByKey:  map[string]*http.Client{},
		specByName: specMap,
		tune:       tune,
	}, nil
}

func (c *Client) DialDirect(ctx context.Context, target transport.Target) (io.ReadWriteCloser, error) {
	return c.dial(ctx, target, "")
}

func (c *Client) DialViaBootstrap(ctx context.Context, target transport.Target, ticket string) (io.ReadWriteCloser, error) {
	if ticket == "" {
		return nil, errors.New("missing bootstrap ticket")
	}
	return c.dial(ctx, target, ticket)
}

func (c *Client) dial(ctx context.Context, target transport.Target, ticket string) (io.ReadWriteCloser, error) {
	if c.pool == nil {
		return nil, errors.New("worker pool unavailable")
	}
	sel, err := c.pool.Pick(ctx)
	if err != nil {
		return nil, errors.New("worker unavailable")
	}
	spec, ok := c.specByName[sel.Spec.Name]
	if !ok {
		return nil, errors.New("worker unavailable")
	}
	attemptCtx, cancelAttempt := context.WithCancel(ctx)
	stream, err := c.openStream(attemptCtx, sel.Spec.Endpoint, spec, target, ticket)
	if err != nil {
		cancelAttempt()
		c.pool.ReportFailure(sel)
		return nil, fmt.Errorf("worker unavailable: %v", err)
	}
	c.pool.ReportSuccess(sel, time.Duration(0))
	return &cancelOnClose{ReadWriteCloser: stream, cancel: cancelAttempt}, nil
}

func (c *Client) openStream(ctx context.Context, endpoint coreworker.EndpointIdentity, spec Endpoint, target transport.Target, ticket string) (io.ReadWriteCloser, error) {
	url := spec.StreamURL
	if url == "" {
		url = endpoint.StreamURL()
	}
	pr, pw := io.Pipe()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, pr)
	if err != nil {
		_ = pw.Close()
		return nil, err
	}
	req.Host = endpoint.HTTPAuthority
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("Cache-Control", "no-store")
	req.Header.Set("X-MHR-Target-Host", target.Host)
	req.Header.Set("X-MHR-Target-Port", fmt.Sprintf("%d", target.Port))
	if ticket != "" {
		req.Header.Set("X-MHR-Bootstrap-Ticket", ticket)
	}
	cli := c.httpClientFor(endpoint)
	respCh := make(chan *http.Response, 1)
	errCh := make(chan error, 1)
	go func() {
		resp, err := cli.Do(req)
		if err != nil {
			errCh <- err
			return
		}
		respCh <- resp
	}()
	select {
	case <-ctx.Done():
		_ = pw.Close()
		return nil, ctx.Err()
	case err := <-errCh:
		_ = pw.Close()
		return nil, err
	case resp := <-respCh:
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			_ = pw.Close()
			_ = resp.Body.Close()
			return nil, errors.New("worker non-2xx response")
		}
		return &streamConn{body: resp.Body, writer: pw}, nil
	}
}

func (c *Client) httpClientFor(endpoint coreworker.EndpointIdentity) *http.Client {
	key := endpoint.CacheKey()
	c.httpMu.Lock()
	defer c.httpMu.Unlock()
	if cli, ok := c.httpByKey[key]; ok {
		return cli
	}
	cli := coreworker.NewHTTPClient(endpoint, c.tune)
	c.httpByKey[key] = cli
	return cli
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

type cancelOnClose struct {
	io.ReadWriteCloser
	cancel context.CancelFunc
}

func (c *cancelOnClose) Close() error {
	err := c.ReadWriteCloser.Close()
	c.cancel()
	return err
}

func (c *cancelOnClose) CloseWrite() error {
	if hc, ok := c.ReadWriteCloser.(interface{ CloseWrite() error }); ok {
		return hc.CloseWrite()
	}
	return nil
}
