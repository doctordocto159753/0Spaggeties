package fingerprint

import "falafel/internal/ech"

type Config struct {
	Enabled             bool                      `yaml:"enabled"`
	Profile             string                    `yaml:"profile"`
	TLS                 TLSConfig                 `yaml:"tls"`
	HTTP2               HTTP2Config               `yaml:"http2"`
	HTTPHeaders         HTTPHeadersConfig         `yaml:"http_headers"`
	WebSocket           WebSocketConfig           `yaml:"websocket"`
	DNSSignature        DNSSignatureConfig        `yaml:"dns_signature"`
	ActiveProbeResponse ActiveProbeResponseConfig `yaml:"active_probe_response"`
	ECH                 ech.Config                `yaml:"ech"`
	QUIC                QUICConfig                `yaml:"quic"`
	Strict              bool                      `yaml:"strict"`
	DevMode             bool                      `yaml:"dev_mode"`
}

type TLSConfig struct {
	Enabled          bool     `yaml:"enabled"`
	Library          string   `yaml:"library"`
	ClientHello      string   `yaml:"client_hello"`
	VerifyTLS        bool     `yaml:"verify_tls"`
	AllowInsecureTLS bool     `yaml:"allow_insecure_tls"`
	ServerNameMode   string   `yaml:"server_name_mode"`
	ALPN             ALPNConf `yaml:"alpn"`
}

type ALPNConf struct {
	Mode   string   `yaml:"mode"`
	Values []string `yaml:"values"`
}

type HTTP2Config struct {
	Enabled              bool   `yaml:"enabled"`
	SettingsProfile      string `yaml:"settings_profile"`
	HeaderOrderProfile   string `yaml:"header_order_profile"`
	PseudoHeaderOrder    string `yaml:"pseudo_header_order"`
	MaxConcurrentStreams uint32 `yaml:"max_concurrent_streams"`
	InitialWindowSize    uint32 `yaml:"initial_window_size"`
	MaxFrameSize         uint32 `yaml:"max_frame_size"`
	EnablePush           bool   `yaml:"enable_push"`
}

type HTTPHeadersConfig struct {
	Profile                   string `yaml:"profile"`
	UserAgentMode             string `yaml:"user_agent_mode"`
	UserAgent                 string `yaml:"user_agent"`
	AcceptLanguageMode        string `yaml:"accept_language_mode"`
	HeaderOrderMode           string `yaml:"header_order_mode"`
	ForbidInconsistentHeaders bool   `yaml:"forbid_inconsistent_headers"`
}

type WebSocketConfig struct {
	Profile           string `yaml:"profile"`
	UpgradeMode       string `yaml:"upgrade_mode"`
	PathMode          string `yaml:"path_mode"`
	HostHeaderMode    string `yaml:"host_header_mode"`
	AllowHTTP2RFC8441 bool   `yaml:"allow_http2_rfc8441"`
}

type DNSSignatureConfig struct {
	UseDNSControlPlane          bool   `yaml:"use_dns_control_plane"`
	ForbidLocalTargetResolution bool   `yaml:"forbid_local_target_resolution"`
	DoHDotDefault               string `yaml:"doh_dot_default"`
}

type ActiveProbeResponseConfig struct {
	GenericUnauthorized   bool `yaml:"generic_unauthorized"`
	UniformFailureDelay   bool `yaml:"uniform_failure_delay"`
	HideVersionBeforeAuth bool `yaml:"hide_version_before_auth"`
}

type QUICConfig struct {
	Enabled                        bool `yaml:"enabled"`
	Experimental                   bool `yaml:"experimental"`
	RequireExplicitAcknowledgement bool `yaml:"require_explicit_acknowledgement"`
	Acknowledged                   bool `yaml:"acknowledged"`
	RejectUDP443                   bool `yaml:"reject_udp_443"`
}

func DefaultConfig() Config {
	return Config{
		Profile: ProfileDefault,
		TLS: TLSConfig{
			Enabled:        true,
			Library:        "stdlib",
			ClientHello:    "default",
			VerifyTLS:      true,
			ServerNameMode: "profile_controlled",
			ALPN:           ALPNConf{Mode: "profile_default"},
		},
		HTTP2: HTTP2Config{
			Enabled:              true,
			SettingsProfile:      "default",
			HeaderOrderProfile:   "default",
			PseudoHeaderOrder:    "default",
			MaxConcurrentStreams: 100,
			InitialWindowSize:    65535,
			MaxFrameSize:         16384,
		},
		HTTPHeaders: HTTPHeadersConfig{
			Profile:                   "default",
			UserAgentMode:             "profile_controlled",
			AcceptLanguageMode:        "profile_controlled",
			HeaderOrderMode:           "profile_controlled",
			ForbidInconsistentHeaders: true,
		},
		WebSocket: WebSocketConfig{
			Profile:        "default",
			UpgradeMode:    "standard",
			PathMode:       "profile_controlled",
			HostHeaderMode: "profile_controlled",
		},
		DNSSignature: DNSSignatureConfig{
			UseDNSControlPlane:          true,
			ForbidLocalTargetResolution: true,
			DoHDotDefault:               "disabled",
		},
		ActiveProbeResponse: ActiveProbeResponseConfig{
			GenericUnauthorized:   true,
			UniformFailureDelay:   true,
			HideVersionBeforeAuth: true,
		},
		ECH:  ech.DefaultConfig(),
		QUIC: QUICConfig{Experimental: true, RequireExplicitAcknowledgement: true, RejectUDP443: true},
	}
}

func (c *Config) ApplyDefaults() {
	def := DefaultConfig()
	if c.Profile == "" {
		c.Profile = def.Profile
	}
	if !c.TLS.Enabled {
		c.TLS.Enabled = def.TLS.Enabled
	}
	if !c.TLS.VerifyTLS {
		c.TLS.VerifyTLS = def.TLS.VerifyTLS
	}
	if c.TLS.Library == "" {
		c.TLS.Library = def.TLS.Library
	}
	if c.TLS.ClientHello == "" {
		c.TLS.ClientHello = def.TLS.ClientHello
	}
	if c.TLS.ServerNameMode == "" {
		c.TLS.ServerNameMode = def.TLS.ServerNameMode
	}
	if c.TLS.ALPN.Mode == "" {
		c.TLS.ALPN.Mode = def.TLS.ALPN.Mode
	}
	if c.HTTP2.SettingsProfile == "" {
		c.HTTP2.Enabled = def.HTTP2.Enabled
		c.HTTP2.SettingsProfile = def.HTTP2.SettingsProfile
	}
	if c.HTTP2.HeaderOrderProfile == "" {
		c.HTTP2.HeaderOrderProfile = def.HTTP2.HeaderOrderProfile
	}
	if c.HTTP2.PseudoHeaderOrder == "" {
		c.HTTP2.PseudoHeaderOrder = def.HTTP2.PseudoHeaderOrder
	}
	if c.HTTP2.MaxConcurrentStreams == 0 {
		c.HTTP2.MaxConcurrentStreams = def.HTTP2.MaxConcurrentStreams
	}
	if c.HTTP2.InitialWindowSize == 0 {
		c.HTTP2.InitialWindowSize = def.HTTP2.InitialWindowSize
	}
	if c.HTTP2.MaxFrameSize == 0 {
		c.HTTP2.MaxFrameSize = def.HTTP2.MaxFrameSize
	}
	if c.HTTPHeaders.Profile == "" {
		c.HTTPHeaders.Profile = def.HTTPHeaders.Profile
	}
	if !c.HTTPHeaders.ForbidInconsistentHeaders {
		c.HTTPHeaders.ForbidInconsistentHeaders = def.HTTPHeaders.ForbidInconsistentHeaders
	}
	if c.HTTPHeaders.UserAgentMode == "" {
		c.HTTPHeaders.UserAgentMode = def.HTTPHeaders.UserAgentMode
	}
	if c.HTTPHeaders.AcceptLanguageMode == "" {
		c.HTTPHeaders.AcceptLanguageMode = def.HTTPHeaders.AcceptLanguageMode
	}
	if c.HTTPHeaders.HeaderOrderMode == "" {
		c.HTTPHeaders.HeaderOrderMode = def.HTTPHeaders.HeaderOrderMode
	}
	if c.WebSocket.Profile == "" {
		c.WebSocket.Profile = def.WebSocket.Profile
	}
	if c.WebSocket.UpgradeMode == "" {
		c.WebSocket.UpgradeMode = def.WebSocket.UpgradeMode
	}
	if c.WebSocket.PathMode == "" {
		c.WebSocket.PathMode = def.WebSocket.PathMode
	}
	if c.WebSocket.HostHeaderMode == "" {
		c.WebSocket.HostHeaderMode = def.WebSocket.HostHeaderMode
	}
	if c.DNSSignature.DoHDotDefault == "" {
		c.DNSSignature.UseDNSControlPlane = def.DNSSignature.UseDNSControlPlane
		c.DNSSignature.ForbidLocalTargetResolution = def.DNSSignature.ForbidLocalTargetResolution
		c.DNSSignature.DoHDotDefault = def.DNSSignature.DoHDotDefault
	}
	if !c.ActiveProbeResponse.GenericUnauthorized && !c.ActiveProbeResponse.UniformFailureDelay && !c.ActiveProbeResponse.HideVersionBeforeAuth {
		c.ActiveProbeResponse = def.ActiveProbeResponse
	}
	if !c.QUIC.RejectUDP443 {
		c.QUIC.RejectUDP443 = def.QUIC.RejectUDP443
	}
	c.ECH.ApplyDefaults()
	if c.QUIC == (QUICConfig{}) {
		c.QUIC = def.QUIC
	}
	if !c.QUIC.Experimental {
		c.QUIC.Experimental = def.QUIC.Experimental
	}
	if !c.QUIC.RequireExplicitAcknowledgement {
		c.QUIC.RequireExplicitAcknowledgement = def.QUIC.RequireExplicitAcknowledgement
	}
}
