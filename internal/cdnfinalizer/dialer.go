package cdnfinalizer

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/google/uuid"

	"falafel/internal/ech"
	"falafel/internal/privacycore"
	"falafel/internal/transport"
	"falafel/internal/worker"
)

type Dialer struct {
	opts   Options
	pool   *EndpointPool
	auth   *AuthCodec
	policy *ClientPolicy

	mu       sync.Mutex
	closed   bool
	httpByEP map[string]*http.Client
}

func NewDialer(opts Options) (*Dialer, error) {
	if opts.Secret.IsZero() {
		return nil, fmt.Errorf("cdn_finalizer secret is required")
	}
	if opts.PrivacyCore.Enabled && len(opts.PrivacySecret) == 0 {
		return nil, fmt.Errorf("cdn_finalizer privacy_core enabled requires privacy secret from encryption.key_env")
	}
	pool, err := NewEndpointPool(opts.Endpoints, opts.PoolCooldown)
	if err != nil {
		return nil, err
	}
	var auth *AuthCodec
	if opts.AuthKeyring != nil {
		auth, err = NewAuthCodecWithKeyring(opts.AuthKeyring, opts.TokenTTL, opts.ReplayWindow, opts.FinalizerID, nil)
	} else {
		auth, err = NewAuthCodec(opts.KeyID, opts.Secret.Bytes(), opts.TokenTTL, opts.ReplayWindow, opts.FinalizerID)
	}
	if err != nil {
		return nil, err
	}
	policy := NewClientPolicy(opts.AllowedPorts, opts.DenyPrivateIP, opts.DenyLoopback, opts.DenyLinkLocal)
	return &Dialer{
		opts:     opts,
		pool:     pool,
		auth:     auth,
		policy:   policy,
		httpByEP: make(map[string]*http.Client),
	}, nil
}

func (d *Dialer) Start(context.Context) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return ErrClosed
	}
	return nil
}

func (d *Dialer) Close() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.closed = true
	return nil
}

func (d *Dialer) DialStream(ctx context.Context, target transport.Target) (io.ReadWriteCloser, error) {
	d.mu.Lock()
	closed := d.closed
	d.mu.Unlock()
	if closed {
		return nil, ErrClosed
	}
	if err := d.policy.CheckTarget(target); err != nil {
		return nil, err
	}
	endpoint, err := d.pool.Pick(ctx)
	if err != nil {
		return nil, ErrNoEndpointAvailable
	}
	now := time.Now()
	sessionID := uuid.NewString()
	token, err := d.auth.Seal(RouteMeta{
		Version:     1,
		SessionID:   sessionID,
		TargetHost:  target.Host,
		TargetPort:  target.Port,
		FinalizerID: d.opts.FinalizerID,
		IssuedAt:    now.Unix(),
		ExpiresAt:   now.Add(d.auth.TokenTTL()).Unix(),
		NonceID:     uuid.NewString(),
	})
	if err != nil {
		d.pool.Report(endpoint, err)
		return nil, fmt.Errorf("%w: %v", ErrAuthSealFailed, err)
	}
	stream, err := d.openStream(ctx, endpoint, target, sessionID, token)
	d.pool.Report(endpoint, err)
	if err != nil {
		return nil, err
	}
	return stream, nil
}

func (d *Dialer) openStream(ctx context.Context, endpoint Endpoint, target transport.Target, sessionID, token string) (io.ReadWriteCloser, error) {
	pr, pw := io.Pipe()
	identity := endpoint.Identity()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, identity.StreamURL(), pr)
	if err != nil {
		_ = pw.Close()
		return nil, err
	}
	req.Host = identity.HTTPAuthority
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("Cache-Control", "no-store")
	req.Header.Set("X-Falafel-Profile", "cdn_finalizer")
	req.Header.Set("X-Falafel-Wire", "cdn_finalizer_v1")
	req.Header.Set("X-Falafel-Route", token)
	req.Header.Set("X-Falafel-Key-ID", d.auth.KeyID())
	if d.opts.PrivacyCore.Enabled {
		req.Header.Set("X-0Spaggeties-Privacy-Core", privacycore.WireVersion)
		req.Header.Set("X-0Spaggeties-Privacy-Session", sessionID)
	}
	if d.opts.ExposeTargetHeaders {
		req.Header.Set("X-Falafel-Target-Host", target.Host)
		req.Header.Set("X-Falafel-Target-Port", fmt.Sprintf("%d", target.Port))
	}
	client, err := d.httpClientFor(endpoint)
	if err != nil {
		_ = pw.Close()
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		_ = pw.Close()
		return nil, fmt.Errorf("%w: %v", ErrFinalizerUnavailable, err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_ = pw.Close()
		_ = resp.Body.Close()
		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusConflict {
			return nil, fmt.Errorf("%w: status %d", ErrStreamRejected, resp.StatusCode)
		}
		return nil, fmt.Errorf("%w: status %d", ErrFinalizerUnavailable, resp.StatusCode)
	}
	stream := &streamConn{body: resp.Body, writer: pw}
	if !d.opts.PrivacyCore.Enabled {
		return stream, nil
	}
	if resp.Header.Get("X-0Spaggeties-Privacy-Core-Accepted") != privacycore.WireVersion {
		_ = stream.Close()
		return nil, fmt.Errorf("%w: privacy core was not accepted by finalizer", ErrStreamRejected)
	}
	return privacycore.WrapClient(stream, d.opts.PrivacySecret, privacycore.StreamOptions{
		KeyID:         d.opts.PrivacyCore.Encryption.KeyID,
		SessionID:     sessionID,
		Profile:       "cdn_finalizer",
		Purpose:       "cdn_finalizer_stream",
		Replay:        d.opts.PrivacyCore.Replay,
		Config:        d.opts.PrivacyCore,
		FrameObserver: d.opts.PrivacyFrameObserver,
	})
}

func (d *Dialer) httpClientFor(endpoint Endpoint) (*http.Client, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if client, ok := d.httpByEP[endpoint.Name]; ok {
		return client, nil
	}
	tune := worker.HTTPTune{
		ForceHTTP2:            true,
		DisableCompression:    true,
		IdleTimeout:           d.opts.PoolCooldown,
		ResponseHeaderTimeout: d.opts.TokenTTL,
	}
	if d.opts.ECH.Enabled && endpoint.TLSServerName != "" {
		tlsCfg := &tls.Config{ServerName: endpoint.TLSServerName}
		result, err := ech.ApplyToTLSConfig(context.Background(), tlsCfg, d.opts.ECH, endpoint.TLSServerName, nil, nil)
		if err != nil {
			return nil, err
		}
		if result.Applied {
			tune.EncryptedClientHelloConfigList = tlsCfg.EncryptedClientHelloConfigList
		}
	}
	client := worker.NewHTTPClient(endpoint.Identity(), tune)
	d.httpByEP[endpoint.Name] = client
	return client, nil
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
