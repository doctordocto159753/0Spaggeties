package gui

import (
	"sort"
	"strings"

	"falafel/internal/config"
	"falafel/internal/telebridge"
)

type ThreatSeverity string

const (
	ThreatBlocking ThreatSeverity = "blocking"
	ThreatHigh     ThreatSeverity = "high"
	ThreatMedium   ThreatSeverity = "medium"
	ThreatInfo     ThreatSeverity = "info"
)

type ThreatWarning struct {
	Code     string         `json:"code"`
	Message  string         `json:"message"`
	Severity ThreatSeverity `json:"severity"`
}

type ThreatPosture struct {
	PrivacyCoreEnabled        bool            `json:"privacy_core_enabled"`
	PrivacyCoreRequired       bool            `json:"privacy_core_required"`
	TrafficProfile            string          `json:"traffic_profile"`
	PaddingEnabled            bool            `json:"padding_enabled"`
	JitterEnabled             bool            `json:"jitter_enabled"`
	CoverEnabled              bool            `json:"cover_enabled"`
	DNSStrategy               string          `json:"dns_strategy"`
	LocalDNSResolutionAllowed bool            `json:"local_dns_resolution_allowed"`
	DoHEnabled                bool            `json:"doh_enabled"`
	DoTEnabled                bool            `json:"dot_enabled"`
	UDP443Rejected            bool            `json:"udp443_rejected"`
	QUICEnabled               bool            `json:"quic_enabled"`
	FingerprintProfile        string          `json:"fingerprint_profile"`
	ChromeLikeBestEffort      bool            `json:"chrome_like_best_effort"`
	WebSocketFallbackEnabled  bool            `json:"websocket_fallback_enabled"`
	EndpointRotationEnabled   bool            `json:"endpoint_rotation_enabled"`
	KeyRotationConfigured     bool            `json:"key_rotation_configured"`
	ExposeTargetHeaders       bool            `json:"expose_target_headers"`
	InsecureTLS               bool            `json:"insecure_tls"`
	UnsupportedMHRMode        bool            `json:"unsupported_mhr_mode"`
	PublicBind                bool            `json:"public_bind"`
	SOCKS5AuthEnabled         bool            `json:"socks5_auth_enabled"`
	ActiveProbeDefenseEnabled bool            `json:"active_probe_defense_enabled"`
	ECHEnabled                bool            `json:"ech_enabled"`
	ECHRequired               bool            `json:"ech_required"`
	ECHSupportedByEndpoint    bool            `json:"ech_supported_by_endpoint"`
	ECHFallbackAllowed        bool            `json:"ech_fallback_allowed"`
	ECHLastDiagnosticStatus   string          `json:"ech_last_diagnostic_status"`
	Warnings                  []ThreatWarning `json:"warnings"`
}

type EffectiveSecuritySummary struct {
	Posture  ThreatPosture   `json:"posture"`
	Warnings []ThreatWarning `json:"warnings"`
}

func BuildThreatPosture(cfg config.AppConfig) ThreatPosture {
	_ = cfg.ApplyDefaults()
	posture := baseThreatPosture(cfg)
	finalizeWarnings(&posture, cfg)
	return posture
}

func BuildThreatPostureWithTeleBridge(cfg config.AppConfig, tb telebridge.TeleBridgeConfig) ThreatPosture {
	_ = cfg.ApplyDefaults()
	telebridgeApplyDefaultsForPosture(&tb)
	posture := baseThreatPosture(cfg)
	posture.WebSocketFallbackEnabled = teleBridgeWebSocketFallbackEnabled(tb)
	posture.ActiveProbeDefenseEnabled = tb.ActiveProbeDefense.EffectiveEnabled()
	posture.KeyRotationConfigured = len(tb.Auth.Keys) > 1
	finalizeWarnings(&posture, cfg)
	return posture
}

func baseThreatPosture(cfg config.AppConfig) ThreatPosture {
	return ThreatPosture{
		PrivacyCoreEnabled:        cfg.PrivacyCore.Enabled,
		PrivacyCoreRequired:       cfg.PrivacyCore.Required,
		TrafficProfile:            cfg.PrivacyCore.TrafficProfile,
		PaddingEnabled:            cfg.PrivacyCore.Padding.Enabled,
		JitterEnabled:             cfg.PrivacyCore.Timing.Enabled,
		CoverEnabled:              cfg.PrivacyCore.Cover.Enabled,
		DNSStrategy:               cfg.DNS.Strategy,
		LocalDNSResolutionAllowed: cfg.DNS.LocalResolutionAllowed,
		DoHEnabled:                false,
		DoTEnabled:                false,
		UDP443Rejected:            cfg.NetworkPolicy.UDP.RejectUDP443,
		QUICEnabled:               cfg.NetworkPolicy.QUIC.Enabled,
		FingerprintProfile:        cfg.Fingerprint.Profile,
		ChromeLikeBestEffort:      cfg.Fingerprint.Profile == "chrome_like",
		EndpointRotationEnabled:   endpointRotationEnabled(cfg),
		KeyRotationConfigured:     keyRotationConfigured(cfg),
		ExposeTargetHeaders:       cfg.Profiles.CDNFinalizer.Advanced.Compat.ExposeTargetHeaders,
		InsecureTLS:               cfg.Fingerprint.TLS.AllowInsecureTLS,
		PublicBind:                anyPublicListener(cfg),
		SOCKS5AuthEnabled:         strings.EqualFold(cfg.Base.SOCKS5.AuthMode, "password"),
		ActiveProbeDefenseEnabled: cfg.ActiveProbeDefense.EffectiveEnabled(),
		ECHEnabled:                cfg.ECH.Enabled || cfg.Fingerprint.ECH.Enabled,
		ECHRequired:               cfg.ECH.Require || cfg.Fingerprint.ECH.Require,
		ECHFallbackAllowed:        cfg.ECH.FallbackWithoutECH || cfg.Fingerprint.ECH.FallbackWithoutECH,
		ECHSupportedByEndpoint:    cfg.ECH.Static.ECHConfigListBase64 != "" || cfg.Fingerprint.ECH.Static.ECHConfigListBase64 != "",
		ECHLastDiagnosticStatus:   "not_checked",
	}
}

func finalizeWarnings(posture *ThreatPosture, cfg config.AppConfig) {
	addWarnings(posture, cfg)
	sort.Slice(posture.Warnings, func(i, j int) bool {
		if severityRank(posture.Warnings[i].Severity) == severityRank(posture.Warnings[j].Severity) {
			return posture.Warnings[i].Code < posture.Warnings[j].Code
		}
		return severityRank(posture.Warnings[i].Severity) < severityRank(posture.Warnings[j].Severity)
	})
}

func addWarnings(posture *ThreatPosture, cfg config.AppConfig) {
	add := func(sev ThreatSeverity, code, msg string) {
		posture.Warnings = append(posture.Warnings, ThreatWarning{Severity: sev, Code: code, Message: msg})
	}
	if posture.InsecureTLS {
		add(ThreatBlocking, "insecure_tls", "insecure TLS is blocked in production")
	}
	if socksPublicNoAuth(cfg) {
		add(ThreatBlocking, "public_socks5_without_auth", "public SOCKS5 requires authentication")
	}
	if posture.ExposeTargetHeaders {
		add(ThreatBlocking, "expose_target_headers", "target headers expose destination metadata")
	}
	if posture.QUICEnabled {
		add(ThreatBlocking, "quic_experimental", "QUIC is not implemented for production P1")
	}
	if posture.LocalDNSResolutionAllowed {
		add(ThreatBlocking, "local_target_dns", "local target DNS resolution is blocked in secure mode")
	}
	if posture.ECHRequired && !posture.ECHSupportedByEndpoint {
		add(ThreatBlocking, "ech_required_unsupported", "ECH is required but endpoint support has not been verified")
	}
	if posture.ECHEnabled && posture.InsecureTLS {
		add(ThreatBlocking, "ech_insecure_tls", "ECH requires TLS verification")
	}
	if cfg.ActiveProfile == "mhr_bridge" {
		mode := string(cfg.Profiles.MHRBridge.Mode())
		if mode == "legacy_gas_json" || mode == "direct_google" {
			add(ThreatBlocking, "unsupported_mhr_mode", "selected mhr mode is not operational in this build")
			posture.UnsupportedMHRMode = true
		}
	}
	if !posture.PrivacyCoreEnabled {
		add(ThreatHigh, "privacy_core_disabled", "Privacy Core is disabled")
	}
	if !posture.ActiveProbeDefenseEnabled {
		add(ThreatHigh, "active_probe_disabled", "active probing defense is disabled")
	}
	if !posture.KeyRotationConfigured {
		add(ThreatHigh, "single_key_mode", "single-key mode is configured; production should use key rotation")
	}
	if posture.ECHEnabled && posture.ECHFallbackAllowed {
		add(ThreatHigh, "ech_fallback_allowed", "ECH fallback is allowed; verify provider/CDN/domain HTTPS/SVCB support before require=true")
	}
	if !posture.PaddingEnabled {
		add(ThreatMedium, "padding_disabled", "padding is disabled")
	}
	if !posture.JitterEnabled {
		add(ThreatMedium, "jitter_disabled", "jitter is disabled")
	}
	if !posture.CoverEnabled {
		add(ThreatMedium, "cover_disabled", "cover traffic is disabled")
	}
	if !posture.WebSocketFallbackEnabled {
		add(ThreatMedium, "websocket_fallback_disabled", "WebSocket fallback is disabled")
	}
	if posture.ChromeLikeBestEffort {
		add(ThreatMedium, "chrome_like_best_effort", "chrome_like is best-effort and not indistinguishable")
	}
	if cfg.PrivacyCore.TrafficProfileMode == "preset" {
		add(ThreatMedium, "traffic_profile_overrides", "strict traffic profile preset overrides compatible shaping fields")
	}
	if posture.TrafficProfile == "low_latency" {
		add(ThreatInfo, "low_latency_selected", "low_latency preserves interactivity with minimal shaping")
	}
	if posture.PrivacyCoreEnabled && !posture.PaddingEnabled && !posture.JitterEnabled && !posture.CoverEnabled {
		add(ThreatInfo, "privacy_enabled_shaping_disabled", "Privacy Core is enabled without shaping controls")
	}
	add(ThreatInfo, "ech_provider_dependent", "ECH depends on CDN/domain/provider support and DNS HTTPS/SVCB records")
}

func severityRank(sev ThreatSeverity) int {
	switch sev {
	case ThreatBlocking:
		return 0
	case ThreatHigh:
		return 1
	case ThreatMedium:
		return 2
	default:
		return 3
	}
}

func isPublicBind(host string) bool {
	return host == "0.0.0.0" || host == "::" || host == "[::]"
}

func anyPublicListener(cfg config.AppConfig) bool {
	if isPublicBind(strings.TrimSpace(cfg.Base.ListenHost)) {
		return true
	}
	httpCfg := cfg.Base.EffectiveHTTPConnect()
	if httpCfg.Enabled && isPublicBind(strings.TrimSpace(httpCfg.Host)) {
		return true
	}
	socksCfg := cfg.Base.EffectiveSOCKS5()
	return socksCfg.Enabled && isPublicBind(strings.TrimSpace(socksCfg.Host))
}

func socksPublicNoAuth(cfg config.AppConfig) bool {
	socksCfg := cfg.Base.EffectiveSOCKS5()
	return socksCfg.Enabled && isPublicBind(strings.TrimSpace(socksCfg.Host)) && !strings.EqualFold(socksCfg.AuthMode, "password")
}

func endpointRotationEnabled(cfg config.AppConfig) bool {
	if cfg.EndpointRotation.Enabled && cfg.EndpointRotation.Strategy != "none" {
		return true
	}
	switch cfg.ActiveProfile {
	case "cdn_finalizer":
		return len(cfg.Profiles.CDNFinalizer.Base.Endpoints) > 1 && cfg.Profiles.CDNFinalizer.Advanced.Pool.Strategy == "health_aware"
	case "mhr_bridge":
		return len(cfg.Profiles.MHRBridge.Base.WorkerEndpoints) > 1 && cfg.Profiles.MHRBridge.Advanced.WorkerStrategy == "health_aware"
	default:
		return false
	}
}

func keyRotationConfigured(cfg config.AppConfig) bool {
	return len(cfg.Profiles.CDNFinalizer.Advanced.Auth.Keys) > 1
}

func teleBridgeWebSocketFallbackEnabled(cfg telebridge.TeleBridgeConfig) bool {
	if !cfg.Carrier.WebSocket.Enabled || len(cfg.Carrier.WebSocket.Endpoints) == 0 {
		return false
	}
	for _, fallback := range cfg.Carrier.Fallback {
		if strings.EqualFold(fallback, "websocket") {
			return true
		}
	}
	return false
}

func telebridgeApplyDefaultsForPosture(cfg *telebridge.TeleBridgeConfig) {
	cfg.ActiveProbeDefense.ApplyDefaults()
}
