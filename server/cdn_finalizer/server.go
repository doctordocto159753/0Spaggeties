package cdnfinalizer

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	sharedauth "falafel/internal/auth"
	"falafel/internal/cdnfinalizer"
	"falafel/internal/privacycore"
	"falafel/internal/probedefense"
)

type Server struct {
	cfg           Config
	auth          *cdnfinalizer.AuthCodec
	policy        *DestinationPolicy
	dialer        net.Dialer
	secret        []byte
	privacySecret []byte

	startedAt      time.Time
	activeSessions atomic.Int64
	sessionOpen    atomic.Uint64
	sessionFail    atomic.Uint64
	authFail       atomic.Uint64
	replayReject   atomic.Uint64
	policyReject   atomic.Uint64
	egressFail     atomic.Uint64
	bytesUp        atomic.Uint64
	bytesDown      atomic.Uint64
	sem            chan struct{}
	probe          *probedefense.Limiter
}

func NewServer(cfg Config, secret []byte) (*Server, error) {
	var replay sharedauth.ReplayCache = sharedauth.NewMemoryReplayCache(cfg.Replay.MaxEntries)
	if cfg.ReplayBackend != nil {
		replay = cfg.ReplayBackend
	}
	if !cfg.Replay.Enabled {
		replay = nil
	}
	var auth *cdnfinalizer.AuthCodec
	var err error
	if cfg.AuthKeyring != nil {
		auth, err = cdnfinalizer.NewAuthCodecWithKeyring(cfg.AuthKeyring, cfg.Auth.TokenTTL, cfg.Auth.ClockSkew, cfg.Server.FinalizerID, replay)
	} else {
		auth, err = cdnfinalizer.NewAuthCodecWithReplay(cfg.Auth.KeyID, secret, cfg.Auth.TokenTTL, cfg.Auth.ClockSkew, cfg.Server.FinalizerID, replay)
	}
	if err != nil {
		return nil, err
	}
	if cfg.PrivacyCore.Enabled && len(cfg.PrivacySecret) == 0 {
		return nil, fmt.Errorf("cdn_finalizer privacy_core enabled requires privacy secret from encryption.key_env")
	}
	return &Server{
		cfg:           cfg,
		auth:          auth,
		policy:        NewDestinationPolicy(cfg.Policy),
		dialer:        net.Dialer{Timeout: cfg.Limits.DialTimeout},
		secret:        append([]byte(nil), secret...),
		privacySecret: append([]byte(nil), cfg.PrivacySecret...),
		startedAt:     time.Now(),
		sem:           make(chan struct{}, cfg.Limits.MaxConcurrentSessions),
		probe:         probedefense.NewLimiter(cfg.ActiveProbeDefense),
	}, nil
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc(s.cfg.Server.HealthPath, s.handleHealth)
	if s.cfg.Server.AdminHealthPath != "" {
		mux.HandleFunc(s.cfg.Server.AdminHealthPath, s.handleAdminHealth)
	}
	mux.HandleFunc(s.cfg.Server.StreamPath, s.handleStream)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != s.cfg.Server.HealthPath && r.URL.Path != s.cfg.Server.StreamPath && r.URL.Path != s.cfg.Server.AdminHealthPath {
			s.authFail.Add(1)
			s.probe.Reject(w, r, http.StatusNotFound)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
}

func (s *Server) handleAdminHealth(w http.ResponseWriter, r *http.Request) {
	if !s.adminAuthorized(r) {
		s.probe.Reject(w, r, http.StatusForbidden)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	payload := map[string]any{
		"ok":              true,
		"finalizer_id":    s.cfg.Server.FinalizerID,
		"version":         "1.0.0",
		"active_sessions": s.activeSessions.Load(),
		"uptime_seconds":  int(time.Since(s.startedAt).Seconds()),
	}
	_ = json.NewEncoder(w).Encode(payload)
}

func (s *Server) adminAuthorized(r *http.Request) bool {
	env := strings.TrimSpace(s.cfg.Server.AdminTokenEnv)
	if env != "" {
		token := os.Getenv(env)
		if token == "" {
			return false
		}
		return r.Header.Get("Authorization") == "Bearer "+token
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func (s *Server) handleStream(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.probe.Reject(w, r, http.StatusNotFound)
		return
	}
	select {
	case s.sem <- struct{}{}:
		defer func() { <-s.sem }()
	default:
		s.probe.Reject(w, r, http.StatusTooManyRequests)
		return
	}
	token := r.Header.Get("X-Falafel-Route")
	if token == "" {
		s.authFail.Add(1)
		s.probe.Reject(w, r, http.StatusForbidden)
		return
	}
	meta, err := s.auth.OpenWithReplay(r.Context(), token)
	if err != nil {
		if errors.Is(err, sharedauth.ErrTokenReplay) {
			s.replayReject.Add(1)
			s.probe.Reject(w, r, http.StatusForbidden)
			return
		}
		s.authFail.Add(1)
		s.probe.Reject(w, r, http.StatusForbidden)
		return
	}
	if meta.FinalizerID != "" && meta.FinalizerID != s.cfg.Server.FinalizerID {
		s.authFail.Add(1)
		s.probe.Reject(w, r, http.StatusForbidden)
		return
	}
	if err := s.policy.Check(meta.TargetHost, meta.TargetPort); err != nil {
		s.policyReject.Add(1)
		s.probe.Reject(w, r, http.StatusForbidden)
		return
	}
	privacyRequested := r.Header.Get("X-0Spaggeties-Privacy-Core") == privacycore.WireVersion
	if s.cfg.PrivacyCore.Required && !privacyRequested {
		s.probe.Reject(w, r, http.StatusForbidden)
		return
	}
	if r.Header.Get("X-0Spaggeties-Privacy-Core") != "" && !privacyRequested {
		s.probe.Reject(w, r, http.StatusForbidden)
		return
	}
	if privacyRequested && !s.cfg.PrivacyCore.Enabled {
		s.probe.Reject(w, r, http.StatusForbidden)
		return
	}
	targetAddr := net.JoinHostPort(meta.TargetHost, strconv.Itoa(meta.TargetPort))
	ctx, cancel := context.WithTimeout(r.Context(), s.cfg.Limits.MaxSessionDuration)
	defer cancel()
	upstream, err := s.dialer.DialContext(ctx, "tcp", targetAddr)
	if err != nil {
		s.egressFail.Add(1)
		s.probe.Reject(w, r, http.StatusBadGateway)
		return
	}
	defer upstream.Close()
	if err := http.NewResponseController(w).EnableFullDuplex(); err != nil {
		s.probe.Reject(w, r, http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Cache-Control", "no-store")
	if s.cfg.PrivacyCore.Enabled && privacyRequested {
		w.Header().Set("X-0Spaggeties-Privacy-Core-Accepted", privacycore.WireVersion)
	}
	w.WriteHeader(http.StatusOK)
	if flusher, ok := w.(http.Flusher); ok {
		flusher.Flush()
	}
	s.sessionOpen.Add(1)
	s.activeSessions.Add(1)
	defer s.activeSessions.Add(-1)
	httpStream := &httpDuplex{r: r.Body, w: w}
	var stream io.ReadWriteCloser = httpStream
	if s.cfg.PrivacyCore.Enabled && privacyRequested {
		pcStream, err := privacycore.WrapServer(httpStream, s.privacySecret, privacycore.StreamOptions{
			KeyID:         s.cfg.PrivacyCore.Encryption.KeyID,
			SessionID:     meta.SessionID,
			Profile:       "cdn_finalizer",
			Purpose:       "cdn_finalizer_stream",
			Replay:        s.cfg.PrivacyCore.Replay,
			Config:        s.cfg.PrivacyCore,
			FrameObserver: s.cfg.PrivacyFrameObserver,
		})
		if err != nil {
			s.sessionFail.Add(1)
			return
		}
		stream = pcStream
	}
	if err := s.pumpStream(ctx, stream, upstream); err != nil && !errors.Is(err, context.Canceled) {
		s.sessionFail.Add(1)
	}
}

type httpDuplex struct {
	r io.ReadCloser
	w http.ResponseWriter
}

func (d *httpDuplex) Read(p []byte) (int, error) { return d.r.Read(p) }

func (d *httpDuplex) Write(p []byte) (int, error) {
	n, err := d.w.Write(p)
	if f, ok := d.w.(http.Flusher); ok {
		f.Flush()
	}
	return n, err
}

func (d *httpDuplex) Close() error { return d.r.Close() }

func (s *Server) pumpStream(ctx context.Context, stream io.ReadWriteCloser, upstream net.Conn) error {
	errCh := make(chan error, 2)
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		n, err := io.Copy(upstream, stream)
		if n > 0 {
			s.bytesUp.Add(uint64(n))
		}
		if tcp, ok := upstream.(*net.TCPConn); ok {
			_ = tcp.CloseWrite()
		}
		errCh <- err
	}()
	go func() {
		defer wg.Done()
		n, err := io.Copy(stream, upstream)
		if n > 0 {
			s.bytesDown.Add(uint64(n))
		}
		errCh <- err
	}()
	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()
	var firstErr error
	for i := 0; i < 2; i++ {
		select {
		case <-ctx.Done():
			firstErr = ctx.Err()
			_ = stream.Close()
			_ = upstream.Close()
			<-done
			if errors.Is(firstErr, context.Canceled) {
				return nil
			}
			return firstErr
		case err := <-errCh:
			if err != nil && !errors.Is(err, io.EOF) && firstErr == nil {
				firstErr = err
			}
		}
	}
	_ = stream.Close()
	_ = upstream.Close()
	<-done
	if firstErr == nil {
		return nil
	}
	return fmt.Errorf("stream: %w", firstErr)
}

func (s *Server) pump(ctx context.Context, body io.ReadCloser, w http.ResponseWriter, upstream net.Conn) error {
	errCh := make(chan error, 2)
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		n, err := io.Copy(upstream, body)
		if n > 0 {
			s.bytesUp.Add(uint64(n))
		}
		if tcp, ok := upstream.(*net.TCPConn); ok {
			_ = tcp.CloseWrite()
		}
		errCh <- err
	}()
	go func() {
		defer wg.Done()
		n, err := io.Copy(flushWriter{w: w}, upstream)
		if n > 0 {
			s.bytesDown.Add(uint64(n))
		}
		errCh <- err
	}()
	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()
	var firstErr error
	for i := 0; i < 2; i++ {
		select {
		case <-ctx.Done():
			firstErr = ctx.Err()
			_ = body.Close()
			_ = upstream.Close()
			<-done
			if errors.Is(firstErr, context.Canceled) {
				return nil
			}
			return firstErr
		case err := <-errCh:
			if err != nil && !errors.Is(err, io.EOF) && firstErr == nil {
				firstErr = err
			}
		}
	}
	_ = body.Close()
	_ = upstream.Close()
	<-done
	if firstErr == nil {
		return nil
	}
	return fmt.Errorf("stream: %w", firstErr)
}

type flushWriter struct {
	w http.ResponseWriter
}

func (fw flushWriter) Write(p []byte) (int, error) {
	n, err := fw.w.Write(p)
	if f, ok := fw.w.(http.Flusher); ok {
		f.Flush()
	}
	return n, err
}

type noopReplay struct{}

func (noopReplay) SeenOrStore(string, time.Time) bool { return false }
