package ech

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
)

type TLSResult struct {
	Enabled      bool
	Applied      bool
	Required     bool
	CanFallback  bool
	Reason       string
	Warnings     []string
	ConfigLength int
}

func ApplyToTLSConfig(ctx context.Context, tlsCfg *tls.Config, cfg Config, domain string, resolver HTTPSResolver, cache *Cache) (TLSResult, error) {
	cfg.ApplyDefaults()
	if err := cfg.Validate(); err != nil {
		return TLSResult{}, err
	}
	result := TLSResult{Enabled: cfg.Enabled, Required: cfg.Require, CanFallback: cfg.FallbackWithoutECH}
	if !cfg.Enabled {
		result.Reason = "disabled"
		return result, nil
	}
	configList, reason, err := DiscoverConfigList(ctx, cfg, domain, resolver, cache)
	if err != nil {
		return result, err
	}
	result.Reason = reason
	if len(configList) == 0 {
		if cfg.Require || !cfg.FallbackWithoutECH {
			return result, fmt.Errorf("%w: ECH config unavailable for endpoint", ErrUnavailable)
		}
		result.Warnings = append(result.Warnings, "falling back without ECH; provider/CDN/domain support or DNS HTTPS/SVCB records are missing")
		return result, nil
	}
	tlsCfg.EncryptedClientHelloConfigList = append([]byte(nil), configList...)
	tlsCfg.MinVersion = tls.VersionTLS13
	result.Applied = true
	result.ConfigLength = len(configList)
	return result, nil
}

func ClassifyHandshakeError(err error) string {
	if err == nil {
		return ""
	}
	var rejection *tls.ECHRejectionError
	if errors.As(err, &rejection) {
		if len(rejection.RetryConfigList) > 0 {
			return "ech_config_stale"
		}
		return "ech_rejected"
	}
	if errors.Is(err, ErrUnavailable) {
		return "ech_unavailable"
	}
	if errors.Is(err, ErrInvalidConfig) {
		return "ech_config_invalid"
	}
	return "ech_tls_error"
}
