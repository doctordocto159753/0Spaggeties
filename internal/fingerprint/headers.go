package fingerprint

import (
	"fmt"
	"net/http"
)

func ApplyProfileHeaders(h http.Header, profile string) {
	cfg := DefaultConfig()
	cfg.Profile = profile
	ApplyConfiguredHeaders(h, cfg)
}

func ApplyConfiguredHeaders(h http.Header, cfg Config) {
	cfg.ApplyDefaults()
	omitUserAgent(h)
	if cfg.HTTPHeaders.UserAgent != "" {
		h.Set("User-Agent", cfg.HTTPHeaders.UserAgent)
	}
	switch cfg.Profile {
	case ProfileAPIClient:
		h.Set("Accept", "application/octet-stream")
	case ProfileChromeLike:
		h.Set("Accept", "*/*")
	}
}

func ValidateOutboundHeaders(cfg Config, production bool) error {
	h := http.Header{}
	ApplyConfiguredHeaders(h, cfg)
	for key, values := range h {
		if containsAnyFold(key, []string{"0spaggeties"}) {
			return fmt.Errorf("%w: outbound fingerprint header name exposes product signature", ErrInvalidConfig)
		}
		for _, value := range values {
			if containsAnyFold(value, []string{"0spaggeties"}) {
				if production {
					return fmt.Errorf("%w: outbound fingerprint header %q exposes product signature", ErrInvalidConfig, key)
				}
				return fmt.Errorf("%w: outbound fingerprint header %q exposes product signature", ErrInvalidConfig, key)
			}
		}
	}
	return nil
}

func omitUserAgent(h http.Header) {
	h["User-Agent"] = nil
}

func HasSensitiveURLData(rawURL string) bool {
	return containsAnyFold(rawURL, []string{"token=", "route=", "target=", "host=", "port="})
}

func HasPlaintextTargetHeaders(h http.Header) bool {
	for key := range h {
		if containsAnyFold(key, []string{"target-host", "target-port", "target_host", "target_port"}) {
			return true
		}
	}
	return false
}
