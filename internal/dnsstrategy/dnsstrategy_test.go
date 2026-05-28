package dnsstrategy

import (
	"context"
	"errors"
	"net/netip"
	"testing"
)

func TestDefaultsDisableLocalTargetDoHDotUDP443AndQUIC(t *testing.T) {
	cfg := DefaultConfig()
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	if cfg.DoH.Enabled || cfg.DoT.Enabled {
		t.Fatal("DoH/DoT must be disabled by default")
	}
	network := DefaultNetworkPolicy()
	if !network.RejectsUDP443() {
		t.Fatal("UDP/443 must be rejected by default")
	}
	if !network.QUICDisabled() {
		t.Fatal("QUIC must be disabled/rejected by default")
	}
	if !network.QUIC.Experimental || !network.QUIC.RequireExplicitAcknowledgement {
		t.Fatal("QUIC posture must remain experimental and acknowledgement-gated")
	}
	engine, err := NewEngine(cfg, map[string]Resolver{"endpoint-system": FakeResolver("203.0.113.1")})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := engine.Resolve(context.Background(), Query{Host: "example.com", Scope: ScopeTarget, Source: "client", TargetKind: "user_target"}); !errors.Is(err, ErrLocalTargetResolution) {
		t.Fatalf("expected local target DNS block, got %v", err)
	}
}

func TestProductionRejectsQUICEnablement(t *testing.T) {
	network := DefaultNetworkPolicy()
	network.QUIC.Enabled = true
	if err := network.ValidateProduction(true); err == nil {
		t.Fatal("production must reject QUIC enablement")
	}
}

func TestAliasAppliesOnlyScopedDiagnostics(t *testing.T) {
	cfg := DefaultConfig()
	if got := cfg.Alias("googleapis.cn", ScopeDiagnostics); got != "googleapis.com" {
		t.Fatalf("diagnostic alias failed: %q", got)
	}
	if got := cfg.Alias("googleapis.cn", ScopeTarget); got != "googleapis.cn" {
		t.Fatalf("target alias must not rewrite by default: %q", got)
	}
}

func TestHostPinEndpointScopeAndInvalidPin(t *testing.T) {
	cfg := DefaultConfig()
	addrs, pinned, err := cfg.Pin("one.one.one.one", ScopeEndpoint)
	if err != nil {
		t.Fatal(err)
	}
	if !pinned || len(addrs) == 0 || addrs[0] != netip.MustParseAddr("1.1.1.1") {
		t.Fatalf("pin failed: pinned=%v addrs=%v", pinned, addrs)
	}
	cfg.Hosts.Pins = []HostPin{{Host: "bad.example", IPs: []string{"not-an-ip"}, Scopes: []string{"endpoint"}}}
	if err := cfg.Validate(); err == nil {
		t.Fatal("invalid pin IP must be rejected")
	}
}

func TestExpectIPsAndSkipFallback(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Hosts.Pins = []HostPin{}
	cfg.Servers = []ServerConfig{
		{Tag: "bad", Address: "fake", Scope: "endpoint", Enabled: true},
		{Tag: "fallback", Address: "fake", Scope: "endpoint", Enabled: true},
	}
	cfg.Rules = []RuleConfig{{Name: "domestic", Domains: []string{"domain:alidns.com"}, Resolver: "bad", AppliesTo: []string{"endpoint"}, ExpectIPs: []string{"geoip:cn"}, SkipFallback: true}}
	engine, err := NewEngine(cfg, map[string]Resolver{"bad": FakeResolver("8.8.8.8"), "fallback": FakeResolver("223.5.5.5")})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := engine.Resolve(context.Background(), Query{Host: "dns.alidns.com", Scope: ScopeEndpoint}); !errors.Is(err, ErrExpectIPMismatch) {
		t.Fatalf("skipFallback should preserve expectIPs failure, got %v", err)
	}
	cfg.Rules[0].SkipFallback = false
	engine, err = NewEngine(cfg, map[string]Resolver{"bad": FakeResolver("8.8.8.8"), "fallback": FakeResolver("223.5.5.5")})
	if err != nil {
		t.Fatal(err)
	}
	res, err := engine.Resolve(context.Background(), Query{Host: "dns.alidns.com", Scope: ScopeEndpoint})
	if err != nil {
		t.Fatal(err)
	}
	if res.ResolverTag != "fallback" {
		t.Fatalf("fallback not used: %#v", res)
	}
}

func TestDomainStrategiesPreserveProfileControl(t *testing.T) {
	cfg := DefaultConfig()
	if cfg.DomainStrategy(ScopeTarget, "cdn_finalizer") != StrategyRemoteTarget {
		t.Fatal("target must default to RemoteTarget")
	}
	if cfg.DomainStrategy(ScopeEndpoint, "cdn_finalizer") != StrategyEndpointUseIP {
		t.Fatal("endpoint should use endpoint strategy")
	}
	if cfg.DomainStrategy(ScopeEndpoint, "mhr_bridge") != StrategyProfileControlled {
		t.Fatal("mhr must remain profile controlled")
	}
	if cfg.DomainStrategy(ScopeTarget, "reality_server") != StrategyProfileControlled {
		t.Fatal("Reality must remain profile controlled")
	}
}

func TestPostResolveRejectsPrivate(t *testing.T) {
	err := (PostResolvePolicy{DenyPrivate: true}).Check([]netip.Addr{netip.MustParseAddr("10.0.0.1")})
	if !errors.Is(err, ErrPrivateAddress) {
		t.Fatalf("expected private reject, got %v", err)
	}
}

func TestDoHRequiresAcknowledgementInSecureMode(t *testing.T) {
	cfg := DefaultConfig()
	cfg.DoH.Enabled = true
	cfg.SecureMode = true
	if err := cfg.Validate(); err == nil {
		t.Fatal("DoH in secure mode must require acknowledgement")
	}
	cfg.DoHDotAcknowledged = true
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestSafeLabelsRemoveRawTargets(t *testing.T) {
	labels := SafeLabels(map[string]string{"scope": "endpoint", "target_domain": "example.com", "client_ip": "127.0.0.1"})
	if _, ok := labels["target_domain"]; ok {
		t.Fatal("target domain label survived")
	}
	if _, ok := labels["client_ip"]; ok {
		t.Fatal("client ip label survived")
	}
	if labels["scope"] != "endpoint" {
		t.Fatal("safe label lost")
	}
}
