package gui

import (
	"encoding/base64"
	"testing"

	sharedauth "falafel/internal/auth"
	"falafel/internal/config"
	"falafel/internal/telebridge"
)

func TestThreatPostureReportsPrivacyDisabledWarning(t *testing.T) {
	cfg := config.AppConfig{ActiveProfile: "cdn_finalizer"}
	cfg.Base.ListenHost = "127.0.0.1"
	cfg.Profiles.CDNFinalizer.Base.SecretEnv = "OSPAGGETIES_SECRET"
	cfg.Profiles.CDNFinalizer.Base.FinalizerID = "f1"
	cfg.Profiles.CDNFinalizer.Base.Endpoints = []config.CDNFinalizerEndpoint{{Name: "cdn", DialAddr: "203.0.113.10:443", TLSServerName: "front.example", HTTPAuthority: "front.example", StreamPath: "/stream"}}
	posture := BuildThreatPosture(cfg)
	if !hasThreat(posture.Warnings, "privacy_core_disabled", ThreatHigh) {
		t.Fatalf("expected privacy disabled high warning: %#v", posture.Warnings)
	}
}

func TestThreatPostureBlocksCriticalProductionRisks(t *testing.T) {
	enabled := true
	cfg := config.AppConfig{ActiveProfile: "cdn_finalizer"}
	cfg.Base.ListenHost = "0.0.0.0"
	cfg.Base.SOCKS5.Enabled = &enabled
	cfg.Base.SOCKS5.Host = "0.0.0.0"
	cfg.Base.SOCKS5.AuthMode = "none"
	cfg.Fingerprint.TLS.AllowInsecureTLS = true
	cfg.Profiles.CDNFinalizer.Advanced.Compat.ExposeTargetHeaders = true
	cfg.NetworkPolicy.QUIC.Enabled = true
	cfg.DNS.LocalResolutionAllowed = true
	posture := BuildThreatPosture(cfg)
	for _, code := range []string{"insecure_tls", "public_socks5_without_auth", "expose_target_headers", "quic_experimental", "local_target_dns"} {
		if !hasThreat(posture.Warnings, code, ThreatBlocking) {
			t.Fatalf("missing blocking warning %s in %#v", code, posture.Warnings)
		}
	}
}

func TestThreatPostureDetectsPublicSOCKS5Host(t *testing.T) {
	enabled := true
	cfg := config.AppConfig{ActiveProfile: "cdn_finalizer"}
	cfg.Base.ListenHost = "127.0.0.1"
	cfg.Base.SOCKS5.Enabled = &enabled
	cfg.Base.SOCKS5.Host = "0.0.0.0"
	cfg.Base.SOCKS5.AuthMode = "none"
	posture := BuildThreatPosture(cfg)
	if !posture.PublicBind {
		t.Fatal("public bind posture must reflect effective SOCKS5 host")
	}
	if !hasThreat(posture.Warnings, "public_socks5_without_auth", ThreatBlocking) {
		t.Fatalf("missing public SOCKS5 blocking warning: %#v", posture.Warnings)
	}
}

func TestThreatWarningsDeterministicOrdering(t *testing.T) {
	cfg := config.AppConfig{ActiveProfile: "cdn_finalizer"}
	cfg.Base.ListenHost = "0.0.0.0"
	first := BuildThreatPosture(cfg).Warnings
	second := BuildThreatPosture(cfg).Warnings
	if len(first) != len(second) {
		t.Fatal("warning count changed")
	}
	for i := range first {
		if first[i] != second[i] {
			t.Fatalf("warnings not deterministic: %#v != %#v", first, second)
		}
	}
}

func TestThreatPostureReflectsEndpointRotationConfig(t *testing.T) {
	cfg := config.AppConfig{ActiveProfile: "cdn_finalizer"}
	posture := BuildThreatPosture(cfg)
	if posture.EndpointRotationEnabled {
		t.Fatal("endpoint rotation should be false when not configured")
	}
	cfg.EndpointRotation.Enabled = true
	posture = BuildThreatPosture(cfg)
	if !posture.EndpointRotationEnabled {
		t.Fatal("endpoint rotation should reflect enabled config")
	}
}

func TestThreatPostureReflectsKeyRotationConfig(t *testing.T) {
	cfg := config.AppConfig{ActiveProfile: "cdn_finalizer"}
	cfg.Profiles.CDNFinalizer.Advanced.Auth.Keys = []sharedauth.KeyConfig{{ID: "k1", Env: "OLD"}}
	posture := BuildThreatPosture(cfg)
	if posture.KeyRotationConfigured {
		t.Fatal("single-key mode must not be reported as key rotation")
	}
	cfg.Profiles.CDNFinalizer.Advanced.Auth.Keys = append(cfg.Profiles.CDNFinalizer.Advanced.Auth.Keys, sharedauth.KeyConfig{ID: "k2", Env: "NEW"})
	posture = BuildThreatPosture(cfg)
	if !posture.KeyRotationConfigured {
		t.Fatal("multi-key config should be reported as key rotation")
	}
}

func TestThreatPostureReflectsActiveProbeDefenseConfig(t *testing.T) {
	disabled := false
	cfg := config.AppConfig{ActiveProfile: "cdn_finalizer"}
	cfg.ActiveProbeDefense.Enabled = &disabled
	posture := BuildThreatPosture(cfg)
	if posture.ActiveProbeDefenseEnabled {
		t.Fatal("active probe defense should reflect explicit disabled config")
	}
	if !hasThreat(posture.Warnings, "active_probe_disabled", ThreatHigh) {
		t.Fatalf("missing active probe disabled warning: %#v", posture.Warnings)
	}
}

func TestThreatPostureReflectsTeleBridgeWebSocketFallback(t *testing.T) {
	cfg := config.AppConfig{ActiveProfile: "cdn_finalizer"}
	tb := telebridge.TeleBridgeConfig{
		Carrier: telebridge.CarrierConfig{
			Fallback: []string{"websocket"},
			WebSocket: telebridge.WebSocketCarrierConfig{
				Enabled: true,
				Endpoints: []telebridge.EndpointConfig{{
					Name: "ws",
					URL:  "wss://edge.example.com/telebridge/ws",
				}},
			},
		},
	}
	posture := BuildThreatPostureWithTeleBridge(cfg, tb)
	if !posture.WebSocketFallbackEnabled {
		t.Fatal("websocket fallback should reflect TeleBridge config")
	}
	if hasThreat(posture.Warnings, "websocket_fallback_disabled", ThreatMedium) {
		t.Fatalf("unexpected websocket disabled warning: %#v", posture.Warnings)
	}
}

func TestThreatPostureECHWarnings(t *testing.T) {
	cfg := config.AppConfig{ActiveProfile: "cdn_finalizer"}
	cfg.ECH.Enabled = true
	cfg.ECH.Require = true
	cfg.ECH.FallbackWithoutECH = false
	posture := BuildThreatPosture(cfg)
	if !posture.ECHEnabled || !posture.ECHRequired {
		t.Fatalf("ECH posture fields not set: %#v", posture)
	}
	if !hasThreat(posture.Warnings, "ech_required_unsupported", ThreatBlocking) {
		t.Fatalf("missing ECH unsupported blocking warning: %#v", posture.Warnings)
	}

	cfg.ECH.Require = false
	cfg.ECH.FallbackWithoutECH = true
	cfg.ECH.Static.ECHConfigListBase64 = base64.StdEncoding.EncodeToString([]byte{0, 3, 1, 2, 3})
	posture = BuildThreatPosture(cfg)
	if !posture.ECHSupportedByEndpoint {
		t.Fatalf("static ECH config should mark endpoint support: %#v", posture)
	}
	if !hasThreat(posture.Warnings, "ech_fallback_allowed", ThreatHigh) {
		t.Fatalf("missing ECH fallback warning: %#v", posture.Warnings)
	}
}

func hasThreat(warnings []ThreatWarning, code string, severity ThreatSeverity) bool {
	for _, warning := range warnings {
		if warning.Code == code && warning.Severity == severity {
			return true
		}
	}
	return false
}
