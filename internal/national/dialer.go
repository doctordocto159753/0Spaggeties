// Package national wires the national_server profile. It builds a
// transport.StreamDialer that performs pre-stream Worker selection through
// a WorkerPool and opens an HTTP/2 stream against the chosen Worker.
//
// The dialer respects the product rules:
//   - Worker selection happens before stream establishment.
//   - Retry, replay and migration after stream establishment are disabled.
//   - The selected Worker is pinned for the lifetime of the returned stream.
//   - Endpoint metadata is never mutated by health updates.
package national

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/google/uuid"

	"falafel/internal/config"
	"falafel/internal/secrets"
	"falafel/internal/transport"
	"falafel/internal/worker"
)

// ErrRelayRejected is the public sentinel surfaced when every pre-stream
// attempt was rejected by the selected Worker. Callers can use
// errors.Is(err, ErrRelayRejected) to distinguish this case from a
// transport-level error.
var ErrRelayRejected = errors.New("national: relay rejected")

// Dialer wires a config-validated national profile and a Worker pool.
type Dialer struct {
	pool         *worker.Pool
	secret       secrets.Secret
	retry        config.NationalPreRetry
	tokenVersion int

	httpOverride *http.Client
	tune         worker.HTTPTune
	httpByKey    map[string]*http.Client
	httpMu       sync.Mutex
}

// Options drives Dialer construction. The pool is owned by the caller so
// the health loop can run independently. HTTPClient is optional; when
// nil, the dialer builds one cached http.Client per distinct
// worker.EndpointIdentity (dial_addr + TLS + HTTP authority + path).
type Options struct {
	Pool         *worker.Pool
	Secret       secrets.Secret
	Transport    config.NationalAdvancedTransport
	Retry        config.NationalPreRetry
	TokenVersion int
	HTTPClient   *http.Client
}

// New constructs a Dialer.
func New(opts Options) (*Dialer, error) {
	if opts.Pool == nil {
		return nil, errors.New("national dialer requires a worker pool")
	}
	if opts.Secret.IsZero() {
		return nil, errors.New("national dialer requires a non-empty secret")
	}
	tune := worker.HTTPTune{
		ForceHTTP2:            opts.Transport.ForceHTTP2,
		DisableCompression:    opts.Transport.DisableCompression,
		IdleTimeout:           opts.Transport.IdleTimeout,
		ResponseHeaderTimeout: opts.Transport.ResponseHeaderTimeout,
	}
	return &Dialer{
		pool:         opts.Pool,
		secret:       opts.Secret,
		retry:        opts.Retry,
		tokenVersion: opts.TokenVersion,
		httpOverride: opts.HTTPClient,
		tune:         tune,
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

// DialStream implements transport.StreamDialer. Retries are bounded to the
// pre-stream phase and live entirely within this method.
//
// The per-attempt timeout governs only how long we wait for response
// headers; once a stream is handed back to the caller it lives under the
// parent context so the request body keeps flowing for the lifetime of
// the live tunnel. The gateway binds that parent context lifetime to the
// stream (it must not cancel the parent immediately after CONNECT).
func (d *Dialer) DialStream(ctx context.Context, target transport.Target) (io.ReadWriteCloser, error) {
	if d.tokenVersion <= 0 {
		d.tokenVersion = 1
	}
	maxAttempts := d.retry.MaxAttempts
	if maxAttempts <= 0 {
		maxAttempts = 1
	}
	perAttempt := d.retry.PerAttemptTimeout
	if perAttempt <= 0 {
		perAttempt = 10 * time.Second
	}
	var lastErr error
	tried := make(map[string]struct{}, maxAttempts)
	for attempt := 0; attempt < maxAttempts; attempt++ {
		sel, err := d.pool.PickExcluding(ctx, tried)
		if err != nil {
			if lastErr != nil && errors.Is(err, worker.ErrNoCandidate) {
				return nil, fmt.Errorf("%w: %v", ErrRelayRejected, lastErr)
			}
			return nil, err
		}
		tried[sel.Spec.Name] = struct{}{}
		// The attempt context is a child of ctx so cancellation of the
		// parent still propagates; we additionally arm a timer that
		// cancels it if the response headers do not arrive within
		// perAttempt. On success the timer is stopped and the attempt
		// context stays alive for the lifetime of the live stream.
		attemptCtx, cancelAttempt := context.WithCancel(ctx)
		timer := time.AfterFunc(perAttempt, cancelAttempt)
		stream, err := d.openStream(attemptCtx, sel, target)
		if err == nil {
			if !timer.Stop() {
				// The pre-stream deadline won the race. The HTTP stream may
				// have been accepted by the worker, but its request context is
				// already canceled or about to be canceled. Returning it would
				// hand the gateway a live-looking stream that can immediately
				// abort under load.
				_ = stream.Close()
				cancelAttempt()
				d.pool.ReportFailure(sel)
				lastErr = context.DeadlineExceeded
				if ctx.Err() != nil {
					break
				}
				continue
			}
			d.pool.ReportSuccess(sel, time.Duration(0))
			// Hand the cancel func to the stream so Close releases it.
			return wrapWithCancel(stream, cancelAttempt), nil
		}
		timer.Stop()
		cancelAttempt()
		d.pool.ReportFailure(sel)
		lastErr = err
		if ctx.Err() != nil {
			break
		}
	}
	if lastErr == nil {
		return nil, ErrRelayRejected
	}
	return nil, fmt.Errorf("%w: %v", ErrRelayRejected, lastErr)
}

// cancelledStream wraps a live stream so closing it also releases the
// attempt context. Without this, the cancel func would leak until the
// parent context terminated.
type cancelledStream struct {
	io.ReadWriteCloser
	cancel context.CancelFunc
}

func wrapWithCancel(s io.ReadWriteCloser, cancel context.CancelFunc) io.ReadWriteCloser {
	return &cancelledStream{ReadWriteCloser: s, cancel: cancel}
}

func (c *cancelledStream) Close() error {
	err := c.ReadWriteCloser.Close()
	c.cancel()
	return err
}

// CloseWrite forwards the half-close to the wrapped stream when available.
func (c *cancelledStream) CloseWrite() error {
	if hc, ok := c.ReadWriteCloser.(transport.HalfCloser); ok {
		return hc.CloseWrite()
	}
	return nil
}

func (d *Dialer) openStream(ctx context.Context, sel worker.Selection, target transport.Target) (io.ReadWriteCloser, error) {
	token, err := buildRoutingToken(routingMeta{
		Version:    d.tokenVersion,
		Timestamp:  time.Now().Unix(),
		TargetHost: target.Host,
		TargetPort: target.Port,
		Tid:        uuid.NewString(),
	}, d.secret.Bytes())
	if err != nil {
		return nil, fmt.Errorf("build routing token: %w", err)
	}
	ep := sel.Spec.Endpoint
	u := ep.StreamURL()
	pr, pw := io.Pipe()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, pr)
	if err != nil {
		_ = pw.Close()
		return nil, fmt.Errorf("build request: %w", err)
	}
	req.Host = ep.HTTPAuthority
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("Cache-Control", "no-store")
	req.Header.Set("User-Agent", "Falafel/1.0")
	req.Header.Set("Falafel-Routing", token)
	cli := d.httpClientFor(ep)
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
			return nil, fmt.Errorf("worker returned status %d", resp.StatusCode)
		}
		return &streamConn{
			body:   resp.Body,
			writer: pw,
		}, nil
	}
}

// streamConn turns the request pipe + response body into a single
// io.ReadWriteCloser. Closing it tears down both directions.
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

// routingMeta is the per-request metadata sealed by AES-GCM into the
// Falafel-Routing header. It mirrors the legacy shape closely so the
// worker.js implementation does not need to change, but every secret is
// resolved from secrets.Secret rather than YAML.
type routingMeta struct {
	Version    int    `json:"v"`
	Timestamp  int64  `json:"ts"`
	TargetHost string `json:"target_host"`
	TargetPort int    `json:"target_port"`
	Tid        string `json:"tid"`
}

func buildRoutingToken(meta routingMeta, secret []byte) (string, error) {
	plain, err := json.Marshal(meta)
	if err != nil {
		return "", err
	}
	key := sha256.Sum256(secret)
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	ct := gcm.Seal(nil, nonce, plain, nil)
	buf := make([]byte, 0, len(nonce)+len(ct))
	buf = append(buf, nonce...)
	buf = append(buf, ct...)
	return base64.StdEncoding.EncodeToString(buf), nil
}
