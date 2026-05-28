package policy

import (
	"context"
	"fmt"
	"net"
	"strings"
)

type Target struct {
	Host    string
	Port    int
	Profile string
	Purpose string
}

type Config struct {
	AllowPorts          []int
	AllowDomains        []string
	AllowDomainSuffixes []string
	AllowCIDRs          []string

	DenyPrivateRanges bool
	DenyLoopback      bool
	DenyLinkLocal     bool
	DenyMulticast     bool

	ResolveDomains bool
}

type TargetPolicy interface {
	Check(ctx context.Context, target Target) error
}

type Engine struct {
	cfg          Config
	allowPorts   map[int]struct{}
	allowDomains map[string]struct{}
	suffixes     []string
	cidrs        []*net.IPNet
	resolver     *net.Resolver
}

func New(cfg Config) (*Engine, error) {
	if len(cfg.AllowPorts) == 0 {
		return nil, fmt.Errorf("policy allow_ports is required")
	}
	ports := make(map[int]struct{}, len(cfg.AllowPorts))
	for _, p := range cfg.AllowPorts {
		if p < 1 || p > 65535 {
			return nil, fmt.Errorf("invalid allow port %d", p)
		}
		ports[p] = struct{}{}
	}
	domains := make(map[string]struct{}, len(cfg.AllowDomains))
	for _, d := range cfg.AllowDomains {
		trimmed := strings.ToLower(strings.TrimSpace(d))
		if trimmed != "" {
			domains[trimmed] = struct{}{}
		}
	}
	suffixes := make([]string, 0, len(cfg.AllowDomainSuffixes))
	for _, s := range cfg.AllowDomainSuffixes {
		trimmed := strings.ToLower(strings.TrimSpace(s))
		if trimmed != "" {
			suffixes = append(suffixes, trimmed)
		}
	}
	cidrs := make([]*net.IPNet, 0, len(cfg.AllowCIDRs))
	for _, c := range cfg.AllowCIDRs {
		trimmed := strings.TrimSpace(c)
		if trimmed == "" {
			continue
		}
		_, block, err := net.ParseCIDR(trimmed)
		if err != nil {
			return nil, fmt.Errorf("invalid allow cidr %q: %w", c, err)
		}
		cidrs = append(cidrs, block)
	}
	return &Engine{
		cfg:          cfg,
		allowPorts:   ports,
		allowDomains: domains,
		suffixes:     suffixes,
		cidrs:        cidrs,
		resolver:     net.DefaultResolver,
	}, nil
}

func (e *Engine) Check(ctx context.Context, target Target) error {
	if strings.TrimSpace(target.Host) == "" || target.Port < 1 || target.Port > 65535 {
		return ErrTargetMalformed
	}
	if _, ok := e.allowPorts[target.Port]; !ok {
		return ErrPortDenied
	}
	host := strings.TrimSpace(target.Host)
	if ip := net.ParseIP(host); ip != nil {
		return e.checkIP(ip)
	}
	if err := e.checkDomain(host); err != nil {
		return err
	}
	if e.cfg.ResolveDomains {
		ips, err := e.resolver.LookupIP(ctx, "ip", host)
		if err != nil {
			return ErrResolutionPolicyFail
		}
		for _, ip := range ips {
			if err := e.checkIP(ip); err != nil {
				return err
			}
		}
	}
	return nil
}

func (e *Engine) checkDomain(host string) error {
	lower := strings.ToLower(host)
	if len(e.allowDomains) == 0 && len(e.suffixes) == 0 {
		return nil
	}
	if _, ok := e.allowDomains[lower]; ok {
		return nil
	}
	for _, suffix := range e.suffixes {
		if lower == suffix || strings.HasSuffix(lower, "."+suffix) {
			return nil
		}
	}
	return ErrDomainDenied
}

func (e *Engine) checkIP(ip net.IP) error {
	if e.cfg.DenyLoopback && ip.IsLoopback() {
		return ErrLoopbackDenied
	}
	if e.cfg.DenyPrivateRanges && ip.IsPrivate() {
		return ErrPrivateRangeDenied
	}
	if e.cfg.DenyMulticast && ip.IsMulticast() {
		return ErrMulticastDenied
	}
	if e.cfg.DenyLinkLocal && (ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast()) {
		return ErrLinkLocalDenied
	}
	if len(e.cidrs) == 0 {
		return nil
	}
	for _, cidr := range e.cidrs {
		if cidr.Contains(ip) {
			return nil
		}
	}
	return ErrCIDRDenied
}
