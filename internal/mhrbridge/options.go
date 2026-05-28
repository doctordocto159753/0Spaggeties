package mhrbridge

import (
	"fmt"
	"strings"
	"time"

	"falafel/internal/config"
	"falafel/internal/logging"
	"falafel/internal/secrets"
	"falafel/internal/transport"
	"falafel/internal/worker"
)

type Options struct {
	Mode config.MHRBridgeMode

	GoogleIP    string
	FrontDomain string
	GASHost     string
	ScriptIDs   []string
	DirectHosts []string
	SNIHosts    []string

	AuthKey        secrets.Secret
	WorkerSecret   secrets.Secret
	EnvelopeSecret secrets.Secret

	VerifySSL             bool
	RequestTimeout        time.Duration
	ConnectTimeout        time.Duration
	DenyPrivateIP         bool
	DenyLoopback          bool
	ScriptCooldown429     time.Duration
	ScriptCooldownTimeout time.Duration
	OpaqueStreamStrategy  string
	LegacyTargetHeaders   bool

	WorkerSpecs    []worker.Spec
	WorkerStrategy worker.Strategy
	WorkerTune     worker.HTTPTune
	OpaqueDialer   transport.StreamDialer

	Logger *logging.Logger
}

func BuildOptions(cfg config.MHRBridgeProfile, logger *logging.Logger, authKey, workerSecret, envelopeSecret secrets.Secret) (Options, error) {
	mode := cfg.Mode()
	switch mode {
	case config.MHRModeLegacyGASJSON, config.MHRModeDirectGoogle, config.MHRModeBootstrapWorker, config.MHRModeDirectWorker:
	default:
		return Options{}, fmt.Errorf("invalid mhr mode %q", cfg.Base.Mode)
	}
	directHosts := make([]string, 0, len(cfg.Base.DirectHosts))
	for _, host := range cfg.Base.DirectHosts {
		if trimmed := strings.TrimSpace(strings.ToLower(host)); trimmed != "" {
			directHosts = append(directHosts, trimmed)
		}
	}
	sniHosts := make([]string, 0, len(cfg.Base.SNIHosts))
	for _, host := range cfg.Base.SNIHosts {
		if trimmed := strings.TrimSpace(strings.ToLower(host)); trimmed != "" {
			sniHosts = append(sniHosts, trimmed)
		}
	}
	specs := cfg.Base.EnabledWorkerSpecs()
	return Options{
		Mode:                  mode,
		GoogleIP:              strings.TrimSpace(cfg.Base.GoogleIP),
		FrontDomain:           strings.TrimSpace(cfg.Base.FrontDomain),
		GASHost:               cfg.Base.EffectiveGASHost(),
		ScriptIDs:             append([]string(nil), cfg.Base.ScriptIDs...),
		DirectHosts:           directHosts,
		SNIHosts:              sniHosts,
		AuthKey:               authKey,
		WorkerSecret:          workerSecret,
		EnvelopeSecret:        envelopeSecret,
		VerifySSL:             cfg.Advanced.EffectiveVerifySSL(),
		RequestTimeout:        cfg.Advanced.RequestTimeout,
		ConnectTimeout:        cfg.Advanced.ConnectTimeout,
		DenyPrivateIP:         cfg.Advanced.EffectiveDenyPrivateIP(),
		DenyLoopback:          cfg.Advanced.EffectiveDenyLoopback(),
		ScriptCooldown429:     cfg.Advanced.ScriptCooldown429,
		ScriptCooldownTimeout: cfg.Advanced.ScriptCooldownTimeout,
		OpaqueStreamStrategy:  strings.TrimSpace(cfg.Advanced.OpaqueStream.Strategy),
		LegacyTargetHeaders:   cfg.Advanced.LegacyTargetHeaders,
		WorkerSpecs:           specs,
		WorkerStrategy:        worker.Strategy(cfg.Advanced.WorkerStrategy),
		WorkerTune: worker.HTTPTune{
			ForceHTTP2:            cfg.Advanced.Transport.ForceHTTP2,
			DisableCompression:    cfg.Advanced.Transport.DisableCompression,
			IdleTimeout:           cfg.Advanced.Transport.IdleTimeout,
			ResponseHeaderTimeout: cfg.Advanced.Transport.ResponseHeaderTimeout,
		},
		Logger: logger,
	}, nil
}
