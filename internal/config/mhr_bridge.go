package config

import (
	"strings"
	"time"

	"falafel/internal/dnsstrategy"
	"falafel/internal/worker"
)

type MHRBridgeMode string

const (
	MHRModeLegacyGASJSON   MHRBridgeMode = "legacy_gas_json"
	MHRModeDirectGoogle    MHRBridgeMode = "direct_google"
	MHRModeBootstrapWorker MHRBridgeMode = "bootstrap_worker"
	MHRModeDirectWorker    MHRBridgeMode = "direct_worker"
	MHRModeRawTCPBootstrap MHRBridgeMode = "raw_tcp_bootstrap"
)

type MHRBridgeProfile struct {
	Base            MHRBridgeBase                  `yaml:"base"`
	Advanced        MHRBridgeAdvanced              `yaml:"advanced"`
	DNS             dnsstrategy.MHRBridgeDNSConfig `yaml:"dns"`
	LegacyGASJSON   MHRLegacyGASJSONConfig         `yaml:"legacy_gas_json"`
	RawTCPBootstrap MHRRawTCPBootstrapConfig       `yaml:"raw_tcp_bootstrap"`
}

type MHRBridgeBase struct {
	Mode              string         `yaml:"mode"`
	GoogleIP          string         `yaml:"google_ip"`
	FrontDomain       string         `yaml:"front_domain"`
	GASHost           string         `yaml:"gas_host"`
	ScriptIDs         []string       `yaml:"script_ids"`
	AuthKeyEnv        string         `yaml:"auth_key_env"`
	DirectHosts       []string       `yaml:"direct_hosts"`
	SNIHosts          []string       `yaml:"sni_hosts"`
	WorkerSecretEnv   string         `yaml:"worker_secret_env"`
	EnvelopeSecretEnv string         `yaml:"envelope_secret_env"`
	WorkerEndpoints   []WorkerConfig `yaml:"worker_endpoints"`
}

type MHRBridgeAdvanced struct {
	Enabled                 bool                      `yaml:"enabled"`
	AllowInsecureWorkerURLs bool                      `yaml:"allow_insecure_worker_urls"`
	VerifySSL               *bool                     `yaml:"verify_ssl"`
	RequestTimeout          time.Duration             `yaml:"request_timeout"`
	ConnectTimeout          time.Duration             `yaml:"connect_timeout"`
	WorkerStrategy          string                    `yaml:"worker_strategy"`
	Transport               NationalAdvancedTransport `yaml:"transport"`
	DenyPrivateIP           *bool                     `yaml:"deny_private_ip"`
	DenyLoopback            *bool                     `yaml:"deny_loopback"`
	ScriptCooldown429       time.Duration             `yaml:"script_cooldown_429"`
	ScriptCooldownTimeout   time.Duration             `yaml:"script_cooldown_timeout"`
	OpaqueStream            MHROpaqueStreamConfig     `yaml:"opaque_stream"`
	LegacyTargetHeaders     bool                      `yaml:"legacy_target_headers"`
}

type MHROpaqueStreamConfig struct {
	Strategy string `yaml:"strategy"`
}

type MHRLegacyGASJSONConfig struct {
	Enabled              bool          `yaml:"enabled"`
	MaxRequestBodyBytes  int           `yaml:"max_request_body_bytes"`
	MaxResponseBodyBytes int           `yaml:"max_response_body_bytes"`
	AllowedSchemes       []string      `yaml:"allowed_schemes"`
	DenyPrivateTargets   *bool         `yaml:"deny_private_targets"`
	Timeout              time.Duration `yaml:"timeout"`
}

type MHRRawTCPBootstrapConfig struct {
	Enabled    bool          `yaml:"enabled"`
	DelegateTo string        `yaml:"delegate_to"`
	TicketTTL  time.Duration `yaml:"ticket_ttl"`
}

func (p *MHRBridgeProfile) Mode() MHRBridgeMode {
	return MHRBridgeMode(strings.TrimSpace(p.Base.Mode))
}

func (a MHRBridgeAdvanced) EffectiveVerifySSL() bool {
	if a.VerifySSL == nil {
		return true
	}
	return *a.VerifySSL
}

func (a MHRBridgeAdvanced) EffectiveDenyPrivateIP() bool {
	if a.DenyPrivateIP == nil {
		return true
	}
	return *a.DenyPrivateIP
}

func (a MHRBridgeAdvanced) EffectiveDenyLoopback() bool {
	if a.DenyLoopback == nil {
		return true
	}
	return *a.DenyLoopback
}

func (l MHRLegacyGASJSONConfig) EffectiveDenyPrivateTargets() bool {
	if l.DenyPrivateTargets == nil {
		return true
	}
	return *l.DenyPrivateTargets
}

func (b *MHRBridgeBase) EffectiveGASHost() string {
	host := strings.TrimSpace(b.GASHost)
	if host == "" {
		return "script.google.com"
	}
	return host
}

func (b *MHRBridgeBase) EnabledWorkerSpecs() []worker.Spec {
	specs := make([]worker.Spec, 0, len(b.WorkerEndpoints))
	for _, w := range b.WorkerEndpoints {
		if !WorkerEffectiveEnabled(w.Enabled) {
			continue
		}
		specs = append(specs, worker.Spec{
			Name:      w.Name,
			Endpoint:  w.ResolvedEndpoint,
			HealthURL: w.HealthURL,
			Weight:    w.Weight,
		})
	}
	return specs
}
