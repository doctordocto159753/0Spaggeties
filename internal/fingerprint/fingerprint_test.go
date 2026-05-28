package fingerprint

import (
	"encoding/base64"
	"errors"
	"net/http"
	"testing"
)

func TestProductionRejectsInsecureTLS(t *testing.T) {
	cfg := DefaultConfig()
	cfg.TLS.AllowInsecureTLS = true
	if err := cfg.Validate(true); err == nil {
		t.Fatal("expected production insecure TLS rejection")
	}
}

func TestDefaultProfileUsesStdlibTLS(t *testing.T) {
	cfg := DefaultConfig()
	if cfg.TLS.Library != "stdlib" {
		t.Fatalf("expected stdlib TLS, got %q", cfg.TLS.Library)
	}
	tlsCfg, err := TLSClientConfig(cfg, EndpointIdentity{DialAddr: "203.0.113.10:443", TLSServerName: "front.example", HTTPAuthority: "host.example"})
	if err != nil {
		t.Fatal(err)
	}
	if tlsCfg.ServerName != "front.example" {
		t.Fatalf("TLS ServerName overwritten: %q", tlsCfg.ServerName)
	}
}

func TestTLSConfigInjectsStaticECHWithoutChangingAuthority(t *testing.T) {
	cfg := DefaultConfig()
	cfg.ECH.Enabled = true
	cfg.ECH.Static.ECHConfigListBase64 = base64.StdEncoding.EncodeToString([]byte{0, 3, 1, 2, 3})
	tlsCfg, err := TLSClientConfigForCarrier(cfg, EndpointIdentity{DialAddr: "203.0.113.10:443", TLSServerName: "front.example", HTTPAuthority: "host.example"}, "h2_post")
	if err != nil {
		t.Fatal(err)
	}
	if len(tlsCfg.EncryptedClientHelloConfigList) == 0 {
		t.Fatal("expected ECHConfigList in TLS config")
	}
	if tlsCfg.ServerName != "front.example" {
		t.Fatalf("TLS ServerName changed: %q", tlsCfg.ServerName)
	}
	if !PreserveAuthority(EndpointIdentity{DialAddr: "203.0.113.10:443", TLSServerName: "front.example", HTTPAuthority: "host.example"}) {
		t.Fatal("authority separation was not preserved")
	}
}

func TestChromeLikeFailsClearlyWhenUnavailable(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Profile = ProfileChromeLike
	cfg.TLS.Library = "stdlib"
	if err := cfg.Validate(true); !errors.Is(err, ErrUTLSUnavailable) {
		t.Fatalf("expected uTLS unavailable error, got %v", err)
	}
}

func TestALPNValidation(t *testing.T) {
	cfg := DefaultConfig()
	cfg.TLS.ALPN.Values = []string{"http/1.1"}
	if err := ValidateALPN(cfg, "h2_post"); err == nil {
		t.Fatal("expected h2_post to require h2")
	}
	cfg.TLS.ALPN.Values = []string{"h3"}
	if err := cfg.Validate(true); err == nil {
		t.Fatal("expected h3 rejection while QUIC is disabled")
	}
	cfg.TLS.ALPN.Values = []string{"http/1.1"}
	if err := ValidateALPN(cfg, "websocket"); err != nil {
		t.Fatalf("expected HTTP/1.1 websocket ALPN to pass: %v", err)
	}
}

func TestHTTP2SettingsValidation(t *testing.T) {
	cfg := DefaultConfig().HTTP2
	cfg.MaxFrameSize = 1024
	if err := ValidateHTTP2(cfg, "h2_post"); err == nil {
		t.Fatal("expected invalid max frame size rejection")
	}
	if err := ValidateHTTP2(cfg, "websocket"); err != nil {
		t.Fatalf("HTTP/1.1 websocket should not apply HTTP/2 frame settings: %v", err)
	}
}

func TestAuthoritySeparationAndHeaderSafety(t *testing.T) {
	if !PreserveAuthority(EndpointIdentity{DialAddr: "198.51.100.1:443", TLSServerName: "front.example", HTTPAuthority: "api.example"}) {
		t.Fatal("expected dial/SNI/authority separation to be preserved")
	}
	h := http.Header{}
	ApplyProfileHeaders(h, ProfileAPIClient)
	if h.Get("Accept-Language") != "" {
		t.Fatal("api_client must not add browser header clutter")
	}
	if HasSensitiveURLData("https://edge.example/ws?token=secret") {
		return
	}
	t.Fatal("expected token in URL query to be detected")
}

func TestDefaultOutboundHeadersDoNotExposeProductSignature(t *testing.T) {
	for _, profile := range []string{ProfileDefault, ProfileConservative, ProfileCDNLike, ProfileLowNoise, ProfileChromeLike, ProfileAPIClient} {
		cfg := DefaultConfig()
		cfg.Profile = profile
		h := http.Header{}
		ApplyConfiguredHeaders(h, cfg)
		if containsAnyFold(h.Get("User-Agent"), []string{"0spaggeties"}) {
			t.Fatalf("%s exposed product User-Agent %q", profile, h.Get("User-Agent"))
		}
		if profile != ProfileAPIClient && profile != ProfileChromeLike && h.Get("User-Agent") != "" {
			t.Fatalf("%s should omit User-Agent, got %q", profile, h.Get("User-Agent"))
		}
	}
}

func TestProductUserAgentRejectedInProduction(t *testing.T) {
	cfg := DefaultConfig()
	cfg.HTTPHeaders.UserAgent = "0Spaggeties/0.3"
	if err := cfg.Validate(true); err == nil {
		t.Fatal("expected production config to reject product-branded User-Agent")
	}
}

func TestChromeLikeDoesNotEmitProductCompatibleUserAgent(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Profile = ProfileChromeLike
	h := http.Header{}
	ApplyConfiguredHeaders(h, cfg)
	if containsAnyFold(h.Get("User-Agent"), []string{"0spaggeties-compatible", "0spaggeties"}) {
		t.Fatalf("chrome_like emitted product signature: %q", h.Get("User-Agent"))
	}
}

func TestWarningsAndSafeLabels(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Profile = ProfileChromeLike
	cfg.TLS.Library = "utls"
	warnings, err := ValidateWithTraffic(cfg, "bulk", false)
	if err != nil {
		t.Fatal(err)
	}
	if len(warnings) == 0 {
		t.Fatal("expected chrome_like/bulk warning")
	}
	cfg.Strict = true
	if _, err := ValidateWithTraffic(cfg, "bulk", false); err == nil {
		t.Fatal("strict mode should reject warning combinations")
	}
	labels := SafeLabels(map[string]string{"profile": "cdn_like", "target_host": "example.com", "token": "secret"})
	if labels["profile"] != "cdn_like" || len(labels) != 1 {
		t.Fatalf("unsafe labels survived: %#v", labels)
	}
}

func TestDNSAndProbeDefaultsAreSafe(t *testing.T) {
	cfg := DefaultConfig()
	if !DNSSignatureSafe(cfg) {
		t.Fatal("DNS signature defaults should be safe")
	}
	if !ActiveProbeSignatureSafe(cfg) {
		t.Fatal("active probing defaults should be generic")
	}
	if cfg.QUIC.Enabled || !cfg.QUIC.RejectUDP443 {
		t.Fatal("QUIC must be disabled and UDP/443 rejected by default")
	}
	if !cfg.QUIC.Experimental || !cfg.QUIC.RequireExplicitAcknowledgement {
		t.Fatal("QUIC posture must require explicit future experimental acknowledgement")
	}
}

func TestQUICEnablementRequiresAcknowledgementAndStillRejectsProduction(t *testing.T) {
	cfg := DefaultConfig()
	cfg.QUIC.Enabled = true
	if err := cfg.Validate(false); err == nil {
		t.Fatal("expected QUIC enablement to require acknowledgement")
	}
	cfg.QUIC.Acknowledged = true
	if err := cfg.Validate(true); err == nil {
		t.Fatal("production must reject QUIC in P2")
	}
}
