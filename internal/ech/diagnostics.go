package ech

import (
	"context"
	"fmt"
)

type DNSChecker interface {
	HasHTTPSRecord(ctx context.Context, domain string) (bool, error)
}

type ProviderChecker interface {
	SupportsECH(ctx context.Context, domain string) (bool, error)
}

type DiagnosticResult struct {
	Name        string
	Domain      string
	Profile     string
	Status      string
	Reason      string
	Supported   bool
	Required    bool
	CanFallback bool
	Warnings    []string
}

type DiagnosticOptions struct {
	DNS      DNSChecker
	Provider ProviderChecker
	HTTPS    HTTPSResolver
	Cache    *Cache
	Profile  string
}

func CheckDomain(ctx context.Context, cfg Config, domain string, opts DiagnosticOptions) (DiagnosticResult, error) {
	cfg.ApplyDefaults()
	if err := cfg.Validate(); err != nil {
		return DiagnosticResult{}, err
	}
	res := DiagnosticResult{
		Name:        "ech.check-domain",
		Domain:      domain,
		Profile:     opts.Profile,
		Required:    cfg.Require,
		CanFallback: cfg.FallbackWithoutECH,
	}
	if !cfg.Enabled {
		res.Status = "disabled"
		res.Reason = "ECH is disabled"
		res.Warnings = append(res.Warnings, "ECH is disabled")
		return res, nil
	}
	configList, reason, err := DiscoverConfigList(ctx, cfg, domain, opts.HTTPS, opts.Cache)
	if err != nil {
		res.Status = "error"
		res.Reason = "ECH discovery failed"
		return res, err
	}
	if len(configList) > 0 {
		res.Supported = true
		res.Status = "supported"
		res.Reason = reason
		return res, nil
	}
	res.Reason = reason
	if opts.DNS != nil && cfg.Diagnostics.CheckHTTPSSVCB {
		ok, err := opts.DNS.HasHTTPSRecord(ctx, domain)
		if err != nil {
			return res, fmt.Errorf("ech dns diagnostic: %w", err)
		}
		if !ok {
			res.Warnings = append(res.Warnings, "DNS HTTPS/SVCB ECH config was not detected")
		}
		res.Supported = res.Supported || ok
	}
	if opts.Provider != nil && cfg.Diagnostics.CheckProviderSupport {
		ok, err := opts.Provider.SupportsECH(ctx, domain)
		if err != nil {
			return res, fmt.Errorf("ech provider diagnostic: %w", err)
		}
		if !ok {
			res.Warnings = append(res.Warnings, "provider/CDN/domain does not report ECH support")
		}
		res.Supported = res.Supported || ok
	}
	if cfg.Require && !res.Supported {
		res.Status = "blocked_required_unsupported"
		return res, fmt.Errorf("%w: ECH required but unsupported for %s", ErrInvalidConfig, domain)
	}
	if !res.Supported && cfg.FallbackWithoutECH {
		res.Status = "fallback_without_ech"
		res.Warnings = append(res.Warnings, "falling back without ECH; TLS verification remains required")
	}
	if res.Status == "" {
		res.Status = "unsupported"
	}
	return res, nil
}

func EffectivePosture(cfg Config, supported bool) string {
	cfg.ApplyDefaults()
	if !cfg.Enabled {
		return "disabled"
	}
	if supported {
		return "provider_supported"
	}
	if cfg.Require {
		return "blocked_required_unsupported"
	}
	if cfg.FallbackWithoutECH {
		return "fallback_without_ech"
	}
	return "unsupported"
}
