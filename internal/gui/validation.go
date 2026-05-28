package gui

import (
	"fmt"
	"strings"

	"falafel/internal/config"
)

func ValidateConfigModel(cfg *config.AppConfig) ValidationResult {
	if cfg == nil {
		return ValidationResult{OK: false, Errors: []string{"config is required"}}
	}
	validated := *cfg
	_ = validated.ApplyDefaults()
	var out ValidationResult
	if err := validated.Validate(); err != nil {
		out.Errors = append(out.Errors, err.Error())
	}
	if cfg.Base.ListenPort == cfg.Base.ListenPort && cfg.Base.ListenPort > 0 {
		// placeholder to keep structure stable for future dual-listener split
	}
	if strings.EqualFold(strings.TrimSpace(cfg.Base.ListenHost), "0.0.0.0") && !cfg.Base.PublicBindAllowed {
		out.Warnings = append(out.Warnings, Warning{
			Code:     "public_bind_blocked",
			Message:  "public bind requires explicit public_bind_allowed",
			Blocking: true,
		})
	}
	if strings.EqualFold(strings.TrimSpace(cfg.Base.ListenHost), "0.0.0.0") {
		out.Warnings = append(out.Warnings, Warning{
			Code:     "public_bind_warning",
			Message:  "listening on 0.0.0.0 increases exposure",
			Blocking: false,
		})
	}
	httpCfg := cfg.Base.EffectiveHTTPConnect()
	socksCfg := cfg.Base.EffectiveSOCKS5()
	if !httpCfg.Enabled && !socksCfg.Enabled {
		out.Warnings = append(out.Warnings, Warning{Code: "no_listener_enabled", Message: "at least one listener must be enabled", Blocking: true})
	}
	if httpCfg.Enabled && socksCfg.Enabled && httpCfg.Host == socksCfg.Host && httpCfg.Port == socksCfg.Port {
		out.Warnings = append(out.Warnings, Warning{Code: "duplicate_listener_addr", Message: "HTTP CONNECT and SOCKS5 cannot bind the same address", Blocking: true})
	}
	if socksCfg.Enabled && isPublicHost(socksCfg.Host) && !strings.EqualFold(socksCfg.AuthMode, "password") {
		out.Warnings = append(out.Warnings, Warning{Code: "public_socks5_without_auth", Message: "public SOCKS5 requires password authentication", Blocking: true})
	}
	if cfg.Base.ListenPort <= 0 || cfg.Base.ListenPort > 65535 {
		out.Errors = append(out.Errors, fmt.Sprintf("listen_port %d is invalid", cfg.Base.ListenPort))
	}
	if cfg.Profiles.CDNFinalizer.Advanced.Compat.ExposeTargetHeaders {
		out.Warnings = append(out.Warnings, Warning{
			Code:     "cdn_finalizer_target_header_compat",
			Message:  "cdn_finalizer advanced.compat.expose_target_headers leaks plaintext target metadata and should stay disabled in production",
			Blocking: false,
		})
	}
	out.OK = len(out.Errors) == 0 && !hasBlocking(out.Warnings)
	return out
}

func isPublicHost(host string) bool {
	host = strings.TrimSpace(host)
	return host == "0.0.0.0" || host == "::" || host == "[::]"
}

func hasBlocking(warnings []Warning) bool {
	for _, w := range warnings {
		if w.Blocking {
			return true
		}
	}
	return false
}
