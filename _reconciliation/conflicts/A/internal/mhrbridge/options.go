package mhrbridge

import (
	"time"

	"falafel/internal/config"
	"falafel/internal/logging"
	"falafel/internal/secrets"
	"falafel/internal/worker"
)

type Mode string

const (
	ModeLegacyGASJSON   Mode = "legacy_gas_json"
	ModeDirectGoogle    Mode = "direct_google"
	ModeBootstrapWorker Mode = "bootstrap_worker"
	ModeDirectWorker    Mode = "direct_worker"
)

type Options struct {
	Mode    Mode
	Logger  *logging.Logger
	Policy  HostPolicy
	GAS     GASOptions
	Worker  WorkerOptions
	Direct  DirectOptions
	Timeout time.Duration
}

type HostPolicy struct {
	DirectHosts        []string
	LegacyAllowedPorts []int
	WorkerAllowedPorts []int
	DenyPrivateIP      bool
	DenyLoopback       bool
}

type GASOptions struct {
	Enabled        bool
	GoogleIPs      []string
	FrontDomains   []string
	GASHost        string
	ScriptIDs      []string
	AuthKey        secrets.Secret
	RequestTimeout time.Duration
	ConnectTimeout time.Duration
	VerifySSL      bool
}

type WorkerEndpoint struct {
	Name         string
	Weight       int
	HealthURL    string
	StreamURL    string
	BootstrapURL string
	LegacyURL    string
	Identity     worker.EndpointIdentity
	Enabled      bool
}

type WorkerOptions struct {
	Enabled   bool
	Secret    secrets.Secret
	Wire      string
	UserAgent string
	Strategy  worker.Strategy
	Endpoints []WorkerEndpoint
}

type DirectOptions struct {
	Enabled  bool
	Hosts    []string
	SNIHosts []string
}

func BuildOptions(cfg config.MHRBridgeProfile, logger *logging.Logger, authKey, workerSecret, envelopeSecret secrets.Secret) Options {
	mode := Mode(config.NormalizeMHRMode(cfg.Base.Mode))
	opt := Options{
		Mode:   mode,
		Logger: logger.WithFields(map[string]any{"component": "mhr_bridge"}),
		Policy: HostPolicy{
			DirectHosts:        cfg.Base.Direct.Hosts,
			LegacyAllowedPorts: []int{80, 443},
			WorkerAllowedPorts: allowedPortsOrDefault(cfg.Advanced.Policy.AllowedPorts),
			DenyPrivateIP:      cfg.Advanced.Policy.DenyPrivateIP || !cfg.Advanced.Enabled,
			DenyLoopback:       cfg.Advanced.Policy.DenyLoopback || !cfg.Advanced.Enabled,
		},
		GAS: GASOptions{
			Enabled:        cfg.Base.GAS.Enabled,
			GoogleIPs:      cfg.Base.GAS.GoogleIPs,
			FrontDomains:   cfg.Base.GAS.FrontDomains,
			GASHost:        cfg.Base.GAS.GASHost,
			ScriptIDs:      cfg.Base.GAS.ScriptIDs,
			AuthKey:        authKey,
			RequestTimeout: cfg.Base.GAS.RequestTimeout,
			ConnectTimeout: cfg.Base.GAS.ConnectTimeout,
			VerifySSL:      cfg.Base.GAS.VerifySSL != nil && *cfg.Base.GAS.VerifySSL,
		},
		Worker: WorkerOptions{
			Enabled:   cfg.Base.Worker.Enabled,
			Secret:    workerSecret,
			Wire:      cfg.Base.Worker.Wire,
			UserAgent: cfg.Base.Worker.UserAgent,
			Strategy:  parseWorkerStrategy(cfg.Advanced.Pool.Strategy),
			Endpoints: nil,
		},
		Direct: DirectOptions{
			Enabled:  cfg.Base.Direct.Enabled,
			Hosts:    cfg.Base.Direct.Hosts,
			SNIHosts: cfg.Base.Direct.SNIHosts,
		},
		Timeout: cfg.Advanced.Stream.IdleTimeout,
	}
	_ = envelopeSecret // reserved for phased crypto expansion
	for _, ep := range cfg.Base.Worker.Endpoints {
		if !config.NormalizeEndpointEnabled(ep.Enabled) {
			continue
		}
		id := endpointIdentityFromMHR(ep)
		opt.Worker.Endpoints = append(opt.Worker.Endpoints, WorkerEndpoint{
			Name:         ep.Name,
			Weight:       ep.Weight,
			HealthURL:    ep.HealthURL,
			StreamURL:    ep.StreamURL,
			BootstrapURL: ep.BootstrapURL,
			LegacyURL:    ep.LegacyURL,
			Identity:     id,
			Enabled:      true,
		})
	}
	return opt
}

func allowedPortsOrDefault(ports []int) []int {
	if len(ports) == 0 {
		return []int{80, 443}
	}
	return ports
}

func parseWorkerStrategy(raw string) worker.Strategy {
	s, err := worker.ParseStrategy(raw)
	if err != nil {
		return worker.StrategyHealthAware
	}
	return s
}
