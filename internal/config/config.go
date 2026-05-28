// Package config carries the typed configuration model for Falafel v1.
//
// The model is intentionally split into base and advanced layers per profile.
// Base is enough for normal use; advanced is opt-in via `advanced.enabled` and
// only validated when enabled. Every default lives in defaults.go.
//
// Secrets are never embedded. Every secret field stores an env-var name and
// is resolved at startup through the secrets package; that boundary is the
// only place raw secrets enter the process.
package config

import (
	"time"

	"falafel/internal/dnsstrategy"
	"falafel/internal/ech"
	"falafel/internal/endpoint"
	"falafel/internal/fingerprint"
	"falafel/internal/privacycore"
	"falafel/internal/probedefense"
	replaybackend "falafel/internal/replay"
	"falafel/internal/worker"
)

// AppConfig is the top-level configuration. It is the only structure decoded
// from YAML.
type AppConfig struct {
	ActiveProfile      string                          `yaml:"active_profile"`
	Runtime            RuntimeConfig                   `yaml:"runtime"`
	Base               BaseConfig                      `yaml:"base"`
	ECH                ech.Config                      `yaml:"ech"`
	PrivacyCore        privacycore.Config              `yaml:"privacy_core"`
	Fingerprint        fingerprint.Config              `yaml:"fingerprint"`
	Replay             replaybackend.Config            `yaml:"replay"`
	EndpointRotation   endpoint.RotationConfig         `yaml:"endpoint_rotation"`
	ActiveProbeDefense probedefense.Config             `yaml:"active_probe_defense"`
	DNS                dnsstrategy.Config              `yaml:"dns"`
	NetworkPolicy      dnsstrategy.NetworkPolicyConfig `yaml:"network_policy"`
	Profiles           ProfilesConfig                  `yaml:"profiles"`
}

type RuntimeConfig struct {
	ReadinessTimeout time.Duration `yaml:"readiness_timeout"`
	StartupGrace     time.Duration `yaml:"startup_grace"`
}

// BaseConfig holds laptop-wide runtime defaults that apply to every profile.
type BaseConfig struct {
	ListenHost        string        `yaml:"listen_host"`
	ListenPort        int           `yaml:"listen_port"`
	HTTPConnect       HTTPConnect   `yaml:"http_connect"`
	SOCKS5            SOCKS5        `yaml:"socks5"`
	PublicBindAllowed bool          `yaml:"public_bind_allowed"`
	LogLevel          string        `yaml:"log_level"`
	LogFormat         string        `yaml:"log_format"`
	MaxConnections    int           `yaml:"max_connections"`
	ShutdownGrace     time.Duration `yaml:"shutdown_grace"`
	ConnectionIdle    time.Duration `yaml:"connection_idle_timeout"`
}

type HTTPConnect struct {
	Enabled *bool  `yaml:"enabled"`
	Host    string `yaml:"host"`
	Port    int    `yaml:"port"`
}

type SOCKS5 struct {
	Enabled     *bool  `yaml:"enabled"`
	Host        string `yaml:"host"`
	Port        int    `yaml:"port"`
	AuthMode    string `yaml:"auth_mode"`
	UsernameEnv string `yaml:"username_env"`
	PasswordEnv string `yaml:"password_env"`
}

type ListenerRuntimeConfig struct {
	Name    string
	Enabled bool
	Host    string
	Port    int
}

type SOCKS5RuntimeConfig struct {
	ListenerRuntimeConfig
	AuthMode    string
	UsernameEnv string
	PasswordEnv string
}

func (b BaseConfig) EffectiveHTTPConnect() ListenerRuntimeConfig {
	enabled := true
	if b.HTTPConnect.Enabled != nil {
		enabled = *b.HTTPConnect.Enabled
	}
	host := b.HTTPConnect.Host
	if host == "" {
		host = b.ListenHost
	}
	port := b.HTTPConnect.Port
	if port == 0 {
		port = b.ListenPort
	}
	return ListenerRuntimeConfig{
		Name:    "http_connect",
		Enabled: enabled,
		Host:    host,
		Port:    port,
	}
}

func (b BaseConfig) EffectiveSOCKS5() SOCKS5RuntimeConfig {
	enabled := false
	if b.SOCKS5.Enabled != nil {
		enabled = *b.SOCKS5.Enabled
	}
	host := b.SOCKS5.Host
	if host == "" {
		host = b.ListenHost
	}
	port := b.SOCKS5.Port
	if port == 0 {
		port = DefaultSOCKS5Port
	}
	authMode := b.SOCKS5.AuthMode
	if authMode == "" {
		authMode = "none"
	}
	return SOCKS5RuntimeConfig{
		ListenerRuntimeConfig: ListenerRuntimeConfig{
			Name:    "socks5",
			Enabled: enabled,
			Host:    host,
			Port:    port,
		},
		AuthMode:    authMode,
		UsernameEnv: b.SOCKS5.UsernameEnv,
		PasswordEnv: b.SOCKS5.PasswordEnv,
	}
}

// ProfilesConfig groups the three supported profiles. Exactly one is wired
// at runtime — the one selected by `active_profile`.
type ProfilesConfig struct {
	National     NationalProfile     `yaml:"national_server"`
	Reality      RealityProfile      `yaml:"reality_server"`
	Postchi      PostchiProfile      `yaml:"postchiha"`
	MHRBridge    MHRBridgeProfile    `yaml:"mhr_bridge"`
	CDNFinalizer CDNFinalizerProfile `yaml:"cdn_finalizer"`
}

// ============================================================================
// national_server
// ============================================================================

// NationalProfile is the Worker-relayed laptop profile.
type NationalProfile struct {
	Base     NationalBase     `yaml:"base"`
	Advanced NationalAdvanced `yaml:"advanced"`
}

type NationalBase struct {
	SecretEnv string         `yaml:"secret_env"`
	Workers   []WorkerConfig `yaml:"workers"`
}

// WorkerConfig describes one Worker endpoint in the national pool.
//
// Prefer explicit dial_addr, tls_server_name, http_authority, stream_path.
// Legacy edge_url is still accepted; it is normalised into separated fields
// during validation.
type WorkerConfig struct {
	Name             string                  `yaml:"name"`
	EdgeURL          string                  `yaml:"edge_url,omitempty"`
	DialAddr         string                  `yaml:"dial_addr,omitempty"`
	TLSServerName    string                  `yaml:"tls_server_name,omitempty"`
	HTTPAuthority    string                  `yaml:"http_authority,omitempty"`
	StreamPath       string                  `yaml:"stream_path,omitempty"`
	Scheme           string                  `yaml:"scheme,omitempty"`
	TLSSkipVerify    bool                    `yaml:"tls_skip_verify,omitempty"`
	HealthURL        string                  `yaml:"health_url,omitempty"`
	Weight           int                     `yaml:"weight"`
	Enabled          *bool                   `yaml:"enabled,omitempty"`
	ResolvedEndpoint worker.EndpointIdentity `yaml:"-"`
}

type NationalAdvanced struct {
	Enabled       bool                      `yaml:"enabled"`
	LoadBalancing NationalLoadBalancing     `yaml:"load_balancing"`
	Transport     NationalAdvancedTransport `yaml:"transport"`
	AllowInsecure bool                      `yaml:"allow_insecure_worker_urls"`
}

type NationalLoadBalancing struct {
	Strategy    string           `yaml:"strategy"`
	HealthCheck NationalHealth   `yaml:"health_check"`
	Retry       NationalPreRetry `yaml:"retry"`
}

type NationalHealth struct {
	Enabled           bool          `yaml:"enabled"`
	Interval          time.Duration `yaml:"interval"`
	Timeout           time.Duration `yaml:"timeout"`
	FailureThreshold  int           `yaml:"failure_threshold"`
	RecoveryThreshold int           `yaml:"recovery_threshold"`
}

type NationalPreRetry struct {
	MaxAttempts       int           `yaml:"max_attempts"`
	PerAttemptTimeout time.Duration `yaml:"per_attempt_timeout"`
}

type NationalAdvancedTransport struct {
	ForceHTTP2            bool          `yaml:"force_http2"`
	DisableCompression    bool          `yaml:"disable_compression"`
	IdleTimeout           time.Duration `yaml:"idle_timeout"`
	ResponseHeaderTimeout time.Duration `yaml:"response_header_timeout"`
	StreamCopyBufferKiB   int           `yaml:"stream_copy_buffer_kb"`
}

// ============================================================================
// reality_server
// ============================================================================

// RealityProfile holds the embedded-Xray REALITY runtime. It is explicit —
// no scanner, no tester, no CIDR probing, no hidden endpoint discovery.
type RealityProfile struct {
	Base     RealityBase                  `yaml:"base"`
	Advanced RealityAdvanced              `yaml:"advanced"`
	DNS      dnsstrategy.RealityDNSConfig `yaml:"dns"`
}

type RealityBase struct {
	Server       string `yaml:"server"`
	Port         int    `yaml:"port"`
	UUIDEnv      string `yaml:"uuid_env"`
	PublicKeyEnv string `yaml:"public_key_env"`
	ShortIDEnv   string `yaml:"short_id_env"`
	SNI          string `yaml:"sni"`
	Flow         string `yaml:"flow"`
}

type RealityAdvanced struct {
	Enabled      bool            `yaml:"enabled"`
	Xray         RealityXray     `yaml:"xray"`
	Stream       RealityStream   `yaml:"stream"`
	XrayBalancer RealityBalancer `yaml:"xray_balancer"`
}

type RealityXray struct {
	Fingerprint string `yaml:"fingerprint"`
	Network     string `yaml:"network"`
	Security    string `yaml:"security"`
	Encryption  string `yaml:"encryption"`
}

type RealityStream struct {
	CopyBufferKiB int `yaml:"copy_buffer_kb"`
}

// RealityBalancer holds the explicit endpoint list used by Xray's own
// balancer. Falafel does not implement a Go-side balancer for REALITY.
type RealityBalancer struct {
	Enabled   bool              `yaml:"enabled"`
	Endpoints []RealityEndpoint `yaml:"endpoints"`
}

type RealityEndpoint struct {
	Name   string `yaml:"name"`
	Server string `yaml:"server"`
	Port   int    `yaml:"port"`
}

// ============================================================================
// postchiha
// ============================================================================

// PostchiProfile is the private multi-hop profile.
type PostchiProfile struct {
	Base     PostchiBase                    `yaml:"base"`
	Advanced PostchiAdvanced                `yaml:"advanced"`
	DNS      dnsstrategy.PostchihaDNSConfig `yaml:"dns"`
}

type PostchiBase struct {
	PostchiSecretEnv  string                `yaml:"postchi_secret_env"`
	PostchiWorkers    []PostchiWorkerConfig `yaml:"postchi_workers"`
	EdgeWorkers       []EdgeWorkerConfig    `yaml:"edge_workers"`
	FinalizerRequired *bool                 `yaml:"finalizer_required"`
	// FinalizerSecretEnv is the env-var name for the inner AEAD secret (only
	// the laptop and finalizer see target plaintext). Never a finalizer host.
	FinalizerSecretEnv string `yaml:"finalizer_secret_env"`
	EdgeRouteID        string `yaml:"edge_route_id"`
	EdgeHint           string `yaml:"edge_hint"`
	// DeprecatedClientFinalizer maps the legacy "finalizer:" YAML key. Server/port
	// are forbidden on the laptop unless advanced.allow_legacy_client_finalizer_locator.
	DeprecatedClientFinalizer *DeprecatedClientFinalizerYAML `yaml:"finalizer,omitempty"`
}

// DeprecatedClientFinalizerYAML is the legacy structured finalizer block from
// laptops that once carried locator fields. Only secret_env may be used when
// locator fields are absent.
type DeprecatedClientFinalizerYAML struct {
	Server             string `yaml:"server,omitempty"`
	Port               int    `yaml:"port,omitempty"`
	FinalizerSecretEnv string `yaml:"finalizer_secret_env,omitempty"`
}

type PostchiWorkerConfig struct {
	Name             string                  `yaml:"name"`
	URL              string                  `yaml:"url,omitempty"`
	DialAddr         string                  `yaml:"dial_addr,omitempty"`
	TLSServerName    string                  `yaml:"tls_server_name,omitempty"`
	HTTPAuthority    string                  `yaml:"http_authority,omitempty"`
	StreamPath       string                  `yaml:"stream_path,omitempty"`
	Scheme           string                  `yaml:"scheme,omitempty"`
	TLSSkipVerify    bool                    `yaml:"tls_skip_verify,omitempty"`
	HealthURL        string                  `yaml:"health_url,omitempty"`
	Enabled          *bool                   `yaml:"enabled,omitempty"`
	ResolvedEndpoint worker.EndpointIdentity `yaml:"-"`
}

// EdgeWorkerConfig captures the full capability matrix for a single edge.
// `MaxStreamDuration` is parsed as a duration; the literal "unbounded" maps
// to zero (no bound).
type EdgeWorkerConfig struct {
	Name                string                  `yaml:"name"`
	Platform            string                  `yaml:"platform"`
	EdgeURL             string                  `yaml:"edge_url,omitempty"`
	DialAddr            string                  `yaml:"dial_addr,omitempty"`
	TLSServerName       string                  `yaml:"tls_server_name,omitempty"`
	HTTPAuthority       string                  `yaml:"http_authority,omitempty"`
	StreamPath          string                  `yaml:"stream_path,omitempty"`
	Scheme              string                  `yaml:"scheme,omitempty"`
	TLSSkipVerify       bool                    `yaml:"tls_skip_verify,omitempty"`
	Role                string                  `yaml:"role"`
	SupportsLongStream  bool                    `yaml:"supports_long_stream"`
	SupportsWebsocket   bool                    `yaml:"supports_websocket"`
	SupportsHTTP2Stream bool                    `yaml:"supports_http2_streaming"`
	MaxStreamDuration   DurationOrInf           `yaml:"max_stream_duration"`
	AllowStatefulTunnel bool                    `yaml:"allow_stateful_tunnel"`
	Weight              int                     `yaml:"weight"`
	HealthURL           string                  `yaml:"health_url,omitempty"`
	Enabled             *bool                   `yaml:"enabled,omitempty"`
	ResolvedEndpoint    worker.EndpointIdentity `yaml:"-"`
}

type PostchiAdvanced struct {
	Enabled bool `yaml:"enabled"`
	// AllowLegacyClientFinalizerLocator permits deprecated finalizer.server/host
	// in laptop YAML (test/migration only).
	AllowLegacyClientFinalizerLocator bool                  `yaml:"allow_legacy_client_finalizer_locator"`
	PostchiBalancing                  PostchiBalancing      `yaml:"postchi_balancing"`
	EdgeBalancing                     PostchiBalancing      `yaml:"edge_balancing"`
	HealthCheck                       NationalHealth        `yaml:"health_check"`
	Retry                             NationalPreRetry      `yaml:"retry"`
	Envelope                          PostchiEnvelopeConfig `yaml:"envelope"`
	Stream                            PostchiStream         `yaml:"stream"`
	DirectEdge                        PostchiDirectEdge     `yaml:"direct_edge"`
	AllowInsecure                     bool                  `yaml:"allow_insecure_worker_urls"`
}

type PostchiBalancing struct {
	Strategy string `yaml:"strategy"`
}

type PostchiEnvelopeConfig struct {
	OuterTTL         time.Duration `yaml:"outer_ttl"`
	InnerTTL         time.Duration `yaml:"inner_ttl"`
	ReplayCacheSize  int           `yaml:"replay_cache_size"`
	AllowedClockSkew time.Duration `yaml:"allowed_clock_skew"`
}

type PostchiStream struct {
	CopyBufferKiB int           `yaml:"copy_buffer_kb"`
	IdleTimeout   time.Duration `yaml:"idle_timeout"`
}

// PostchiDirectEdge governs the advanced-only "skip finalizer" topology.
// When enabled, the finalizer is bypassed and edges deliver final traffic
// directly. This is disabled by default and rejected unless advanced mode
// is explicitly enabled.
type PostchiDirectEdge struct {
	Enabled bool `yaml:"enabled"`
	// WorkerDestinationPolicyAcknowledged must be explicitly set when direct_edge
	// is enabled — operators certify Cloudflare Workers implement SSRF-safe
	// destination resolution comparable to postchi_finalizer policy.
	WorkerDestinationPolicyAcknowledged bool `yaml:"worker_destination_policy_acknowledged"`
}
