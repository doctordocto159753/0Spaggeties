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

	"falafel/internal/worker"
)

// AppConfig is the top-level configuration. It is the only structure decoded
// from YAML.
type AppConfig struct {
	Version       int            `yaml:"version"`
	ActiveProfile string         `yaml:"active_profile"`
	Base          BaseConfig     `yaml:"base"`
	Profiles      ProfilesConfig `yaml:"profiles"`
}

// BaseConfig holds laptop-wide runtime defaults that apply to every profile.
type BaseConfig struct {
	ListenHost        string            `yaml:"listen_host"`
	ListenPort        int               `yaml:"listen_port"`
	HTTPConnect       HTTPConnectConfig `yaml:"http_connect"`
	SOCKS5            SOCKS5Config      `yaml:"socks5"`
	SOCKS5Enabled     bool              `yaml:"socks5_enabled"`
	SOCKS5Host        string            `yaml:"socks5_host"`
	SOCKS5Port        int               `yaml:"socks5_port"`
	PublicBindAllowed bool              `yaml:"public_bind_allowed"`
	LogLevel          string            `yaml:"log_level"`
	LogFormat         string            `yaml:"log_format"`
	MaxConnections    int               `yaml:"max_connections"`
	ShutdownGrace     time.Duration     `yaml:"shutdown_grace"`
	ConnectionIdle    time.Duration     `yaml:"connection_idle_timeout"`
}

type HTTPConnectConfig struct {
	Enabled *bool  `yaml:"enabled,omitempty"`
	Host    string `yaml:"host"`
	Port    int    `yaml:"port"`
}

type SOCKS5Config struct {
	Enabled          *bool         `yaml:"enabled,omitempty"`
	Host             string        `yaml:"host"`
	Port             int           `yaml:"port"`
	AuthEnabled      bool          `yaml:"auth_enabled"`
	UsernameEnv      string        `yaml:"username_env"`
	PasswordEnv      string        `yaml:"password_env"`
	HandshakeTimeout time.Duration `yaml:"handshake_timeout"`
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

type MHRBridgeProfile struct {
	Base     MHRBridgeBase     `yaml:"base"`
	Advanced MHRBridgeAdvanced `yaml:"advanced"`
}

type MHRBridgeBase struct {
	Mode   string          `yaml:"mode"`
	GAS    MHRGASConfig    `yaml:"gas"`
	Worker MHRWorkerConfig `yaml:"worker"`
	Direct MHRDirectConfig `yaml:"direct"`
	Legacy MHRLegacyConfig `yaml:"legacy"`
}

type MHRGASConfig struct {
	Enabled        bool          `yaml:"enabled"`
	GoogleIP       string        `yaml:"google_ip"`
	GoogleIPs      []string      `yaml:"google_ips"`
	FrontDomain    string        `yaml:"front_domain"`
	FrontDomains   []string      `yaml:"front_domains"`
	GASHost        string        `yaml:"gas_host"`
	ScriptID       string        `yaml:"script_id"`
	ScriptIDs      []string      `yaml:"script_ids"`
	AuthKeyEnv     string        `yaml:"auth_key_env"`
	RequestTimeout time.Duration `yaml:"request_timeout"`
	ConnectTimeout time.Duration `yaml:"connect_timeout"`
	VerifySSL      *bool         `yaml:"verify_ssl,omitempty"`
}

type MHRWorkerConfig struct {
	Enabled   bool                `yaml:"enabled"`
	SecretEnv string              `yaml:"secret_env"`
	Wire      string              `yaml:"wire"`
	UserAgent string              `yaml:"user_agent"`
	Endpoints []MHRWorkerEndpoint `yaml:"endpoints"`
}

type MHRWorkerEndpoint struct {
	Name          string `yaml:"name"`
	QuotaGroup    string `yaml:"quota_group"`
	Weight        int    `yaml:"weight"`
	HealthURL     string `yaml:"health_url"`
	StreamURL     string `yaml:"stream_url"`
	BootstrapURL  string `yaml:"bootstrap_url"`
	LegacyURL     string `yaml:"legacy_url"`
	DialAddr      string `yaml:"dial_addr"`
	TLSServerName string `yaml:"tls_server_name"`
	HTTPAuthority string `yaml:"http_authority"`
	Enabled       *bool  `yaml:"enabled,omitempty"`
}

type MHRDirectConfig struct {
	Enabled  bool          `yaml:"enabled"`
	Hosts    []string      `yaml:"hosts"`
	SNIHosts []string      `yaml:"sni_hosts"`
	Scan     MHRScanConfig `yaml:"scan"`
}

type MHRScanConfig struct {
	Enabled            bool          `yaml:"enabled"`
	FetchIPsFromAPI    bool          `yaml:"fetch_ips_from_api"`
	MaxIPsToScan       int           `yaml:"max_ips_to_scan"`
	ScanBatchSize      int           `yaml:"scan_batch_size"`
	GoogleIPValidation bool          `yaml:"google_ip_validation"`
	Interval           time.Duration `yaml:"interval"`
	Timeout            time.Duration `yaml:"timeout"`
}

type MHRLegacyConfig struct {
	MaxBodyBytes         int64         `yaml:"max_body_bytes"`
	MaxResponseBodyBytes int64         `yaml:"max_response_body_bytes"`
	StripBrotli          bool          `yaml:"strip_brotli"`
	StripHopHeaders      bool          `yaml:"strip_hop_headers"`
	MITM                 MHRMITMConfig `yaml:"mitm"`
}

type MHRMITMConfig struct {
	Enabled      bool   `yaml:"enabled"`
	AutoGenerate bool   `yaml:"auto_generate"`
	CACertPath   string `yaml:"ca_cert_path"`
	CAKeyPath    string `yaml:"ca_key_path"`
	CertCacheDir string `yaml:"cert_cache_dir"`
}

type MHRBridgeAdvanced struct {
	Enabled bool            `yaml:"enabled"`
	Pool    MHRPoolConfig   `yaml:"pool"`
	Stream  MHRStreamConfig `yaml:"stream"`
	Crypto  MHRCryptoConfig `yaml:"crypto"`
	Replay  MHRReplayConfig `yaml:"replay"`
	Policy  MHRPolicyConfig `yaml:"policy"`
}

type MHRPoolConfig struct {
	Strategy string `yaml:"strategy"`
}

type MHRStreamConfig struct {
	PersistentChannel    bool          `yaml:"persistent_channel"`
	Multiplex            bool          `yaml:"multiplex"`
	MaxStreamsPerChannel int           `yaml:"max_streams_per_channel"`
	IdleKeepalive        time.Duration `yaml:"idle_keepalive_interval"`
	IdleTimeout          time.Duration `yaml:"idle_timeout"`
	MaxSessionDuration   time.Duration `yaml:"max_session_duration"`
}

type MHRCryptoConfig struct {
	Scheme             string        `yaml:"scheme"`
	EnvelopeSecretEnv  string        `yaml:"envelope_secret_env"`
	SessionKeyRotation bool          `yaml:"session_key_rotation"`
	RekeyAfterBytes    int64         `yaml:"rekey_after_bytes"`
	RekeyAfterDuration time.Duration `yaml:"rekey_after_duration"`
}

type MHRReplayConfig struct {
	Enabled                  bool          `yaml:"enabled"`
	Window                   time.Duration `yaml:"window"`
	MaxEntries               int           `yaml:"max_entries"`
	RequireMonotonicSequence bool          `yaml:"require_monotonic_sequence"`
}

type MHRPolicyConfig struct {
	AllowedPorts     []int `yaml:"allowed_ports"`
	DenyPrivateIP    bool  `yaml:"deny_private_ip"`
	DenyLoopback     bool  `yaml:"deny_loopback"`
	HideTargetInLogs bool  `yaml:"hide_target_in_logs"`
}

type CDNFinalizerProfile struct {
	Base     CDNFinalizerBase     `yaml:"base"`
	Advanced CDNFinalizerAdvanced `yaml:"advanced"`
}

type CDNFinalizerBase struct {
	SecretEnv   string                 `yaml:"secret_env"`
	Endpoints   []CDNFinalizerEndpoint `yaml:"endpoints"`
	FinalizerID string                 `yaml:"finalizer_id"`
}

type CDNFinalizerEndpoint struct {
	Name          string `yaml:"name"`
	Weight        int    `yaml:"weight"`
	DialAddr      string `yaml:"dial_addr"`
	TLSServerName string `yaml:"tls_server_name"`
	HTTPAuthority string `yaml:"http_authority"`
	StreamPath    string `yaml:"stream_path"`
	HealthURL     string `yaml:"health_url"`
	CDNProvider   string `yaml:"cdn_provider"`
	Enabled       *bool  `yaml:"enabled,omitempty"`
}

type CDNFinalizerAdvanced struct {
	Enabled bool            `yaml:"enabled"`
	Pool    CDNPoolConfig   `yaml:"pool"`
	Stream  CDNStreamConfig `yaml:"stream"`
	Auth    CDNAuthConfig   `yaml:"auth"`
	Replay  CDNReplayConfig `yaml:"replay"`
	Policy  CDNPolicyConfig `yaml:"policy"`
}

type CDNPoolConfig struct {
	Strategy string `yaml:"strategy"`
}

type CDNStreamConfig struct {
	PersistentChannel  bool          `yaml:"persistent_channel"`
	IdleTimeout        time.Duration `yaml:"idle_timeout"`
	MaxSessionDuration time.Duration `yaml:"max_session_duration"`
}

type CDNAuthConfig struct {
	KeyID    string        `yaml:"key_id"`
	TokenTTL time.Duration `yaml:"token_ttl"`
}

type CDNReplayConfig struct {
	Enabled    bool          `yaml:"enabled"`
	Window     time.Duration `yaml:"window"`
	MaxEntries int           `yaml:"max_entries"`
}

type CDNPolicyConfig struct {
	AllowedPorts     []int `yaml:"allowed_ports"`
	DenyPrivateIP    bool  `yaml:"deny_private_ip"`
	DenyLoopback     bool  `yaml:"deny_loopback"`
	HideTargetInLogs bool  `yaml:"hide_target_in_logs"`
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
	Base     RealityBase     `yaml:"base"`
	Advanced RealityAdvanced `yaml:"advanced"`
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
	Base     PostchiBase     `yaml:"base"`
	Advanced PostchiAdvanced `yaml:"advanced"`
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
