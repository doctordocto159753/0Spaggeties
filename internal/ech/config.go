package ech

import (
	"fmt"
	"time"
)

type Config struct {
	Enabled            bool              `yaml:"enabled"`
	Require            bool              `yaml:"require"`
	Mode               string            `yaml:"mode"`
	VerifyDNSConfig    bool              `yaml:"verify_dns_config"`
	FallbackWithoutECH bool              `yaml:"fallback_without_ech"`
	CacheTTL           time.Duration     `yaml:"cache_ttl"`
	Discovery          DiscoveryConfig   `yaml:"discovery"`
	Static             StaticConfig      `yaml:"static"`
	Rejection          RejectionConfig   `yaml:"rejection"`
	Diagnostics        DiagnosticsConfig `yaml:"diagnostics"`
}

type DiscoveryConfig struct {
	Method            string         `yaml:"method"`
	ResolverScope     string         `yaml:"resolver_scope"`
	AllowStaticConfig bool           `yaml:"allow_static_config"`
	Timeout           time.Duration  `yaml:"timeout"`
	Resolver          ResolverConfig `yaml:"resolver"`
	Windows           WindowsConfig  `yaml:"windows"`
}

type ResolverConfig struct {
	Mode    string        `yaml:"mode"`
	Address string        `yaml:"address"`
	Network string        `yaml:"network"`
	Timeout time.Duration `yaml:"timeout"`
}

type WindowsConfig struct {
	UseSystemDNS                         bool `yaml:"use_system_dns"`
	RequireExplicitResolverIfUnavailable bool `yaml:"require_explicit_resolver_if_unavailable"`
}

type StaticConfig struct {
	ECHConfigListBase64 string `yaml:"ech_config_list_base64"`
}

type RejectionConfig struct {
	FailOnReject         bool `yaml:"fail_on_reject"`
	AllowRetryWithoutECH bool `yaml:"allow_retry_without_ech"`
}

type DiagnosticsConfig struct {
	CheckHTTPSSVCB       bool `yaml:"check_https_svcb"`
	CheckProviderSupport bool `yaml:"check_provider_support"`
	TestConnection       bool `yaml:"test_connection"`
}

func DefaultConfig() Config {
	return Config{
		Mode:               "dns_https_svcb",
		VerifyDNSConfig:    true,
		FallbackWithoutECH: true,
		CacheTTL:           10 * time.Minute,
		Discovery: DiscoveryConfig{
			Method:            "dns_https_svcb",
			ResolverScope:     "endpoint",
			AllowStaticConfig: true,
			Timeout:           5 * time.Second,
			Resolver: ResolverConfig{
				Mode:    "system",
				Network: "udp",
				Timeout: 5 * time.Second,
			},
			Windows: WindowsConfig{
				UseSystemDNS:                         true,
				RequireExplicitResolverIfUnavailable: true,
			},
		},
		Rejection: RejectionConfig{
			FailOnReject:         true,
			AllowRetryWithoutECH: false,
		},
		Diagnostics: DiagnosticsConfig{
			CheckHTTPSSVCB:       true,
			CheckProviderSupport: true,
			TestConnection:       true,
		},
	}
}

func (c *Config) ApplyDefaults() {
	def := DefaultConfig()
	if c.Mode == "" {
		c.Mode = def.Mode
	}
	if c.CacheTTL == 0 {
		c.CacheTTL = def.CacheTTL
	}
	if c.Discovery.Method == "" {
		c.Discovery.Method = def.Discovery.Method
	}
	if c.Discovery.ResolverScope == "" {
		c.Discovery.ResolverScope = def.Discovery.ResolverScope
	}
	if c.Discovery.Timeout == 0 {
		c.Discovery.Timeout = def.Discovery.Timeout
	}
	if c.Discovery.Resolver.Mode == "" {
		c.Discovery.Resolver.Mode = def.Discovery.Resolver.Mode
	}
	if c.Discovery.Resolver.Network == "" {
		c.Discovery.Resolver.Network = def.Discovery.Resolver.Network
	}
	if c.Discovery.Resolver.Timeout == 0 {
		c.Discovery.Resolver.Timeout = c.Discovery.Timeout
	}
	if !c.Enabled {
		c.VerifyDNSConfig = def.VerifyDNSConfig
		c.FallbackWithoutECH = def.FallbackWithoutECH
	}
	if !c.Discovery.AllowStaticConfig && c.Static.ECHConfigListBase64 == "" {
		c.Discovery.AllowStaticConfig = def.Discovery.AllowStaticConfig
	}
	if !c.Discovery.Windows.UseSystemDNS && c.Discovery.Resolver.Mode == "system" {
		c.Discovery.Windows.UseSystemDNS = def.Discovery.Windows.UseSystemDNS
	}
	if !c.Discovery.Windows.RequireExplicitResolverIfUnavailable {
		c.Discovery.Windows.RequireExplicitResolverIfUnavailable = def.Discovery.Windows.RequireExplicitResolverIfUnavailable
	}
	if c.Rejection == (RejectionConfig{}) {
		c.Rejection = def.Rejection
	}
	if c.Diagnostics == (DiagnosticsConfig{}) {
		c.Diagnostics = def.Diagnostics
	}
}

func (c Config) Validate() error {
	c.ApplyDefaults()
	switch c.Mode {
	case "dns_https_svcb", "provider_supported":
	default:
		return fmt.Errorf("%w: unsupported mode %q", ErrInvalidConfig, c.Mode)
	}
	switch c.Discovery.Method {
	case "dns_https_svcb", "static", "disabled":
	default:
		return fmt.Errorf("%w: unsupported discovery.method %q", ErrInvalidConfig, c.Discovery.Method)
	}
	if c.Discovery.ResolverScope != "endpoint" {
		return fmt.Errorf("%w: ECH discovery is endpoint-scope only", ErrInvalidConfig)
	}
	if c.CacheTTL <= 0 {
		return fmt.Errorf("%w: cache_ttl must be positive", ErrInvalidConfig)
	}
	if c.Discovery.Timeout <= 0 {
		return fmt.Errorf("%w: discovery.timeout must be positive", ErrInvalidConfig)
	}
	switch c.Discovery.Resolver.Mode {
	case "system", "explicit":
	default:
		return fmt.Errorf("%w: unsupported discovery.resolver.mode %q", ErrInvalidConfig, c.Discovery.Resolver.Mode)
	}
	switch c.Discovery.Resolver.Network {
	case "udp", "tcp":
	default:
		return fmt.Errorf("%w: unsupported discovery.resolver.network %q", ErrInvalidConfig, c.Discovery.Resolver.Network)
	}
	if c.Discovery.Resolver.Mode == "explicit" && c.Discovery.Resolver.Address == "" {
		return fmt.Errorf("%w: discovery.resolver.address is required when mode=explicit", ErrInvalidConfig)
	}
	if c.Discovery.Resolver.Timeout <= 0 {
		return fmt.Errorf("%w: discovery.resolver.timeout must be positive", ErrInvalidConfig)
	}
	if c.Require && !c.Enabled {
		return fmt.Errorf("%w: require=true requires enabled=true", ErrInvalidConfig)
	}
	if c.Require && c.FallbackWithoutECH {
		return fmt.Errorf("%w: require=true conflicts with fallback_without_ech=true", ErrInvalidConfig)
	}
	if c.Enabled && c.Static.ECHConfigListBase64 != "" {
		if _, err := DecodeStaticConfig(c); err != nil {
			return err
		}
	}
	return nil
}
