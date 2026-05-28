package postchiha

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strings"
	"time"
)

// ErrPolicy is the public sentinel returned by Authorize when a target is
// rejected. The error text is intentionally generic so finalizer
// responses never leak which rule blocked a particular destination.
var ErrPolicy = errors.New("postchiha finalizer policy denied destination")

// Policy describes the destination rules the finalizer enforces before
// opening a connection. The defaults are deliberately conservative:
// private IPs, loopback, link-local and multicast addresses are blocked.
// Operators may extend the rules via AllowedPorts / BlockedNetworks but
// the design preserves the SSRF defaults so a misconfigured operator does
// not accidentally turn the finalizer into an open proxy.
type Policy struct {
	// AllowedPorts is the closed set of TCP ports the finalizer will
	// dial. An empty slice means "no ports allowed" — operators must
	// explicitly opt in.
	AllowedPorts []int
	// BlockPrivateIP rejects RFC 1918, RFC 4193 and similar ranges.
	BlockPrivateIP bool
	// BlockLoopback rejects 127.0.0.0/8 and ::1/128.
	BlockLoopback bool
	// BlockLinkLocal rejects 169.254.0.0/16 and fe80::/10.
	BlockLinkLocal bool
	// BlockMulticast rejects 224.0.0.0/4 and ff00::/8.
	BlockMulticast bool
	// BlockUnspecified rejects 0.0.0.0 and ::.
	BlockUnspecified bool
	// AllowedHosts, when non-empty, restricts destinations to exact
	// hostname matches (case-insensitive). Mixing AllowedHosts with the
	// IP-class blocks is supported: hostname is checked first, then DNS
	// is resolved and every resulting IP is screened.
	AllowedHosts []string
	// MaxSessionDuration caps how long a finalizer session may run.
	// Zero means unbounded.
	MaxSessionDuration time.Duration
}

// DefaultPolicy returns the safe-defaults policy: 80/443 allowed, every
// private/loopback/link-local/multicast/unspecified range blocked, no
// hostname allowlist.
func DefaultPolicy() Policy {
	return Policy{
		AllowedPorts:     []int{80, 443},
		BlockPrivateIP:   true,
		BlockLoopback:    true,
		BlockLinkLocal:   true,
		BlockMulticast:   true,
		BlockUnspecified: true,
	}
}

// Resolver abstracts DNS so tests can inject deterministic IPs without
// network access. The default implementation wraps net.DefaultResolver.
type Resolver interface {
	LookupIP(ctx context.Context, host string) ([]net.IP, error)
}

type netResolver struct{ r *net.Resolver }

func (n *netResolver) LookupIP(ctx context.Context, host string) ([]net.IP, error) {
	if ip := net.ParseIP(host); ip != nil {
		return []net.IP{ip}, nil
	}
	addrs, err := n.r.LookupIPAddr(ctx, host)
	if err != nil {
		return nil, err
	}
	out := make([]net.IP, 0, len(addrs))
	for _, a := range addrs {
		out = append(out, a.IP)
	}
	return out, nil
}

// DefaultResolver returns a Resolver backed by net.DefaultResolver.
func DefaultResolver() Resolver { return &netResolver{r: net.DefaultResolver} }

// Authorize runs the policy against a target. It returns nil when every
// resolved IP passes every active rule; otherwise it returns a wrapped
// ErrPolicy so callers can use errors.Is for type-level branching while
// the underlying reason stays out of the wire response.
//
// The function reads from the resolver so policy decisions track real
// DNS state at request time. It deliberately fails closed: a resolver
// error is treated as a policy failure rather than letting the caller
// guess at the target.
func (p Policy) Authorize(ctx context.Context, resolver Resolver, host string, port int) error {
	if resolver == nil {
		return fmt.Errorf("%w: resolver missing", ErrPolicy)
	}
	if !p.portAllowed(port) {
		return fmt.Errorf("%w: port", ErrPolicy)
	}
	host = strings.TrimSpace(host)
	if host == "" {
		return fmt.Errorf("%w: empty host", ErrPolicy)
	}
	if !p.hostAllowed(host) {
		return fmt.Errorf("%w: host", ErrPolicy)
	}
	ips, err := resolver.LookupIP(ctx, host)
	if err != nil || len(ips) == 0 {
		return fmt.Errorf("%w: dns", ErrPolicy)
	}
	for _, ip := range ips {
		if err := p.checkIP(ip); err != nil {
			return err
		}
	}
	return nil
}

func (p Policy) portAllowed(port int) bool {
	if port < 1 || port > 65535 {
		return false
	}
	for _, allowed := range p.AllowedPorts {
		if allowed == port {
			return true
		}
	}
	return false
}

func (p Policy) hostAllowed(host string) bool {
	if len(p.AllowedHosts) == 0 {
		return true
	}
	lc := strings.ToLower(host)
	for _, h := range p.AllowedHosts {
		if strings.EqualFold(h, lc) {
			return true
		}
	}
	return false
}

func (p Policy) checkIP(ip net.IP) error {
	if ip == nil {
		return fmt.Errorf("%w: invalid ip", ErrPolicy)
	}
	if p.BlockUnspecified && ip.IsUnspecified() {
		return fmt.Errorf("%w: unspecified", ErrPolicy)
	}
	if p.BlockLoopback && ip.IsLoopback() {
		return fmt.Errorf("%w: loopback", ErrPolicy)
	}
	if p.BlockLinkLocal && (ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast()) {
		return fmt.Errorf("%w: link-local", ErrPolicy)
	}
	if p.BlockMulticast && ip.IsMulticast() {
		return fmt.Errorf("%w: multicast", ErrPolicy)
	}
	if p.BlockPrivateIP && isPrivateOrReserved(ip) {
		return fmt.Errorf("%w: private", ErrPolicy)
	}
	return nil
}

// isPrivateOrReserved checks RFC 1918, CGNAT, RFC 4193 (ULA), and a few
// additional "must not leave the LAN" blocks. The list is intentionally
// pragmatic; operators that want stricter rules can compose this policy
// with their own deny-list.
func isPrivateOrReserved(ip net.IP) bool {
	if ip.To4() != nil {
		v4 := ip.To4()
		for _, block := range privateV4 {
			if block.Contains(v4) {
				return true
			}
		}
		return false
	}
	for _, block := range privateV6 {
		if block.Contains(ip) {
			return true
		}
	}
	return false
}

var (
	privateV4 = mustCIDRs([]string{
		"10.0.0.0/8",
		"172.16.0.0/12",
		"192.168.0.0/16",
		"100.64.0.0/10", // CGNAT
		"192.0.0.0/24",  // IETF protocol assignments
		"198.18.0.0/15", // benchmark
		"203.0.113.0/24",
		"192.0.2.0/24",
		"198.51.100.0/24",
	})
	privateV6 = mustCIDRs([]string{
		"fc00::/7",   // unique local
		"fec0::/10",  // historical site-local
		"::ffff:0:0/96",
	})
)

func mustCIDRs(raw []string) []*net.IPNet {
	out := make([]*net.IPNet, 0, len(raw))
	for _, r := range raw {
		_, n, err := net.ParseCIDR(r)
		if err != nil {
			panic(fmt.Sprintf("bad cidr %q: %v", r, err))
		}
		out = append(out, n)
	}
	return out
}
