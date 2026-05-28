package telebridge

import (
	"bytes"
	"fmt"
	"net/url"
	"os"
	"strings"
	"time"

	sharedauth "falafel/internal/auth"
	"falafel/internal/dnsstrategy"
	"falafel/internal/fingerprint"
	"falafel/internal/privacycore"
	"falafel/internal/probedefense"
	replaybackend "falafel/internal/replay"

	"gopkg.in/yaml.v3"
)

type Config struct {
	TeleBridge TeleBridgeConfig `yaml:"telebridge"`
}

type TeleBridgeConfig struct {
	Role                 string                          `yaml:"role"`
	InstanceID           string                          `yaml:"instance_id"`
	Client               ClientConfig                    `yaml:"client"`
	Session              SessionConfig                   `yaml:"session"`
	Carrier              CarrierConfig                   `yaml:"carrier"`
	Auth                 AuthConfig                      `yaml:"auth"`
	Replay               ReplayConfig                    `yaml:"replay"`
	Policy               PolicyConfig                    `yaml:"policy"`
	Server               RelayServerConf                 `yaml:"server"`
	Limits               RelayLimits                     `yaml:"limits"`
	PrivacyCore          privacycore.Config              `yaml:"privacy_core"`
	Fingerprint          fingerprint.Config              `yaml:"fingerprint"`
	DNS                  dnsstrategy.TeleBridgeDNSConfig `yaml:"dns"`
	ActiveProbeDefense   probedefense.Config             `yaml:"active_probe_defense"`
	PrivacySecret        []byte                          `yaml:"-"`
	PrivacyFrameObserver privacycore.FrameObserver       `yaml:"-"`
	AuthKeyring          *sharedauth.Keyring             `yaml:"-"`
	ReplayBackend        replaybackend.Backend           `yaml:"-"`
}

type ClientConfig struct {
	SOCKS5 SOCKS5ListenerConfig `yaml:"socks5"`
}

type SOCKS5ListenerConfig struct {
	Enabled     *bool  `yaml:"enabled"`
	Host        string `yaml:"host"`
	Port        int    `yaml:"port"`
	AuthMode    string `yaml:"auth_mode"`
	UsernameEnv string `yaml:"username_env"`
	PasswordEnv string `yaml:"password_env"`
}

type SessionConfig struct {
	MaxConcurrent int           `yaml:"max_concurrent"`
	OpenTimeout   time.Duration `yaml:"open_timeout"`
	IdleTimeout   time.Duration `yaml:"idle_timeout"`
	DrainTimeout  time.Duration `yaml:"drain_timeout"`
	MaxLifetime   time.Duration `yaml:"max_lifetime"`
}

type CarrierConfig struct {
	Preferred string                 `yaml:"preferred"`
	Fallback  []string               `yaml:"fallback"`
	H2        H2CarrierConfig        `yaml:"h2"`
	WebSocket WebSocketCarrierConfig `yaml:"websocket"`
}

type H2CarrierConfig struct {
	Endpoints []EndpointConfig `yaml:"endpoints"`
}

type WebSocketCarrierConfig struct {
	Enabled   bool             `yaml:"enabled"`
	Endpoints []EndpointConfig `yaml:"endpoints"`
}

type EndpointConfig struct {
	Name       string `yaml:"name"`
	URL        string `yaml:"url"`
	SNI        string `yaml:"sni"`
	HostHeader string `yaml:"host_header"`
	Weight     int    `yaml:"weight"`
	Priority   int    `yaml:"priority"`
	Carrier    string `yaml:"carrier"`
}

type AuthConfig struct {
	KeyID        string                 `yaml:"key_id"`
	KeyEnv       string                 `yaml:"key_env"`
	ActiveKeyID  string                 `yaml:"active_key_id"`
	Keys         []sharedauth.KeyConfig `yaml:"keys"`
	TokenTTL     time.Duration          `yaml:"token_ttl"`
	ReplayWindow time.Duration          `yaml:"replay_window"`
	ClockSkew    time.Duration          `yaml:"clock_skew"`
}

type ReplayConfig struct {
	Backend    string                    `yaml:"backend"`
	Namespace  string                    `yaml:"namespace"`
	FailClosed bool                      `yaml:"fail_closed"`
	Window     time.Duration             `yaml:"window"`
	MaxEntries int                       `yaml:"max_entries"`
	Redis      replaybackend.RedisConfig `yaml:"redis"`
}

type PolicyConfig struct {
	TargetMode       string   `yaml:"target_mode"`
	AllowPorts       []int    `yaml:"allow_ports"`
	AllowDomains     []string `yaml:"allow_domains"`
	AllowCIDRs       []string `yaml:"allow_cidrs"`
	DenyPrivateRange bool     `yaml:"deny_private_ranges"`
	DenyLoopback     bool     `yaml:"deny_loopback"`
	DenyLinkLocal    bool     `yaml:"deny_link_local"`
	DenyMulticast    bool     `yaml:"deny_multicast"`
}

type RelayServerConf struct {
	Listen          string `yaml:"listen"`
	H2Path          string `yaml:"h2_path"`
	WSPath          string `yaml:"ws_path"`
	HealthPath      string `yaml:"health_path"`
	AdminHealthPath string `yaml:"admin_health_path"`
	AdminTokenEnv   string `yaml:"admin_token_env"`
	MetricsPath     string `yaml:"metrics_path"`
}

type RelayLimits struct {
	MaxConcurrentSessions int           `yaml:"max_concurrent_sessions"`
	IdleTimeout           time.Duration `yaml:"idle_timeout"`
	MaxSessionDuration    time.Duration `yaml:"max_session_duration"`
	DialTimeout           time.Duration `yaml:"dial_timeout"`
}

func LoadConfig(path string) (TeleBridgeConfig, []byte, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return TeleBridgeConfig{}, nil, fmt.Errorf("read config: %w", err)
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	var cfg Config
	if err := dec.Decode(&cfg); err != nil {
		return TeleBridgeConfig{}, nil, fmt.Errorf("parse config: %w", err)
	}
	tb := cfg.TeleBridge
	applyDefaults(&tb)
	if err := validateConfig(tb); err != nil {
		return TeleBridgeConfig{}, nil, err
	}
	keyring, secret, err := sharedauth.NewKeyringFromEnv(tb.Auth.ActiveKeyID, tb.Auth.KeyID, tb.Auth.KeyEnv, tb.Auth.Keys)
	if err != nil {
		return TeleBridgeConfig{}, nil, err
	}
	tb.AuthKeyring = keyring
	replayBackend, err := replaybackend.NewBackend(replaybackend.Config{
		Backend:    tb.Replay.Backend,
		Namespace:  tb.Replay.Namespace,
		FailClosed: tb.Replay.FailClosed || tb.Replay.Backend == "redis",
		TTL:        tb.Replay.Window,
		Redis:      tb.Replay.Redis,
	}, tb.Role == "relay" || tb.Role == "hybrid")
	if err != nil {
		return TeleBridgeConfig{}, nil, err
	}
	tb.ReplayBackend = replayBackend
	if tb.PrivacyCore.Enabled {
		privacySecret := os.Getenv(strings.TrimSpace(tb.PrivacyCore.Encryption.KeyEnv))
		if privacySecret == "" {
			return TeleBridgeConfig{}, nil, fmt.Errorf("required environment variable %q is not set", strings.TrimSpace(tb.PrivacyCore.Encryption.KeyEnv))
		}
		tb.PrivacySecret = []byte(privacySecret)
	}
	return tb, secret, nil
}

func applyDefaults(cfg *TeleBridgeConfig) {
	cfg.PrivacyCore.ApplyDefaults()
	cfg.Fingerprint.ApplyDefaults()
	cfg.ActiveProbeDefense.ApplyDefaults()
	if cfg.Role == "" {
		cfg.Role = "client"
	}
	if cfg.Carrier.Preferred == "" {
		cfg.Carrier.Preferred = "h2_post"
	}
	if cfg.Auth.TokenTTL == 0 {
		cfg.Auth.TokenTTL = 30 * time.Second
	}
	if cfg.Session.MaxConcurrent == 0 {
		cfg.Session.MaxConcurrent = 512
	}
	if cfg.Session.OpenTimeout == 0 {
		cfg.Session.OpenTimeout = 8 * time.Second
	}
	if cfg.Session.DrainTimeout == 0 {
		cfg.Session.DrainTimeout = 10 * time.Second
	}
	if cfg.Session.IdleTimeout == 0 {
		cfg.Session.IdleTimeout = 5 * time.Minute
	}
	if cfg.Session.MaxLifetime == 0 {
		cfg.Session.MaxLifetime = 30 * time.Minute
	}
	if cfg.Auth.ReplayWindow == 0 {
		cfg.Auth.ReplayWindow = 2 * time.Minute
	}
	if cfg.Auth.ClockSkew == 0 {
		cfg.Auth.ClockSkew = 10 * time.Second
	}
	if cfg.Replay.Window == 0 {
		cfg.Replay.Window = 2 * time.Minute
	}
	if cfg.Replay.Backend == "" {
		cfg.Replay.Backend = "memory"
	}
	if cfg.Replay.Namespace == "" {
		cfg.Replay.Namespace = "0spaggeties"
	}
	if cfg.Replay.MaxEntries == 0 {
		cfg.Replay.MaxEntries = 100000
	}
	if cfg.Server.H2Path == "" {
		cfg.Server.H2Path = "/telebridge/stream"
	}
	if cfg.Server.WSPath == "" {
		cfg.Server.WSPath = "/telebridge/ws"
	}
	if cfg.Server.HealthPath == "" {
		cfg.Server.HealthPath = "/health"
	}
	if cfg.Limits.MaxConcurrentSessions == 0 {
		cfg.Limits.MaxConcurrentSessions = 1024
	}
	if cfg.Limits.DialTimeout == 0 {
		cfg.Limits.DialTimeout = 8 * time.Second
	}
	if cfg.Client.SOCKS5.Host == "" {
		cfg.Client.SOCKS5.Host = "127.0.0.1"
	}
	if cfg.Client.SOCKS5.Port == 0 {
		cfg.Client.SOCKS5.Port = 1080
	}
	if cfg.Client.SOCKS5.AuthMode == "" {
		cfg.Client.SOCKS5.AuthMode = "none"
	}
	if cfg.Client.SOCKS5.Enabled == nil {
		v := true
		cfg.Client.SOCKS5.Enabled = &v
	}
}

func validateConfig(cfg TeleBridgeConfig) error {
	switch cfg.Role {
	case "client", "relay", "hybrid":
	default:
		return fmt.Errorf("telebridge.role %q is unsupported", cfg.Role)
	}
	if strings.TrimSpace(cfg.Auth.KeyID) == "" && strings.TrimSpace(cfg.Auth.ActiveKeyID) == "" {
		return fmt.Errorf("telebridge.auth.key_id is required")
	}
	if len(cfg.Auth.Keys) == 0 && strings.TrimSpace(cfg.Auth.KeyEnv) == "" {
		return fmt.Errorf("telebridge.auth.key_env is required")
	}
	if cfg.Auth.TokenTTL <= 0 {
		return fmt.Errorf("telebridge.auth.token_ttl must be > 0")
	}
	if len(cfg.Policy.AllowPorts) == 0 {
		return fmt.Errorf("telebridge.policy.allow_ports must be non-empty")
	}
	for _, p := range cfg.Policy.AllowPorts {
		if p < 1 || p > 65535 {
			return fmt.Errorf("telebridge.policy.allow_ports has invalid port %d", p)
		}
	}
	if cfg.Carrier.Preferred != "h2_post" {
		return fmt.Errorf("telebridge.carrier.preferred %q is unsupported in P1 (expected h2_post)", cfg.Carrier.Preferred)
	}
	for _, fallback := range cfg.Carrier.Fallback {
		if fallback != "websocket" {
			return fmt.Errorf("telebridge.carrier.fallback %q is unsupported in P1", fallback)
		}
	}
	if (cfg.Role == "client" || cfg.Role == "hybrid") && len(cfg.Carrier.H2.Endpoints) == 0 {
		return fmt.Errorf("telebridge.carrier.h2.endpoints must be non-empty for role %q", cfg.Role)
	}
	if cfg.Carrier.WebSocket.Enabled && len(cfg.Carrier.WebSocket.Endpoints) == 0 {
		return fmt.Errorf("telebridge.carrier.websocket.endpoints must be non-empty when websocket.enabled=true")
	}
	for _, ep := range append(append([]EndpointConfig{}, cfg.Carrier.H2.Endpoints...), cfg.Carrier.WebSocket.Endpoints...) {
		if strings.TrimSpace(ep.URL) == "" {
			return fmt.Errorf("telebridge endpoint %q url is required", ep.Name)
		}
		parsed, err := url.Parse(ep.URL)
		if err != nil || parsed.Scheme == "" || parsed.Host == "" {
			return fmt.Errorf("telebridge endpoint %q url is invalid", ep.Name)
		}
		if parsed.RawQuery != "" {
			return fmt.Errorf("telebridge endpoint %q url must not contain query parameters", ep.Name)
		}
	}
	if cfg.Role == "client" || cfg.Role == "hybrid" {
		if cfg.Client.SOCKS5.Enabled != nil && *cfg.Client.SOCKS5.Enabled {
			if strings.TrimSpace(cfg.Client.SOCKS5.Host) == "" {
				return fmt.Errorf("telebridge.client.socks5.host is required")
			}
			if cfg.Client.SOCKS5.Port < 1 || cfg.Client.SOCKS5.Port > 65535 {
				return fmt.Errorf("telebridge.client.socks5.port must be between 1 and 65535")
			}
			switch strings.ToLower(strings.TrimSpace(cfg.Client.SOCKS5.AuthMode)) {
			case "none", "password":
			default:
				return fmt.Errorf("telebridge.client.socks5.auth_mode %q is unsupported", cfg.Client.SOCKS5.AuthMode)
			}
			if isPublicSOCKS5Host(cfg.Client.SOCKS5.Host) && !strings.EqualFold(cfg.Client.SOCKS5.AuthMode, "password") {
				return fmt.Errorf("telebridge.client.socks5 public bind requires auth_mode=password")
			}
			if strings.EqualFold(cfg.Client.SOCKS5.AuthMode, "password") {
				if strings.TrimSpace(cfg.Client.SOCKS5.UsernameEnv) == "" || strings.TrimSpace(cfg.Client.SOCKS5.PasswordEnv) == "" {
					return fmt.Errorf("telebridge.client.socks5 username_env and password_env are required when auth_mode=password")
				}
			}
		}
	}
	if (cfg.Role == "relay" || cfg.Role == "hybrid") && strings.TrimSpace(cfg.Server.Listen) == "" {
		return fmt.Errorf("telebridge.server.listen is required for role %q", cfg.Role)
	}
	if err := cfg.PrivacyCore.Validate(cfg.Role == "relay" || cfg.Role == "client" || cfg.Role == "hybrid"); err != nil {
		return err
	}
	if err := cfg.Fingerprint.Validate(false); err != nil {
		return err
	}
	return nil
}

func isPublicSOCKS5Host(host string) bool {
	switch strings.TrimSpace(host) {
	case "0.0.0.0", "::", "[::]":
		return true
	default:
		return false
	}
}
