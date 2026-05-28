package telebridge

import (
	"context"
	"errors"
	"net"
	"strconv"
	"strings"
	"sync"

	"falafel/internal/gateway"
	"falafel/internal/logging"
	"falafel/internal/secrets"
	"falafel/internal/telebridge/auth"
	"falafel/internal/telebridge/carrier"
	"falafel/internal/telebridge/endpoint"
	"falafel/internal/transport"
)

type Service struct {
	cfg      TeleBridgeConfig
	secret   []byte
	dialer   *ClientDialer
	relaySrv *RelayService

	runClientOverride func(context.Context) error
	runRelayOverride  func(context.Context) error
}

func NewService(cfg TeleBridgeConfig, secret []byte) (*Service, error) {
	svc := &Service{
		cfg:    cfg,
		secret: append([]byte(nil), secret...),
	}
	if cfg.Role == "client" || cfg.Role == "hybrid" {
		d, err := svc.buildClientDialer()
		if err != nil {
			return nil, err
		}
		svc.dialer = d
	}
	if cfg.Role == "relay" || cfg.Role == "hybrid" {
		relaySvc, err := NewRelayService(cfg, secret)
		if err != nil {
			return nil, err
		}
		svc.relaySrv = relaySvc
	}
	return svc, nil
}

func (s *Service) ClientDialer() *ClientDialer { return s.dialer }
func (s *Service) RelayService() *RelayService { return s.relaySrv }

func (s *Service) buildClientDialer() (*ClientDialer, error) {
	endpoints := make([]endpoint.Endpoint, 0, len(s.cfg.Carrier.H2.Endpoints))
	for _, ep := range s.cfg.Carrier.H2.Endpoints {
		endpoints = append(endpoints, endpoint.Endpoint{
			Name:       ep.Name,
			URL:        ep.URL,
			SNI:        ep.SNI,
			HostHeader: ep.HostHeader,
			Weight:     ep.Weight,
			Priority:   ep.Priority,
			Carrier:    ep.Carrier,
		})
	}
	provider, err := endpoint.NewHealthAwareProvider(endpoints, s.cfg.Auth.ReplayWindow)
	if err != nil {
		return nil, err
	}
	var codec *auth.AEADCodec
	if s.cfg.AuthKeyring != nil {
		codec, err = auth.NewAEADCodecWithKeyring(s.cfg.AuthKeyring, s.cfg.Auth.TokenTTL, s.cfg.Auth.ClockSkew)
	} else {
		codec, err = auth.NewAEADCodec(s.cfg.Auth.KeyID, s.secret, s.cfg.Auth.TokenTTL, s.cfg.Auth.ClockSkew)
	}
	if err != nil {
		return nil, err
	}
	h2, err := carrier.NewH2PostCarrierWithFingerprint(s.cfg.Session.OpenTimeout, s.cfg.Fingerprint)
	if err != nil {
		return nil, err
	}
	var activeCarrier carrier.Carrier = h2
	if s.cfg.Carrier.WebSocket.Enabled && len(s.cfg.Carrier.WebSocket.Endpoints) > 0 {
		ws, err := carrier.NewWebSocketCarrierWithFingerprint(s.cfg.Session.OpenTimeout, s.cfg.Fingerprint)
		if err != nil {
			return nil, err
		}
		wsEndpoints := make([]endpoint.Endpoint, 0, len(s.cfg.Carrier.WebSocket.Endpoints))
		for _, wsEP := range s.cfg.Carrier.WebSocket.Endpoints {
			wsEndpoints = append(wsEndpoints, endpoint.Endpoint{
				Name:       wsEP.Name,
				URL:        wsEP.URL,
				SNI:        wsEP.SNI,
				HostHeader: wsEP.HostHeader,
				Weight:     wsEP.Weight,
				Priority:   wsEP.Priority,
				Carrier:    "websocket",
			})
		}
		wsProvider, err := endpoint.NewHealthAwareProvider(wsEndpoints, s.cfg.Auth.ReplayWindow)
		if err != nil {
			return nil, err
		}
		activeCarrier = &carrier.FallbackCarrier{
			Primary:             h2,
			Fallback:            ws,
			FallbackProvider:    wsProvider,
			MaxFallbackAttempts: len(wsEndpoints),
		}
	}
	sessions := NewSessionManager(SessionLimits{
		MaxConcurrent: s.cfg.Session.MaxConcurrent,
		OpenTimeout:   s.cfg.Session.OpenTimeout,
		IdleTimeout:   s.cfg.Session.IdleTimeout,
		DrainTimeout:  s.cfg.Session.DrainTimeout,
		MaxLifetime:   s.cfg.Session.MaxLifetime,
	})
	policy := NewClientPolicyWithRules(
		s.cfg.Policy.AllowPorts,
		s.cfg.Policy.DenyPrivateRange,
		s.cfg.Policy.DenyLoopback,
		s.cfg.Policy.DenyLinkLocal,
		s.cfg.Policy.DenyMulticast,
	)
	return NewClientDialer(ClientOptions{
		Sessions:             sessions,
		Carrier:              activeCarrier,
		Auth:                 codec,
		Endpoints:            provider,
		Policy:               policy,
		PrivacyCore:          s.cfg.PrivacyCore,
		PrivacySecret:        s.cfg.PrivacySecret,
		PrivacyFrameObserver: s.cfg.PrivacyFrameObserver,
	})
}

func (s *Service) Run(ctx context.Context) error {
	if s.cfg.Role == "client" {
		return s.runClient(ctx)
	}
	if s.cfg.Role == "hybrid" {
		if err := s.runHybrid(ctx); err != nil && err != context.Canceled {
			return err
		}
		return ctx.Err()
	}
	return s.relaySrv.Run(ctx)
}

func (s *Service) runClient(ctx context.Context) error {
	if s.dialer == nil {
		return ErrTeleBridgeDisabled
	}
	enabled := s.cfg.Client.SOCKS5.Enabled == nil || *s.cfg.Client.SOCKS5.Enabled
	if !enabled {
		return ErrTeleBridgeDisabled
	}
	authMode := gateway.SOCKS5AuthNone
	username := ""
	password := ""
	if strings.EqualFold(s.cfg.Client.SOCKS5.AuthMode, "password") {
		authMode = gateway.SOCKS5AuthPassword
		userSecret, err := secrets.LoadRequiredEnv(strings.TrimSpace(s.cfg.Client.SOCKS5.UsernameEnv))
		if err != nil {
			return err
		}
		passSecret, err := secrets.LoadRequiredEnv(strings.TrimSpace(s.cfg.Client.SOCKS5.PasswordEnv))
		if err != nil {
			return err
		}
		username = userSecret.Reveal()
		password = passSecret.Reveal()
	}
	logger := logging.New("0spaggeties", logging.LevelInfo, false, nil)
	addr := net.JoinHostPort(s.cfg.Client.SOCKS5.Host, strconv.Itoa(s.cfg.Client.SOCKS5.Port))
	svc, err := gateway.NewSOCKS5Service(gateway.SOCKS5Options{
		Addr:                 addr,
		Dialer:               transport.StreamDialerFunc(s.dialer.DialStream),
		Logger:               logger.WithFields(map[string]any{"component": "telebridge.client.socks5"}),
		MaxConnections:       s.cfg.Session.MaxConcurrent,
		IdleTimeout:          s.cfg.Session.IdleTimeout,
		ShutdownGrace:        s.cfg.Session.DrainTimeout,
		AuthMode:             authMode,
		Username:             username,
		Password:             password,
		DialEstablishTimeout: s.cfg.Session.OpenTimeout,
	})
	if err != nil {
		return err
	}
	return svc.Serve(ctx)
}

func (s *Service) runHybrid(ctx context.Context) error {
	if s.relaySrv == nil && s.runRelayOverride == nil {
		return s.executeClient(ctx)
	}
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	type result struct {
		err error
	}
	errCh := make(chan result, 2)
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		errCh <- result{err: s.executeRelay(runCtx)}
	}()
	go func() {
		defer wg.Done()
		errCh <- result{err: s.executeClient(runCtx)}
	}()

	var firstErr error
	for i := 0; i < 2; i++ {
		res := <-errCh
		if firstErr == nil && isMeaningfulHybridError(res.err) {
			firstErr = res.err
			cancel()
		}
	}
	wg.Wait()
	if firstErr != nil {
		return firstErr
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return nil
}

func (s *Service) executeClient(ctx context.Context) error {
	if s.runClientOverride != nil {
		return s.runClientOverride(ctx)
	}
	return s.runClient(ctx)
}

func (s *Service) executeRelay(ctx context.Context) error {
	if s.runRelayOverride != nil {
		return s.runRelayOverride(ctx)
	}
	if s.relaySrv == nil {
		return ErrTeleBridgeDisabled
	}
	return s.relaySrv.Run(ctx)
}

func isMeaningfulHybridError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	return true
}
