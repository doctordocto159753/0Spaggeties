package telebridge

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

	"github.com/gorilla/websocket"

	sharedauth "falafel/internal/auth"
	"falafel/internal/privacycore"
	"falafel/internal/probedefense"
	tbauth "falafel/internal/telebridge/auth"
	tbcarrier "falafel/internal/telebridge/carrier"
	"falafel/internal/transport"
)

type RelayService struct {
	cfg           TeleBridgeConfig
	auth          tbauth.Codec
	policy        *RelayPolicy
	dialer        net.Dialer
	pump          tbcarrier.DuplexPump
	secret        []byte
	privacySecret []byte
	sem           chan struct{}
	started       time.Time
	sessions      atomic.Int64
	probe         *probedefense.Limiter
}

func NewRelayService(cfg TeleBridgeConfig, secret []byte) (*RelayService, error) {
	if cfg.Server.H2Path == "" {
		cfg.Server.H2Path = "/telebridge/stream"
	}
	if cfg.Server.WSPath == "" {
		cfg.Server.WSPath = "/telebridge/ws"
	}
	if cfg.Server.HealthPath == "" {
		cfg.Server.HealthPath = "/health"
	}
	policy, err := NewRelayPolicy(cfg.Policy)
	if err != nil {
		return nil, err
	}
	audience := cfg.InstanceID
	if audience == "" {
		audience = "relay-001"
	}
	var replay tbauth.ReplayCache = tbauth.NewMemoryReplayCache(cfg.Replay.MaxEntries)
	if cfg.ReplayBackend != nil {
		replay = cfg.ReplayBackend
	}
	var codec *tbauth.AEADCodec
	if cfg.AuthKeyring != nil {
		codec, err = tbauth.NewAEADCodecWithKeyringAndAudience(cfg.AuthKeyring, cfg.Auth.TokenTTL, cfg.Auth.ClockSkew, audience, replay)
	} else {
		codec, err = tbauth.NewAEADCodecWithAudience(cfg.Auth.KeyID, secret, cfg.Auth.TokenTTL, cfg.Auth.ClockSkew, audience, replay)
	}
	if err != nil {
		return nil, err
	}
	if cfg.PrivacyCore.Enabled && len(cfg.PrivacySecret) == 0 {
		return nil, fmt.Errorf("telebridge privacy_core enabled requires privacy secret from encryption.key_env")
	}
	limit := cfg.Limits.MaxConcurrentSessions
	if limit <= 0 {
		limit = 1024
	}
	return &RelayService{
		cfg:    cfg,
		auth:   codec,
		policy: policy,
		dialer: net.Dialer{Timeout: cfg.Limits.DialTimeout},
		pump: tbcarrier.DuplexPump{
			BufferPool: transport.NewBufferPool(32 * 1024),
		},
		secret:        append([]byte(nil), secret...),
		privacySecret: append([]byte(nil), cfg.PrivacySecret...),
		sem:           make(chan struct{}, limit),
		started:       time.Now(),
		probe:         probedefense.NewLimiter(cfg.ActiveProbeDefense),
	}, nil
}

func (s *RelayService) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc(s.cfg.Server.H2Path, s.handleH2Stream)
	mux.HandleFunc(s.cfg.Server.WSPath, s.handleWSStream)
	mux.HandleFunc(s.cfg.Server.HealthPath, s.handleHealth)
	if s.cfg.Server.AdminHealthPath != "" {
		mux.HandleFunc(s.cfg.Server.AdminHealthPath, s.handleAdminHealth)
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != s.cfg.Server.H2Path && r.URL.Path != s.cfg.Server.WSPath && r.URL.Path != s.cfg.Server.HealthPath && r.URL.Path != s.cfg.Server.AdminHealthPath {
			s.probe.Reject(w, r, http.StatusNotFound)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func (s *RelayService) handleWSStream(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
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
	token := r.Header.Get("X-TeleBridge-Route")
	if token == "" {
		s.probe.Reject(w, r, http.StatusForbidden)
		return
	}
	meta, err := s.auth.OpenRouteWithReplay(r.Context(), token)
	if err != nil {
		s.probe.Reject(w, r, http.StatusForbidden)
		return
	}
	if err := s.policy.Check(meta.TargetHost, meta.TargetPort); err != nil {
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
	dialCtx, cancelDial := context.WithTimeout(r.Context(), s.cfg.Limits.DialTimeout)
	defer cancelDial()
	targetConn, err := s.dialer.DialContext(dialCtx, "tcp", targetAddr)
	if err != nil {
		s.probe.Reject(w, r, http.StatusBadGateway)
		return
	}
	defer targetConn.Close()
	header := http.Header{}
	if s.cfg.PrivacyCore.Enabled && privacyRequested {
		header.Set("X-0Spaggeties-Privacy-Core-Accepted", privacycore.WireVersion)
	}
	upgrader := websocket.Upgrader{
		CheckOrigin:       func(*http.Request) bool { return true },
		EnableCompression: false,
	}
	conn, err := upgrader.Upgrade(w, r, header)
	if err != nil {
		return
	}
	defer conn.Close()
	s.sessions.Add(1)
	defer s.sessions.Add(-1)

	wsStream := &wsDuplex{conn: conn}
	var stream io.ReadWriteCloser = wsStream
	if s.cfg.PrivacyCore.Enabled && privacyRequested {
		pcStream, err := privacycore.WrapServer(wsStream, s.privacySecret, privacycore.StreamOptions{
			KeyID:         s.cfg.PrivacyCore.Encryption.KeyID,
			SessionID:     meta.SessionID,
			Profile:       "telebridge",
			Purpose:       "telebridge_stream",
			Replay:        s.cfg.PrivacyCore.Replay,
			Config:        s.cfg.PrivacyCore,
			FrameObserver: s.cfg.PrivacyFrameObserver,
		})
		if err != nil {
			return
		}
		stream = pcStream
	}
	sessionCtx, cancelSession := context.WithTimeout(r.Context(), s.cfg.Limits.MaxSessionDuration)
	defer cancelSession()
	_ = s.pump.Run(sessionCtx, stream, targetConn)
}

func (s *RelayService) Run(ctx context.Context) error {
	server := &http.Server{
		Addr:    s.cfg.Server.Listen,
		Handler: s.Handler(),
	}
	done := make(chan error, 1)
	go func() {
		err := server.ListenAndServe()
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			done <- err
			return
		}
		done <- nil
	}()
	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdownCtx)
		return ctx.Err()
	case err := <-done:
		return err
	}
}

func (s *RelayService) handleHealth(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
}

func (s *RelayService) handleAdminHealth(w http.ResponseWriter, r *http.Request) {
	if !s.adminAuthorized(r) {
		s.probe.Reject(w, r, http.StatusForbidden)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"ok":              true,
		"role":            "relay",
		"active_sessions": s.sessions.Load(),
		"uptime_seconds":  int(time.Since(s.started).Seconds()),
	})
}

func (s *RelayService) adminAuthorized(r *http.Request) bool {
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

func (s *RelayService) handleH2Stream(w http.ResponseWriter, r *http.Request) {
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
	token := r.Header.Get("X-TeleBridge-Route")
	if token == "" {
		s.probe.Reject(w, r, http.StatusForbidden)
		return
	}
	meta, err := s.auth.OpenRouteWithReplay(r.Context(), token)
	if err != nil {
		_ = errors.Is(err, tbauth.ErrReplay)
		s.probe.Reject(w, r, http.StatusForbidden)
		return
	}
	if err := s.policy.Check(meta.TargetHost, meta.TargetPort); err != nil {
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
	dialCtx, cancelDial := context.WithTimeout(r.Context(), s.cfg.Limits.DialTimeout)
	defer cancelDial()
	targetConn, err := s.dialer.DialContext(dialCtx, "tcp", targetAddr)
	if err != nil {
		s.probe.Reject(w, r, http.StatusBadGateway)
		return
	}
	defer targetConn.Close()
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
	if f, ok := w.(http.Flusher); ok {
		f.Flush()
	}
	s.sessions.Add(1)
	defer s.sessions.Add(-1)

	httpStream := &httpDuplex{r: r.Body, w: w}
	var stream io.ReadWriteCloser = httpStream
	if s.cfg.PrivacyCore.Enabled && privacyRequested {
		pcStream, err := privacycore.WrapServer(httpStream, s.privacySecret, privacycore.StreamOptions{
			KeyID:         s.cfg.PrivacyCore.Encryption.KeyID,
			SessionID:     meta.SessionID,
			Profile:       "telebridge",
			Purpose:       "telebridge_stream",
			Replay:        s.cfg.PrivacyCore.Replay,
			Config:        s.cfg.PrivacyCore,
			FrameObserver: s.cfg.PrivacyFrameObserver,
		})
		if err != nil {
			return
		}
		stream = pcStream
	}
	sessionCtx, cancelSession := context.WithTimeout(r.Context(), s.cfg.Limits.MaxSessionDuration)
	defer cancelSession()
	_ = s.pump.Run(sessionCtx, stream, targetConn)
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

func (d *httpDuplex) CloseWrite() error { return d.r.Close() }
func (d *httpDuplex) Close() error      { return d.r.Close() }

type wsDuplex struct {
	conn   *websocket.Conn
	mu     sync.Mutex
	reader io.Reader
}

func (d *wsDuplex) Read(p []byte) (int, error) {
	for d.reader == nil {
		mt, r, err := d.conn.NextReader()
		if err != nil {
			return 0, err
		}
		if mt != websocket.BinaryMessage {
			continue
		}
		d.reader = r
	}
	n, err := d.reader.Read(p)
	if errors.Is(err, io.EOF) {
		d.reader = nil
		if n > 0 {
			return n, nil
		}
		return d.Read(p)
	}
	return n, err
}

func (d *wsDuplex) Write(p []byte) (int, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if err := d.conn.WriteMessage(websocket.BinaryMessage, p); err != nil {
		return 0, err
	}
	return len(p), nil
}

func (d *wsDuplex) CloseWrite() error {
	return nil
}

func (d *wsDuplex) Close() error { return d.conn.Close() }

func BuildRouteToken(c tbauth.Codec, sessionID string, target transport.Target, clientID string) (string, error) {
	now := time.Now()
	return c.SealRoute(tbauth.RouteMeta{
		Version:    1,
		SessionID:  sessionID,
		TargetHost: target.Host,
		TargetPort: target.Port,
		ClientID:   clientID,
		IssuedAt:   now.Unix(),
		ExpiresAt:  now.Add(c.TokenTTL()).Unix(),
		NonceID:    sharedauth.NewNonceID(),
		KeyID:      c.KeyID(),
	})
}
