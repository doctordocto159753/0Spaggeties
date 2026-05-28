package ech

import (
	"context"
	"errors"
	"fmt"
	"net"
	"runtime"
	"strings"
	"time"

	"github.com/miekg/dns"
)

type HTTPSRecord struct {
	Domain        string
	ECHConfigList []byte
	TTL           time.Duration
}

type HTTPSResolver interface {
	LookupHTTPS(ctx context.Context, domain string) ([]HTTPSRecord, error)
}

type SystemHTTPSResolver struct {
	Servers            []string
	Timeout            time.Duration
	Resolver           ResolverConfig
	LookupSystemConfig func() ([]string, error)
}

func (r SystemHTTPSResolver) LookupHTTPS(ctx context.Context, domain string) ([]HTTPSRecord, error) {
	servers := r.Servers
	if len(servers) == 0 {
		switch r.Resolver.Mode {
		case "explicit":
			if strings.TrimSpace(r.Resolver.Address) == "" {
				return nil, fmt.Errorf("%w: explicit HTTPS/SVCB resolver address is required", ErrInvalidConfig)
			}
			servers = []string{r.Resolver.Address}
		default:
			lookup := r.LookupSystemConfig
			if lookup == nil {
				lookup = systemDNSServers
			}
			var err error
			servers, err = lookup()
			if err != nil {
				return nil, err
			}
		}
	}
	if len(servers) == 0 {
		return nil, fmt.Errorf("%w: system HTTPS/SVCB resolver unavailable", ErrUnavailable)
	}
	timeout := r.Timeout
	if timeout <= 0 {
		timeout = r.Resolver.Timeout
	}
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	network := strings.TrimSpace(r.Resolver.Network)
	if network == "" {
		network = "udp"
	}
	msg := new(dns.Msg)
	msg.SetQuestion(dns.Fqdn(domain), dns.TypeHTTPS)
	client := &dns.Client{Timeout: timeout, Net: network}
	var lastErr error
	for _, server := range servers {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
		}
		resp, _, err := client.ExchangeContext(ctx, msg, server)
		if err != nil {
			lastErr = err
			continue
		}
		return ParseHTTPSRecords(domain, resp.Answer)
	}
	if lastErr != nil {
		return nil, lastErr
	}
	return nil, fmt.Errorf("%w: no HTTPS/SVCB resolver answered", ErrUnavailable)
}

func systemDNSServers() ([]string, error) {
	if runtime.GOOS == "windows" {
		return nil, fmt.Errorf("%w: system HTTPS/SVCB resolver discovery is not available on this Windows build; configure ech.discovery.resolver.mode=explicit with an endpoint DNS resolver or use ech.discovery.method=static", ErrUnavailable)
	}
	cfg, err := dns.ClientConfigFromFile("/etc/resolv.conf")
	if err != nil {
		return nil, fmt.Errorf("%w: system resolver config unavailable: %v", ErrUnavailable, err)
	}
	servers := make([]string, 0, len(cfg.Servers))
	for _, server := range cfg.Servers {
		servers = append(servers, net.JoinHostPort(server, cfg.Port))
	}
	if len(servers) == 0 {
		return nil, fmt.Errorf("%w: no system resolver servers discovered", ErrUnavailable)
	}
	return servers, nil
}

func ParseHTTPSRecords(domain string, answers []dns.RR) ([]HTTPSRecord, error) {
	records := make([]HTTPSRecord, 0)
	for _, rr := range answers {
		https, ok := rr.(*dns.HTTPS)
		if !ok {
			continue
		}
		record := HTTPSRecord{Domain: strings.TrimSuffix(https.Hdr.Name, "."), TTL: time.Duration(https.Hdr.Ttl) * time.Second}
		for _, value := range https.Value {
			echValue, ok := value.(*dns.SVCBECHConfig)
			if !ok {
				continue
			}
			if len(echValue.ECH) == 0 {
				return nil, fmt.Errorf("%w: empty HTTPS/SVCB ech parameter", ErrInvalidConfig)
			}
			record.ECHConfigList = append([]byte(nil), echValue.ECH...)
		}
		records = append(records, record)
	}
	if len(records) == 0 {
		return nil, nil
	}
	return records, nil
}

func DiscoverConfigList(ctx context.Context, cfg Config, domain string, resolver HTTPSResolver, cache *Cache) ([]byte, string, error) {
	cfg.ApplyDefaults()
	if err := cfg.Validate(); err != nil {
		return nil, "", err
	}
	if !cfg.Enabled {
		return nil, "disabled", nil
	}
	if HasStaticConfig(cfg) {
		if !cfg.Discovery.AllowStaticConfig {
			return nil, "", fmt.Errorf("%w: static ECH config is disabled by policy", ErrInvalidConfig)
		}
		raw, err := DecodeStaticConfig(cfg)
		if err != nil {
			return nil, "", err
		}
		return raw, "static ECH config used", nil
	}
	if cfg.Discovery.Method == "disabled" || cfg.Mode == "provider_supported" {
		return nil, "DNS HTTPS/SVCB discovery disabled", nil
	}
	if strings.TrimSpace(domain) == "" {
		return nil, "", fmt.Errorf("%w: endpoint domain is required", ErrInvalidConfig)
	}
	now := time.Now()
	if value, reason, ok := cache.Get(domain, now); ok {
		return value, reason, nil
	}
	if resolver == nil {
		resolver = SystemHTTPSResolver{Timeout: cfg.Discovery.Timeout, Resolver: cfg.Discovery.Resolver}
	}
	lookupCtx, cancel := context.WithTimeout(ctx, cfg.Discovery.Timeout)
	defer cancel()
	records, err := resolver.LookupHTTPS(lookupCtx, domain)
	if err != nil {
		if errors.Is(err, ErrUnavailable) {
			return nil, "HTTPS/SVCB resolver unavailable", nil
		}
		return nil, "", fmt.Errorf("ech HTTPS/SVCB lookup: %w", err)
	}
	for _, record := range records {
		if len(record.ECHConfigList) == 0 {
			continue
		}
		ttl := record.TTL
		if ttl <= 0 || ttl > cfg.CacheTTL {
			ttl = cfg.CacheTTL
		}
		cache.Put(domain, record.ECHConfigList, "DNS HTTPS/SVCB ech parameter found", ttl, now)
		return append([]byte(nil), record.ECHConfigList...), "DNS HTTPS/SVCB ech parameter found", nil
	}
	return nil, "HTTPS/SVCB exists but no ech parameter", nil
}
