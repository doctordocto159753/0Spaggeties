package dnsstrategy

type Config struct {
	Strategy               string           `yaml:"strategy"`
	PreserveDomainTargets  bool             `yaml:"preserve_domain_targets"`
	LocalResolutionAllowed bool             `yaml:"local_resolution_allowed"`
	Scopes                 ScopesConfig     `yaml:"scopes"`
	IPVersion              IPVersionConfig  `yaml:"ip_version"`
	LeakPolicy             LeakPolicyConfig `yaml:"leak_policy"`
	Hosts                  HostsConfig      `yaml:"hosts"`
	Servers                []ServerConfig   `yaml:"servers"`
	Rules                  []RuleConfig     `yaml:"rules"`
	DoH                    DoHConfig        `yaml:"doh"`
	DoT                    DoTConfig        `yaml:"dot"`
	SecureMode             bool             `yaml:"secure_mode"`
	DoHDotAcknowledged     bool             `yaml:"doh_dot_acknowledged"`
}

type ScopesConfig struct {
	Endpoint    EndpointScopeConfig    `yaml:"endpoint"`
	Target      TargetScopeConfig      `yaml:"target"`
	Diagnostics DiagnosticsScopeConfig `yaml:"diagnostics"`
}

type EndpointScopeConfig struct {
	DefaultResolver string `yaml:"default_resolver"`
	AllowHostPins   bool   `yaml:"allow_host_pins"`
	AllowAliases    bool   `yaml:"allow_aliases"`
	PreferIPVersion string `yaml:"prefer_ip_version"`
}

type TargetScopeConfig struct {
	DefaultResolution      string `yaml:"default_resolution"`
	LocalResolutionAllowed bool   `yaml:"local_resolution_allowed"`
	PreserveDomain         bool   `yaml:"preserve_domain"`
}

type DiagnosticsScopeConfig struct {
	Enabled     bool `yaml:"enabled"`
	Bounded     bool `yaml:"bounded"`
	MaxParallel int  `yaml:"max_parallel"`
}

type IPVersionConfig struct {
	Default       string              `yaml:"default"`
	AllowIPv6     bool                `yaml:"allow_ipv6"`
	HappyEyeballs HappyEyeballsConfig `yaml:"happy_eyeballs"`
}

type HappyEyeballsConfig struct {
	Enabled          bool `yaml:"enabled"`
	PrioritizeIPv6   bool `yaml:"prioritize_ipv6"`
	TryDelayMS       int  `yaml:"try_delay_ms"`
	MaxConcurrentTry int  `yaml:"max_concurrent_try"`
}

type LeakPolicyConfig struct {
	BlockLocalTargetResolution bool `yaml:"block_local_target_resolution"`
	BlockUDPDNSFromClient      bool `yaml:"block_udp_dns_from_client"`
	BlockDoTByDefault          bool `yaml:"block_dot_by_default"`
	BlockDoHByDefault          bool `yaml:"block_doh_by_default"`
	WarnIfLocalResolution      bool `yaml:"warn_if_local_resolution_enabled"`
	RejectIPLiteralPrivate     bool `yaml:"reject_ip_literal_private"`
}

type HostsConfig struct {
	Aliases []HostAlias `yaml:"aliases"`
	Pins    []HostPin   `yaml:"pins"`
}

type HostAlias struct {
	Match     string   `yaml:"match"`
	RewriteTo string   `yaml:"rewrite_to"`
	Scopes    []string `yaml:"scope"`
}

type HostPin struct {
	Host   string   `yaml:"host"`
	IPs    []string `yaml:"ips"`
	Scopes []string `yaml:"scope"`
}

type ServerConfig struct {
	Tag          string   `yaml:"tag"`
	Address      string   `yaml:"address"`
	Scope        string   `yaml:"scope"`
	Strategy     string   `yaml:"strategy"`
	Enabled      bool     `yaml:"enabled"`
	ExpectIPs    []string `yaml:"expect_ips"`
	SkipFallback bool     `yaml:"skip_fallback"`
}

type RuleConfig struct {
	Name         string   `yaml:"name"`
	Domains      []string `yaml:"domains"`
	Suffixes     []string `yaml:"domain_suffix"`
	Resolver     string   `yaml:"resolver"`
	AppliesTo    []string `yaml:"applies_to"`
	ExpectIPs    []string `yaml:"expect_ips"`
	SkipFallback bool     `yaml:"skip_fallback"`
	Source       string   `yaml:"source"`
	TargetKind   string   `yaml:"target_kind"`
	Action       string   `yaml:"action"`
	ResolvedIP   []string `yaml:"resolved_ip"`
}

type DoHConfig struct {
	Enabled   bool   `yaml:"enabled"`
	Mode      string `yaml:"mode"`
	Bootstrap string `yaml:"bootstrap"`
}

type DoTConfig struct {
	Enabled bool   `yaml:"enabled"`
	Mode    string `yaml:"mode"`
}

type NetworkPolicyConfig struct {
	UDP  UDPPolicyConfig  `yaml:"udp"`
	QUIC QUICPolicyConfig `yaml:"quic"`
}

type UDPPolicyConfig struct {
	Enabled      bool `yaml:"enabled"`
	RejectUDP443 bool `yaml:"reject_udp_443"`
}

type QUICPolicyConfig struct {
	Enabled                        bool `yaml:"enabled"`
	Experimental                   bool `yaml:"experimental"`
	RequireExplicitAcknowledgement bool `yaml:"require_explicit_acknowledgement"`
	Acknowledged                   bool `yaml:"acknowledged"`
	RejectByDefault                bool `yaml:"reject_by_default"`
}

func DefaultConfig() Config {
	return Config{
		Strategy:               "remote_by_default",
		PreserveDomainTargets:  true,
		LocalResolutionAllowed: false,
		Scopes: ScopesConfig{
			Endpoint: EndpointScopeConfig{
				DefaultResolver: "endpoint-system",
				AllowHostPins:   true,
				AllowAliases:    true,
				PreferIPVersion: "ipv4_only",
			},
			Target: TargetScopeConfig{
				DefaultResolution:      "remote",
				LocalResolutionAllowed: false,
				PreserveDomain:         true,
			},
			Diagnostics: DiagnosticsScopeConfig{Enabled: true, Bounded: true, MaxParallel: 16},
		},
		IPVersion: IPVersionConfig{
			Default:   "ipv4_only",
			AllowIPv6: false,
			HappyEyeballs: HappyEyeballsConfig{
				TryDelayMS:       250,
				MaxConcurrentTry: 4,
			},
		},
		LeakPolicy: LeakPolicyConfig{
			BlockLocalTargetResolution: true,
			BlockUDPDNSFromClient:      true,
			BlockDoTByDefault:          true,
			BlockDoHByDefault:          true,
			WarnIfLocalResolution:      true,
			RejectIPLiteralPrivate:     true,
		},
		Hosts: HostsConfig{
			Aliases: []HostAlias{{Match: "domain:googleapis.cn", RewriteTo: "googleapis.com", Scopes: []string{"endpoint", "diagnostics", "mhr_diagnostics"}}},
			Pins: []HostPin{
				{Host: "dns.alidns.com", IPs: []string{"223.5.5.5", "223.6.6.6", "2400:3200::1", "2400:3200:baba::1"}, Scopes: []string{"endpoint", "diagnostics"}},
				{Host: "one.one.one.one", IPs: []string{"1.1.1.1", "1.0.0.1", "2606:4700:4700::1111", "2606:4700:4700::1001"}, Scopes: []string{"endpoint", "diagnostics"}},
				{Host: "dns.cloudflare.com", IPs: []string{"104.16.132.229", "104.16.133.229", "2606:4700::6810:84e5", "2606:4700::6810:85e5"}, Scopes: []string{"endpoint", "diagnostics"}},
				{Host: "cloudflare-dns.com", IPs: []string{"104.16.248.249", "104.16.249.249", "2606:4700::6810:f8f9", "2606:4700::6810:f9f9"}, Scopes: []string{"endpoint", "diagnostics"}},
				{Host: "dot.pub", IPs: []string{"1.12.12.12", "120.53.53.53"}, Scopes: []string{"endpoint", "diagnostics"}},
				{Host: "dns.google", IPs: []string{"8.8.8.8", "8.8.4.4", "2001:4860:4860::8888", "2001:4860:4860::8844"}, Scopes: []string{"endpoint", "diagnostics"}},
				{Host: "dns.quad9.net", IPs: []string{"9.9.9.9", "149.112.112.112", "2620:fe::fe", "2620:fe::9"}, Scopes: []string{"endpoint", "diagnostics"}},
				{Host: "common.dot.dns.yandex.net", IPs: []string{"77.88.8.8", "77.88.8.1", "2a02:6b8::feed:0ff", "2a02:6b8:0:1::feed:0ff"}, Scopes: []string{"endpoint", "diagnostics"}},
			},
		},
		Servers: []ServerConfig{
			{Tag: "endpoint-system", Address: "system", Scope: "endpoint", Strategy: "ipv4_only", Enabled: true},
			{Tag: "cloudflare-ipv4", Address: "1.1.1.1", Scope: "endpoint_or_diagnostics", Strategy: "ipv4_only", Enabled: true},
			{Tag: "domestic-dns", Address: "223.5.5.5", Scope: "endpoint_only", Strategy: "ipv4_only", ExpectIPs: []string{"geoip:cn"}, SkipFallback: true, Enabled: false},
			{Tag: "remote-system", Address: "system", Scope: "remote_target", Strategy: "ipv4_only", Enabled: true},
		},
		Rules: []RuleConfig{
			{Name: "google-compat", Domains: []string{"domain:googleapis.cn", "domain:gstatic.com"}, Resolver: "cloudflare-ipv4", AppliesTo: []string{"endpoint", "diagnostics", "mhr_diagnostics"}},
			{Name: "reject-client-target-resolution", Source: "client", TargetKind: "user_target", Action: "reject_local_resolution"},
			{Name: "reject-private-after-resolve", ResolvedIP: []string{"geoip:private", "loopback", "link_local", "multicast"}, Action: "reject"},
		},
		DoH: DoHConfig{Mode: "opt_in", Bootstrap: "endpoint_only"},
		DoT: DoTConfig{Mode: "opt_in"},
	}
}

func DefaultNetworkPolicy() NetworkPolicyConfig {
	return NetworkPolicyConfig{
		UDP:  UDPPolicyConfig{Enabled: false, RejectUDP443: true},
		QUIC: QUICPolicyConfig{Enabled: false, Experimental: true, RequireExplicitAcknowledgement: true, RejectByDefault: true},
	}
}
