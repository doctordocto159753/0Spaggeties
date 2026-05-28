package cdnfinalizer

import (
	"bytes"
	"fmt"
	"os"
	"strings"
	"time"

	sharedauth "falafel/internal/auth"
	"falafel/internal/privacycore"
	"falafel/internal/probedefense"
	replaybackend "falafel/internal/replay"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Server               ServerConfig              `yaml:"server"`
	Auth                 AuthConfig                `yaml:"auth"`
	Replay               ReplayConfig              `yaml:"replay"`
	Policy               PolicyConfig              `yaml:"policy"`
	Limits               LimitsConfig              `yaml:"limits"`
	Logging              LoggingConfig             `yaml:"logging"`
	Metrics              MetricsConfig             `yaml:"metrics"`
	ActiveProbeDefense   probedefense.Config       `yaml:"active_probe_defense"`
	PrivacyCore          privacycore.Config        `yaml:"privacy_core"`
	PrivacySecret        []byte                    `yaml:"-"`
	PrivacyFrameObserver privacycore.FrameObserver `yaml:"-"`
	AuthKeyring          *sharedauth.Keyring       `yaml:"-"`
	ReplayBackend        replaybackend.Backend     `yaml:"-"`
}

type ServerConfig struct {
	Listen          string `yaml:"listen"`
	PublicURL       string `yaml:"public_url"`
	FinalizerID     string `yaml:"finalizer_id"`
	StreamPath      string `yaml:"stream_path"`
	HealthPath      string `yaml:"health_path"`
	AdminHealthPath string `yaml:"admin_health_path"`
	AdminTokenEnv   string `yaml:"admin_token_env"`
	MetricsPath     string `yaml:"metrics_path"`
}

type AuthConfig struct {
	KeyID       string                 `yaml:"key_id"`
	KeyEnv      string                 `yaml:"key_env"`
	ActiveKeyID string                 `yaml:"active_key_id"`
	Keys        []sharedauth.KeyConfig `yaml:"keys"`
	TokenTTL    time.Duration          `yaml:"token_ttl"`
	ClockSkew   time.Duration          `yaml:"clock_skew"`
}

type ReplayConfig struct {
	Enabled    bool                      `yaml:"enabled"`
	Backend    string                    `yaml:"backend"`
	Namespace  string                    `yaml:"namespace"`
	FailClosed bool                      `yaml:"fail_closed"`
	Window     time.Duration             `yaml:"window"`
	MaxEntries int                       `yaml:"max_entries"`
	Redis      replaybackend.RedisConfig `yaml:"redis"`
}

type PolicyConfig struct {
	AllowPorts        []int `yaml:"allow_ports"`
	DenyPrivateRanges bool  `yaml:"deny_private_ranges"`
	DenyLoopback      bool  `yaml:"deny_loopback"`
	DenyLinkLocal     bool  `yaml:"deny_link_local"`
	DenyMulticast     bool  `yaml:"deny_multicast"`
}

type LimitsConfig struct {
	MaxConcurrentSessions int           `yaml:"max_concurrent_sessions"`
	IdleTimeout           time.Duration `yaml:"idle_timeout"`
	MaxSessionDuration    time.Duration `yaml:"max_session_duration"`
	DialTimeout           time.Duration `yaml:"dial_timeout"`
}

type LoggingConfig struct {
	Level      string `yaml:"level"`
	HideTarget bool   `yaml:"hide_target"`
}

type MetricsConfig struct {
	Enabled bool `yaml:"enabled"`
}

func LoadConfig(path string) (Config, []byte, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, nil, fmt.Errorf("read config: %w", err)
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	var cfg Config
	if err := dec.Decode(&cfg); err != nil {
		return Config{}, nil, fmt.Errorf("parse config: %w", err)
	}
	if err := cfg.applyDefaults(); err != nil {
		return Config{}, nil, err
	}
	secret, err := cfg.validateAndLoadSecret()
	if err != nil {
		return Config{}, nil, err
	}
	if cfg.PrivacyCore.Enabled {
		privacySecret := os.Getenv(strings.TrimSpace(cfg.PrivacyCore.Encryption.KeyEnv))
		if privacySecret == "" {
			return Config{}, nil, fmt.Errorf("required environment variable %q is not set", strings.TrimSpace(cfg.PrivacyCore.Encryption.KeyEnv))
		}
		cfg.PrivacySecret = []byte(privacySecret)
	}
	return cfg, secret, nil
}

func (c *Config) applyDefaults() error {
	c.ActiveProbeDefense.ApplyDefaults()
	c.PrivacyCore.ApplyDefaults()
	if c.Server.StreamPath == "" {
		c.Server.StreamPath = "/stream"
	}
	if c.Server.HealthPath == "" {
		c.Server.HealthPath = "/health"
	}
	if c.Server.MetricsPath == "" {
		c.Server.MetricsPath = "/metrics"
	}
	if c.Auth.TokenTTL == 0 {
		c.Auth.TokenTTL = 30 * time.Second
	}
	if c.Auth.ClockSkew == 0 {
		c.Auth.ClockSkew = 10 * time.Second
	}
	if c.Replay.Window == 0 {
		c.Replay.Window = 120 * time.Second
	}
	if c.Replay.Backend == "" {
		c.Replay.Backend = "memory"
	}
	if c.Replay.Namespace == "" {
		c.Replay.Namespace = "0spaggeties"
	}
	if c.Replay.MaxEntries == 0 {
		c.Replay.MaxEntries = 100000
	}
	if c.Limits.MaxConcurrentSessions == 0 {
		c.Limits.MaxConcurrentSessions = 1024
	}
	if c.Limits.IdleTimeout == 0 {
		c.Limits.IdleTimeout = 180 * time.Second
	}
	if c.Limits.MaxSessionDuration == 0 {
		c.Limits.MaxSessionDuration = 900 * time.Second
	}
	if c.Limits.DialTimeout == 0 {
		c.Limits.DialTimeout = 8 * time.Second
	}
	return nil
}

func (c *Config) validateAndLoadSecret() ([]byte, error) {
	if strings.TrimSpace(c.Server.Listen) == "" {
		return nil, fmt.Errorf("server.listen is required")
	}
	if strings.TrimSpace(c.Server.FinalizerID) == "" {
		return nil, fmt.Errorf("server.finalizer_id is required")
	}
	if strings.TrimSpace(c.Server.StreamPath) == "" || c.Server.StreamPath[0] != '/' {
		return nil, fmt.Errorf("server.stream_path must start with '/'")
	}
	if strings.TrimSpace(c.Auth.KeyID) == "" && strings.TrimSpace(c.Auth.ActiveKeyID) == "" {
		return nil, fmt.Errorf("auth.key_id is required")
	}
	if len(c.Auth.Keys) == 0 && strings.TrimSpace(c.Auth.KeyEnv) == "" {
		return nil, fmt.Errorf("auth.key_env is required")
	}
	keyring, secret, err := sharedauth.NewKeyringFromEnv(c.Auth.ActiveKeyID, c.Auth.KeyID, c.Auth.KeyEnv, c.Auth.Keys)
	if err != nil {
		return nil, err
	}
	c.AuthKeyring = keyring
	if c.Replay.Enabled {
		backend, err := replaybackend.NewBackend(replaybackend.Config{
			Backend:    c.Replay.Backend,
			Namespace:  c.Replay.Namespace,
			FailClosed: c.Replay.FailClosed || c.Replay.Backend == "redis",
			TTL:        c.Replay.Window,
			Redis:      c.Replay.Redis,
		}, true)
		if err != nil {
			return nil, err
		}
		c.ReplayBackend = backend
	}
	if len(c.Policy.AllowPorts) == 0 {
		return nil, fmt.Errorf("policy.allow_ports is required")
	}
	if err := c.PrivacyCore.Validate(true); err != nil {
		return nil, err
	}
	for _, port := range c.Policy.AllowPorts {
		if port < 1 || port > 65535 {
			return nil, fmt.Errorf("policy.allow_ports has invalid port %d", port)
		}
	}
	return secret, nil
}
