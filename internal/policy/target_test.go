package policy_test

import (
	"context"
	"errors"
	"testing"

	"falafel/internal/policy"
)

func newPolicy(t *testing.T) *policy.Engine {
	t.Helper()
	p, err := policy.New(policy.Config{
		AllowPorts:          []int{80, 443, 5222},
		AllowDomainSuffixes: []string{"telegram.org", "example.com"},
		AllowCIDRs:          []string{"149.154.160.0/20"},
		DenyPrivateRanges:   true,
		DenyLoopback:        true,
		DenyLinkLocal:       true,
		DenyMulticast:       true,
		ResolveDomains:      false,
	})
	if err != nil {
		t.Fatalf("new policy: %v", err)
	}
	return p
}

func TestPolicyAllowedPortAndDomain(t *testing.T) {
	p := newPolicy(t)
	if err := p.Check(context.Background(), policy.Target{Host: "api.telegram.org", Port: 443}); err != nil {
		t.Fatalf("expected allow, got %v", err)
	}
}

func TestPolicyDeniedPort(t *testing.T) {
	p := newPolicy(t)
	err := p.Check(context.Background(), policy.Target{Host: "api.telegram.org", Port: 25})
	if !errors.Is(err, policy.ErrPortDenied) {
		t.Fatalf("expected ErrPortDenied, got %v", err)
	}
}

func TestPolicyPrivateDenied(t *testing.T) {
	p := newPolicy(t)
	err := p.Check(context.Background(), policy.Target{Host: "10.0.0.1", Port: 443})
	if !errors.Is(err, policy.ErrPrivateRangeDenied) {
		t.Fatalf("expected private deny, got %v", err)
	}
}

func TestPolicyLoopbackDenied(t *testing.T) {
	p := newPolicy(t)
	err := p.Check(context.Background(), policy.Target{Host: "127.0.0.1", Port: 443})
	if !errors.Is(err, policy.ErrLoopbackDenied) {
		t.Fatalf("expected loopback deny, got %v", err)
	}
}

func TestPolicyLinkLocalDenied(t *testing.T) {
	p := newPolicy(t)
	err := p.Check(context.Background(), policy.Target{Host: "169.254.1.1", Port: 443})
	if !errors.Is(err, policy.ErrLinkLocalDenied) {
		t.Fatalf("expected link local deny, got %v", err)
	}
}

func TestPolicyMulticastDenied(t *testing.T) {
	p := newPolicy(t)
	err := p.Check(context.Background(), policy.Target{Host: "224.0.0.1", Port: 443})
	if !errors.Is(err, policy.ErrMulticastDenied) {
		t.Fatalf("expected multicast deny, got %v", err)
	}
}

func TestPolicyAllowedCIDR(t *testing.T) {
	p := newPolicy(t)
	if err := p.Check(context.Background(), policy.Target{Host: "149.154.167.50", Port: 443}); err != nil {
		t.Fatalf("expected cidr allow, got %v", err)
	}
}

func TestPolicyDeniedCIDR(t *testing.T) {
	p := newPolicy(t)
	err := p.Check(context.Background(), policy.Target{Host: "8.8.8.8", Port: 443})
	if !errors.Is(err, policy.ErrCIDRDenied) {
		t.Fatalf("expected cidr deny, got %v", err)
	}
}
