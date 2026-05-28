package postchiha

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"falafel/internal/config"
	"falafel/internal/secrets"
	"falafel/internal/transport"
	"falafel/internal/worker"
)

// Dialer implements transport.StreamDialer for the postchiha profile. It
// is the only profile that performs application-layer privacy work; the
// gateway treats the returned stream like any other.
type Dialer struct {
	postchiPool *worker.Pool
	edges       []EdgeCapabilities
	sealer      *Sealer
	edgeRouteID string
	edgeHint    string // optional YAML default; empty means use selected edge name
	envCfg      config.PostchiEnvelopeConfig
	directEdge  bool
	retry       config.NationalPreRetry

	httpOverride *http.Client
	tune         worker.HTTPTune
	httpByKey    map[string]*http.Client
	httpMu       sync.Mutex
}

// Options drives Dialer construction.
type Options struct {
	PostchiPool *worker.Pool
	Edges       []EdgeCapabilities
	OuterSecret secrets.Secret
	InnerSecret secrets.Secret
	// EdgeRouteID is an opaque handle bound in Cloudflare to the outbound hop.
	// Must be non-empty. Never a hostname, URL, IP, or port.
	EdgeRouteID string
	// EdgeHint is optional YAML metadata mirrored into the outer envelope when
	// non-empty; otherwise the dialer uses the chosen edge_worker name.
	EdgeHint   string
	Envelope   config.PostchiEnvelopeConfig
	Retry      config.NationalPreRetry
	DirectEdge bool
	HTTPClient *http.Client
	HTTPTune   worker.HTTPTune
}

// New constructs a postchiha dialer.
func New(opts Options) (*Dialer, error) {
	if opts.PostchiPool == nil {
		return nil, errors.New("postchiha dialer requires a postchi worker pool")
	}
	if opts.OuterSecret.IsZero() || opts.InnerSecret.IsZero() {
		return nil, errors.New("postchiha dialer requires both outer and inner secrets")
	}
	if err := ValidateOpaqueRouteID(opts.EdgeRouteID); err != nil {
		return nil, fmt.Errorf("postchiha dialer requires opaque edge_route_id: %w", err)
	}
	sealer, err := NewSealer(opts.OuterSecret.Bytes(), opts.InnerSecret.Bytes())
	if err != nil {
		return nil, err
	}
	return &Dialer{
		postchiPool:  opts.PostchiPool,
		edges:        opts.Edges,
		sealer:       sealer,
		edgeRouteID:  strings.TrimSpace(opts.EdgeRouteID),
		edgeHint:     strings.TrimSpace(opts.EdgeHint),
		envCfg:       opts.Envelope,
		directEdge:   opts.DirectEdge,
		retry:        opts.Retry,
		httpOverride: opts.HTTPClient,
		tune:         opts.HTTPTune,
		httpByKey:    make(map[string]*http.Client),
	}, nil
}

func (d *Dialer) httpClientFor(ep worker.EndpointIdentity) *http.Client {
	if d.httpOverride != nil {
		return d.httpOverride
	}
	key := ep.CacheKey()
	d.httpMu.Lock()
	defer d.httpMu.Unlock()
	if c, ok := d.httpByKey[key]; ok {
		return c
	}
	c := worker.NewHTTPClient(ep, d.tune)
	d.httpByKey[key] = c
	return c
}

// DialStream picks one national postchi worker, builds an envelope and
// opens an HTTP/2 stream. The envelope carries the chosen edge hint so
// the postchi worker can forward correctly without seeing the target.
//
// Like national.DialStream, HTTP request contexts are derived from ctx;
// callers (the gateway) must keep ctx alive until the returned stream closes.
func (d *Dialer) DialStream(ctx context.Context, target transport.Target) (io.ReadWriteCloser, error) {
	edge, err := SelectEdge(d.edges, TrafficStateful, d.directEdge)
	if err != nil {
		return nil, err
	}
	if d.directEdge && !edge.AllowStateful {
		return nil, fmt.Errorf("direct edge %q does not allow stateful tunnels", edge.Name)
	}
	maxAttempts := d.retry.MaxAttempts
	if maxAttempts <= 0 {
		maxAttempts = 1
	}
	perAttempt := d.retry.PerAttemptTimeout
	if perAttempt <= 0 {
		perAttempt = 10 * time.Second
	}
	chainID := edge.Name
	var lastErr error
	tried := make(map[string]struct{}, maxAttempts)
	for attempt := 0; attempt < maxAttempts; attempt++ {
		sel, err := d.postchiPool.PickExcluding(ctx, tried)
		if err != nil {
			if lastErr != nil {
				return nil, lastErr
			}
			return nil, err
		}
		tried[sel.Spec.Name] = struct{}{}
		attemptCtx, cancelAttempt := context.WithCancel(ctx)
		timer := time.AfterFunc(perAttempt, cancelAttempt)
		stream, err := d.openStream(attemptCtx, sel, edge, chainID, target)
		if err == nil {
			if !timer.Stop() {
				// The attempt deadline fired before we could hand the stream
				// to the gateway. Close the late stream and treat this as a
				// pre-stream timeout so a canceled request context is never
				// returned as a live tunnel.
				_ = stream.Close()
				cancelAttempt()
				d.postchiPool.ReportFailure(sel)
				lastErr = context.DeadlineExceeded
				if ctx.Err() != nil {
					break
				}
				continue
			}
			d.postchiPool.ReportSuccess(sel, time.Duration(0))
			return &cancelOnClose{ReadWriteCloser: stream, cancel: cancelAttempt}, nil
		}
		timer.Stop()
		cancelAttempt()
		d.postchiPool.ReportFailure(sel)
		lastErr = err
		if ctx.Err() != nil {
			break
		}
	}
	if lastErr == nil {
		lastErr = errors.New("no postchi worker accepted the request")
	}
	return nil, lastErr
}

// cancelOnClose binds the per-attempt context lifetime to the live stream
// so closing the stream releases the cancel func.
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
	if hc, ok := c.ReadWriteCloser.(transport.HalfCloser); ok {
		return hc.CloseWrite()
	}
	return nil
}

func (d *Dialer) openStream(ctx context.Context, sel worker.Selection, edge EdgeCapabilities, chainID string, target transport.Target) (io.ReadWriteCloser, error) {
	edgeHint := d.edgeHint
	if edgeHint == "" {
		edgeHint = edge.Name
	}
	env, err := d.sealer.Seal(
		chainID,
		edgeHint,
		d.edgeRouteID,
		target.Host,
		target.Port,
		"tcp",
		d.envCfg.OuterTTL,
		d.envCfg.InnerTTL,
	)
	if err != nil {
		return nil, fmt.Errorf("seal envelope: %w", err)
	}
	body, err := json.Marshal(env)
	if err != nil {
		return nil, err
	}
	ep := sel.Spec.Endpoint
	u := ep.StreamURL()
	pr, pw := io.Pipe()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, pr)
	if err != nil {
		_ = pw.Close()
		return nil, err
	}
	req.Host = ep.HTTPAuthority
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("Cache-Control", "no-store")
	req.Header.Set("Falafel-Envelope-Version", fmt.Sprintf("%d", EnvelopeVersion))
	req.Header.Set("Falafel-Chain", chainID)
	req.Header.Set("Falafel-Edge-Route", d.edgeRouteID)
	go func() {
		// Postchi workers expect the sealed envelope before any user
		// payload bytes. We write a single length-prefixed frame so the
		// downstream consumer can isolate the envelope before piping
		// user traffic.
		header := frameHeader(uint32(len(body)))
		_, _ = pw.Write(header[:])
		_, _ = pw.Write(body)
	}()
	respCh := make(chan *http.Response, 1)
	errCh := make(chan error, 1)
	cli := d.httpClientFor(ep)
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
			return nil, fmt.Errorf("postchi worker status %d", resp.StatusCode)
		}
		return &streamConn{body: resp.Body, writer: pw}, nil
	}
}

func frameHeader(length uint32) [4]byte {
	var b [4]byte
	b[0] = byte(length >> 24)
	b[1] = byte(length >> 16)
	b[2] = byte(length >> 8)
	b[3] = byte(length)
	return b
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
