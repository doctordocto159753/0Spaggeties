package cdnfinalizer

import (
	"strings"
	"time"

	sharedauth "falafel/internal/auth"
	"falafel/internal/config"
	"falafel/internal/ech"
	"falafel/internal/logging"
	"falafel/internal/privacycore"
	"falafel/internal/secrets"
	"falafel/internal/worker"
)

type Endpoint struct {
	Name          string
	Weight        int
	DialAddr      string
	TLSServerName string
	HTTPAuthority string
	StreamPath    string
	HealthURL     string
	CDNProvider   string
	FinalizerID   string
	UseHTTPS      bool
	TLSSkipVerify bool
	Enabled       bool
}

func (e Endpoint) Identity() worker.EndpointIdentity {
	return worker.EndpointIdentity{
		DialAddr:      e.DialAddr,
		TLSServerName: e.TLSServerName,
		HTTPAuthority: e.HTTPAuthority,
		StreamPath:    e.StreamPath,
		UseHTTPS:      e.UseHTTPS,
		TLSSkipVerify: e.TLSSkipVerify,
	}
}

type Options struct {
	FinalizerID          string
	Secret               secrets.Secret
	KeyID                string
	AuthKeyring          *sharedauth.Keyring
	TokenTTL             time.Duration
	ReplayWindow         time.Duration
	ReplayEnabled        bool
	ReplayMaxSize        int
	PoolStrategy         string
	PoolCooldown         time.Duration
	AllowedPorts         []int
	DenyPrivateIP        bool
	DenyLoopback         bool
	DenyLinkLocal        bool
	HideTargetLog        bool
	ExposeTargetHeaders  bool
	ECH                  ech.Config
	PrivacyCore          privacycore.Config
	PrivacySecret        []byte
	PrivacyFrameObserver privacycore.FrameObserver
	Endpoints            []Endpoint
	Logger               *logging.Logger
}

func BuildOptions(cfg config.CDNFinalizerProfile, secret, privacySecret secrets.Secret, privacyCfg privacycore.Config, echCfg ech.Config, logger *logging.Logger) (Options, error) {
	endpoints := make([]Endpoint, 0, len(cfg.Base.Endpoints))
	for _, ep := range cfg.Base.Endpoints {
		endpoints = append(endpoints, Endpoint{
			Name:          strings.TrimSpace(ep.Name),
			Weight:        ep.Weight,
			DialAddr:      strings.TrimSpace(ep.DialAddr),
			TLSServerName: strings.TrimSpace(ep.TLSServerName),
			HTTPAuthority: strings.TrimSpace(ep.HTTPAuthority),
			StreamPath:    strings.TrimSpace(ep.StreamPath),
			HealthURL:     strings.TrimSpace(ep.HealthURL),
			CDNProvider:   strings.TrimSpace(ep.CDNProvider),
			FinalizerID:   strings.TrimSpace(cfg.Base.FinalizerID),
			UseHTTPS:      true,
			TLSSkipVerify: false,
			Enabled:       config.WorkerEffectiveEnabled(ep.Enabled),
		})
	}
	allowedPorts := make([]int, 0, len(cfg.Advanced.Policy.AllowedPorts))
	allowedPorts = append(allowedPorts, cfg.Advanced.Policy.AllowedPorts...)
	opts := Options{
		FinalizerID:         strings.TrimSpace(cfg.Base.FinalizerID),
		Secret:              secret,
		KeyID:               strings.TrimSpace(cfg.Advanced.Auth.KeyID),
		TokenTTL:            cfg.Advanced.Auth.TokenTTL,
		ReplayWindow:        cfg.Advanced.Replay.Window,
		ReplayEnabled:       cfg.Advanced.Replay.Enabled,
		ReplayMaxSize:       cfg.Advanced.Replay.MaxEntries,
		PoolStrategy:        strings.TrimSpace(cfg.Advanced.Pool.Strategy),
		PoolCooldown:        cfg.Advanced.Pool.Cooldown,
		AllowedPorts:        allowedPorts,
		DenyPrivateIP:       cfg.Advanced.Policy.DenyPrivateIP,
		DenyLoopback:        cfg.Advanced.Policy.DenyLoopback,
		DenyLinkLocal:       cfg.Advanced.Policy.DenyLinkLocal,
		HideTargetLog:       cfg.Advanced.Policy.HideTargetInLogs,
		ExposeTargetHeaders: cfg.Advanced.Compat.ExposeTargetHeaders,
		ECH:                 echCfg,
		PrivacyCore:         privacyCfg,
		PrivacySecret:       privacySecret.Bytes(),
		Endpoints:           endpoints,
		Logger:              logger,
	}
	if opts.ExposeTargetHeaders && logger != nil {
		logger.Warn("cdn_finalizer compatibility mode exposes plaintext target headers; disable advanced.compat.expose_target_headers for production privacy", map[string]any{
			"profile": "cdn_finalizer",
		})
	}
	return opts, nil
}
