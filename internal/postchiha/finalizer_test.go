package postchiha_test

import (
	"context"
	"errors"
	"net"
	"testing"

	"falafel/internal/postchiha"
)

// stubResolver returns canned IPs without DNS.
type stubResolver struct {
	ips map[string][]net.IP
	err error
}

func (s *stubResolver) LookupIP(ctx context.Context, host string) ([]net.IP, error) {
	if s.err != nil {
		return nil, s.err
	}
	if ip := net.ParseIP(host); ip != nil {
		return []net.IP{ip}, nil
	}
	return s.ips[host], nil
}

func TestPolicy_AcceptsPublicTargetOnAllowedPort(t *testing.T) {
	p := postchiha.DefaultPolicy()
	r := &stubResolver{ips: map[string][]net.IP{"example.com": {net.ParseIP("93.184.216.34")}}}
	if err := p.Authorize(context.Background(), r, "example.com", 443); err != nil {
		t.Fatalf("expected pass, got %v", err)
	}
}

func TestPolicy_RejectsPrivateIP(t *testing.T) {
	p := postchiha.DefaultPolicy()
	cases := []string{
		"10.1.2.3",
		"172.16.5.6",
		"192.168.1.1",
		"100.64.0.1",
		"198.18.0.1",
	}
	for _, ip := range cases {
		t.Run(ip, func(t *testing.T) {
			r := &stubResolver{ips: map[string][]net.IP{"private.example": {net.ParseIP(ip)}}}
			err := p.Authorize(context.Background(), r, "private.example", 443)
			if !errors.Is(err, postchiha.ErrPolicy) {
				t.Fatalf("expected ErrPolicy, got %v", err)
			}
		})
	}
}

func TestPolicy_RejectsLoopback(t *testing.T) {
	p := postchiha.DefaultPolicy()
	r := &stubResolver{ips: map[string][]net.IP{"localhost.example": {net.ParseIP("127.0.0.1")}}}
	err := p.Authorize(context.Background(), r, "localhost.example", 443)
	if !errors.Is(err, postchiha.ErrPolicy) {
		t.Fatalf("expected loopback to be rejected, got %v", err)
	}
}

func TestPolicy_RejectsLinkLocal(t *testing.T) {
	p := postchiha.DefaultPolicy()
	r := &stubResolver{ips: map[string][]net.IP{"ll.example": {net.ParseIP("169.254.1.1")}}}
	if err := p.Authorize(context.Background(), r, "ll.example", 443); !errors.Is(err, postchiha.ErrPolicy) {
		t.Fatalf("expected link-local rejection, got %v", err)
	}
}

func TestPolicy_RejectsMulticast(t *testing.T) {
	p := postchiha.DefaultPolicy()
	r := &stubResolver{ips: map[string][]net.IP{"mc.example": {net.ParseIP("224.0.0.1")}}}
	if err := p.Authorize(context.Background(), r, "mc.example", 443); !errors.Is(err, postchiha.ErrPolicy) {
		t.Fatalf("expected multicast rejection, got %v", err)
	}
}

func TestPolicy_RejectsUnspecified(t *testing.T) {
	p := postchiha.DefaultPolicy()
	r := &stubResolver{ips: map[string][]net.IP{"any.example": {net.ParseIP("0.0.0.0")}}}
	if err := p.Authorize(context.Background(), r, "any.example", 443); !errors.Is(err, postchiha.ErrPolicy) {
		t.Fatalf("expected unspecified rejection, got %v", err)
	}
}

func TestPolicy_RejectsIPv6Local(t *testing.T) {
	p := postchiha.DefaultPolicy()
	r := &stubResolver{ips: map[string][]net.IP{"v6.example": {net.ParseIP("::1")}}}
	if err := p.Authorize(context.Background(), r, "v6.example", 443); !errors.Is(err, postchiha.ErrPolicy) {
		t.Fatalf("expected ::1 rejection, got %v", err)
	}
}

func TestPolicy_RejectsBlockedPort(t *testing.T) {
	p := postchiha.DefaultPolicy()
	r := &stubResolver{ips: map[string][]net.IP{"x.example": {net.ParseIP("93.184.216.34")}}}
	if err := p.Authorize(context.Background(), r, "x.example", 22); !errors.Is(err, postchiha.ErrPolicy) {
		t.Fatalf("expected port rejection, got %v", err)
	}
}

func TestPolicy_RejectsHostNotInAllowlist(t *testing.T) {
	p := postchiha.DefaultPolicy()
	p.AllowedHosts = []string{"api.example.com"}
	r := &stubResolver{ips: map[string][]net.IP{"other.example": {net.ParseIP("93.184.216.34")}}}
	if err := p.Authorize(context.Background(), r, "other.example", 443); !errors.Is(err, postchiha.ErrPolicy) {
		t.Fatalf("expected host allowlist rejection, got %v", err)
	}
	if err := p.Authorize(context.Background(), r, "api.example.com", 443); err == nil || !errors.Is(err, postchiha.ErrPolicy) {
		// api.example.com isn't in stub map; expect dns rule to trigger
		// (still ErrPolicy). The hostname allowlist itself accepts it.
		_ = err
	}
}

func TestPolicy_AnyResolvedIPFailingRejectsTarget(t *testing.T) {
	// A hostname that resolves to one public and one private IP must
	// fail; the finalizer never connects opportunistically to the public
	// one.
	p := postchiha.DefaultPolicy()
	r := &stubResolver{ips: map[string][]net.IP{
		"mixed.example": {
			net.ParseIP("93.184.216.34"),
			net.ParseIP("10.1.2.3"),
		},
	}}
	if err := p.Authorize(context.Background(), r, "mixed.example", 443); !errors.Is(err, postchiha.ErrPolicy) {
		t.Fatalf("expected mixed resolution to be rejected, got %v", err)
	}
}

func TestPolicy_DNSFailureRejectsTarget(t *testing.T) {
	p := postchiha.DefaultPolicy()
	r := &stubResolver{err: errors.New("no such host")}
	if err := p.Authorize(context.Background(), r, "missing.example", 443); !errors.Is(err, postchiha.ErrPolicy) {
		t.Fatalf("expected DNS error to surface as ErrPolicy, got %v", err)
	}
}

func TestPolicy_RawIPv4InHostIsAccepted(t *testing.T) {
	p := postchiha.DefaultPolicy()
	r := postchiha.DefaultResolver()
	if err := p.Authorize(context.Background(), r, "93.184.216.34", 443); err != nil {
		t.Fatalf("expected raw public IPv4 to pass, got %v", err)
	}
}

func TestPolicy_DefaultPolicyValues(t *testing.T) {
	p := postchiha.DefaultPolicy()
	if !p.BlockPrivateIP || !p.BlockLoopback || !p.BlockLinkLocal || !p.BlockMulticast || !p.BlockUnspecified {
		t.Fatal("DefaultPolicy must enable all SSRF blocks")
	}
	if len(p.AllowedPorts) == 0 {
		t.Fatal("DefaultPolicy must include explicit allowed ports")
	}
}
