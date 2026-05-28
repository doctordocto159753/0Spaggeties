package config

import (
	"time"

	sharedauth "falafel/internal/auth"
	"falafel/internal/dnsstrategy"
)

type CDNFinalizerProfile struct {
	Base     CDNFinalizerBase                  `yaml:"base"`
	Advanced CDNFinalizerAdvanced              `yaml:"advanced"`
	DNS      dnsstrategy.CDNFinalizerDNSConfig `yaml:"dns"`
}

type CDNFinalizerBase struct {
	SecretEnv   string                 `yaml:"secret_env"`
	FinalizerID string                 `yaml:"finalizer_id"`
	Endpoints   []CDNFinalizerEndpoint `yaml:"endpoints"`
}

type CDNFinalizerEndpoint struct {
	Name          string `yaml:"name"`
	CDNProvider   string `yaml:"cdn_provider"`
	Weight        int    `yaml:"weight"`
	DialAddr      string `yaml:"dial_addr"`
	TLSServerName string `yaml:"tls_server_name"`
	HTTPAuthority string `yaml:"http_authority"`
	StreamPath    string `yaml:"stream_path"`
	HealthURL     string `yaml:"health_url"`
	Enabled       *bool  `yaml:"enabled,omitempty"`
}

type CDNFinalizerAdvanced struct {
	Enabled bool                     `yaml:"enabled"`
	Pool    CDNFinalizerPoolConfig   `yaml:"pool"`
	Stream  CDNFinalizerStreamConfig `yaml:"stream"`
	Auth    CDNFinalizerAuthConfig   `yaml:"auth"`
	Replay  CDNFinalizerReplayConfig `yaml:"replay"`
	Policy  CDNFinalizerPolicyConfig `yaml:"policy"`
	Compat  CDNFinalizerCompatConfig `yaml:"compat"`
}

type CDNFinalizerPoolConfig struct {
	Strategy string        `yaml:"strategy"`
	Cooldown time.Duration `yaml:"cooldown"`
}

type CDNFinalizerStreamConfig struct {
	Carrier            string        `yaml:"carrier"`
	PersistentChannel  bool          `yaml:"persistent_channel"`
	IdleTimeout        time.Duration `yaml:"idle_timeout"`
	MaxSessionDuration time.Duration `yaml:"max_session_duration"`
	CopyBufferKiB      int           `yaml:"copy_buffer_kb"`
}

type CDNFinalizerAuthConfig struct {
	KeyID       string                 `yaml:"key_id"`
	ActiveKeyID string                 `yaml:"active_key_id"`
	Keys        []sharedauth.KeyConfig `yaml:"keys"`
	TokenTTL    time.Duration          `yaml:"token_ttl"`
}

type CDNFinalizerReplayConfig struct {
	Enabled    bool          `yaml:"enabled"`
	Window     time.Duration `yaml:"window"`
	MaxEntries int           `yaml:"max_entries"`
}

type CDNFinalizerPolicyConfig struct {
	AllowedPorts     []int `yaml:"allowed_ports"`
	DenyPrivateIP    bool  `yaml:"deny_private_ip"`
	DenyLoopback     bool  `yaml:"deny_loopback"`
	DenyLinkLocal    bool  `yaml:"deny_link_local"`
	HideTargetInLogs bool  `yaml:"hide_target_in_logs"`
}

type CDNFinalizerCompatConfig struct {
	ExposeTargetHeaders bool `yaml:"expose_target_headers"`
}
