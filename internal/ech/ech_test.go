package ech

import (
	"context"
	"crypto/tls"
	"encoding/base64"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/miekg/dns"
)

func TestECHDisabledByDefault(t *testing.T) {
	cfg := DefaultConfig()
	if cfg.Enabled {
		t.Fatal("ECH must be disabled by default")
	}
}

func TestRequireFailsWhenUnsupported(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Enabled = true
	cfg.Require = true
	cfg.FallbackWithoutECH = false
	_, err := CheckDomain(context.Background(), cfg, "example.com", DiagnosticOptions{
		DNS:      fakeECHDNS(false),
		Provider: fakeECHProvider(false),
	})
	if err == nil {
		t.Fatal("expected require=true to fail when ECH unsupported")
	}
}

func TestFallbackWarnsWhenUnsupported(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Enabled = true
	res, err := CheckDomain(context.Background(), cfg, "example.com", DiagnosticOptions{
		DNS:      fakeECHDNS(false),
		Provider: fakeECHProvider(false),
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Warnings) == 0 || EffectivePosture(cfg, res.Supported) != "fallback_without_ech" {
		t.Fatalf("expected fallback warning, got %#v", res)
	}
}

func TestDocsMentionProviderControlPanelAndNoUniversalECH(t *testing.T) {
	read := func(path string) string {
		t.Helper()
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return strings.ToLower(string(data))
	}
	for _, path := range []string{"../../README.md", "../../README.fa.md"} {
		body := read(path)
		if !strings.Contains(body, "provider") && !strings.Contains(body, "کنترل پنل") {
			t.Fatalf("%s does not mention provider/CDN/domain control panel requirement", path)
		}
		if strings.Contains(body, "universal ech") || strings.Contains(body, "ech guarantees") {
			t.Fatalf("%s appears to claim universal ECH support", path)
		}
	}
}

func TestParseHTTPSRecordWithECHParam(t *testing.T) {
	rr := &dns.HTTPS{
		SVCB: dns.SVCB{
			Hdr: dns.RR_Header{Name: "edge.example.", Rrtype: dns.TypeHTTPS, Class: dns.ClassINET, Ttl: 60},
			Value: []dns.SVCBKeyValue{
				&dns.SVCBECHConfig{ECH: []byte{0, 3, 1, 2, 3}},
			},
		},
	}
	records, err := ParseHTTPSRecords("edge.example", []dns.RR{rr})
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 1 || string(records[0].ECHConfigList) != string([]byte{0, 3, 1, 2, 3}) {
		t.Fatalf("ECH param not parsed: %#v", records)
	}
}

func TestDiscoverNoRecordAndRecordWithoutECHUnsupported(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Enabled = true
	resolver := &FakeHTTPSResolver{}
	got, reason, err := DiscoverConfigList(context.Background(), cfg, "edge.example", resolver, NewCache())
	if err != nil {
		t.Fatal(err)
	}
	if got != nil || !strings.Contains(reason, "no ech") {
		t.Fatalf("expected unsupported without ECH param, got len=%d reason=%q", len(got), reason)
	}
}

func TestMalformedStaticECHRejected(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Enabled = true
	cfg.Static.ECHConfigListBase64 = "not base64"
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected malformed static ECH rejection")
	}
}

func TestEndpointScopeEnforced(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Enabled = true
	cfg.Discovery.ResolverScope = "target"
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected non-endpoint ECH discovery scope to be rejected")
	}
}

func TestStaticECHConfigTakesPrecedenceAndCacheWorks(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Enabled = true
	raw := []byte{0, 3, 1, 2, 3}
	cfg.Static.ECHConfigListBase64 = base64.StdEncoding.EncodeToString(raw)
	resolver := &FakeHTTPSResolver{Records: []HTTPSRecord{{Domain: "edge.example", ECHConfigList: []byte{9}, TTL: time.Minute}}}
	got, reason, err := DiscoverConfigList(context.Background(), cfg, "edge.example", resolver, NewCache())
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(raw) || !strings.Contains(reason, "static") || len(resolver.Queries) != 0 {
		t.Fatalf("static config did not take precedence: got=%v reason=%q queries=%v", got, reason, resolver.Queries)
	}
}

func TestStaticECHConfigCanBeExplicitlyDisabled(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Enabled = true
	cfg.Discovery.AllowStaticConfig = false
	cfg.Static.ECHConfigListBase64 = base64.StdEncoding.EncodeToString([]byte{0, 3, 1, 2, 3})
	_, _, err := DiscoverConfigList(context.Background(), cfg, "edge.example", nil, NewCache())
	if err == nil || !strings.Contains(err.Error(), "static ECH config is disabled") {
		t.Fatalf("expected static config disabled error, got %v", err)
	}
}

func TestSystemHTTPSResolverExplicitConfigValidation(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Enabled = true
	cfg.Discovery.Resolver.Mode = "explicit"
	cfg.Discovery.Resolver.Address = ""
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected explicit resolver without address to fail")
	}
	cfg.Discovery.Resolver.Address = "127.0.0.1:53"
	if err := cfg.Validate(); err != nil {
		t.Fatalf("expected explicit resolver config to validate: %v", err)
	}
}

func TestSystemHTTPSResolverUnavailableDiagnostic(t *testing.T) {
	resolver := SystemHTTPSResolver{
		LookupSystemConfig: func() ([]string, error) {
			return nil, ErrUnavailable
		},
	}
	_, err := resolver.LookupHTTPS(context.Background(), "edge.example")
	if !strings.Contains(err.Error(), "unavailable") {
		t.Fatalf("expected unavailable diagnostic, got %v", err)
	}
}

func TestDNSDiscoveryCache(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Enabled = true
	cache := NewCache()
	resolver := &FakeHTTPSResolver{Records: []HTTPSRecord{{Domain: "edge.example", ECHConfigList: []byte{1, 2, 3}, TTL: time.Minute}}}
	if _, _, err := DiscoverConfigList(context.Background(), cfg, "edge.example", resolver, cache); err != nil {
		t.Fatal(err)
	}
	resolver.Records = nil
	got, _, err := DiscoverConfigList(context.Background(), cfg, "edge.example", resolver, cache)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string([]byte{1, 2, 3}) || len(resolver.Queries) != 1 {
		t.Fatalf("cache was not used: got=%v queries=%v", got, resolver.Queries)
	}
}

func TestApplyToTLSConfigInjectsECHAndRequiresTLS13(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Enabled = true
	cfg.Static.ECHConfigListBase64 = base64.StdEncoding.EncodeToString([]byte{0, 3, 1, 2, 3})
	tlsCfg := &tls.Config{MinVersion: tls.VersionTLS12, ServerName: "edge.example"}
	result, err := ApplyToTLSConfig(context.Background(), tlsCfg, cfg, "edge.example", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !result.Applied || len(tlsCfg.EncryptedClientHelloConfigList) == 0 || tlsCfg.MinVersion != tls.VersionTLS13 {
		t.Fatalf("ECH not applied correctly: result=%#v tls=%#v", result, tlsCfg)
	}
}

func TestRequireAndFallbackPolicy(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Enabled = true
	cfg.Require = true
	cfg.FallbackWithoutECH = false
	_, err := ApplyToTLSConfig(context.Background(), &tls.Config{}, cfg, "edge.example", &FakeHTTPSResolver{}, NewCache())
	if err == nil {
		t.Fatal("expected require=true to fail without ECHConfigList")
	}
	cfg.Require = false
	cfg.FallbackWithoutECH = true
	result, err := ApplyToTLSConfig(context.Background(), &tls.Config{}, cfg, "edge.example", &FakeHTTPSResolver{}, NewCache())
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Warnings) == 0 {
		t.Fatal("expected fallback warning")
	}
}

type fakeECHDNS bool

func (f fakeECHDNS) HasHTTPSRecord(context.Context, string) (bool, error) { return bool(f), nil }

type fakeECHProvider bool

func (f fakeECHProvider) SupportsECH(context.Context, string) (bool, error) { return bool(f), nil }
