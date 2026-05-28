package fingerprint

import (
	"context"
	"crypto/tls"
	"fmt"

	"falafel/internal/ech"
)

type EndpointIdentity struct {
	DialAddr      string
	TLSServerName string
	HTTPAuthority string
}

func TLSClientConfig(cfg Config, endpoint EndpointIdentity) (*tls.Config, error) {
	return TLSClientConfigForCarrier(cfg, endpoint, "h2_post")
}

func TLSClientConfigForCarrier(cfg Config, endpoint EndpointIdentity, carrier string) (*tls.Config, error) {
	cfg.ApplyDefaults()
	if cfg.TLS.AllowInsecureTLS {
		return nil, fmt.Errorf("%w: allow_insecure_tls is forbidden in production", ErrInvalidConfig)
	}
	if cfg.Profile == ProfileChromeLike && cfg.TLS.Library != "utls" {
		return nil, ErrUTLSUnavailable
	}
	if err := ValidateALPN(cfg, carrier); err != nil {
		return nil, err
	}
	tlsCfg := &tls.Config{
		MinVersion:         tls.VersionTLS12,
		ServerName:         endpoint.TLSServerName,
		InsecureSkipVerify: false,
		NextProtos:         EffectiveALPN(cfg, carrier),
	}
	if _, err := ech.ApplyToTLSConfig(context.Background(), tlsCfg, cfg.ECH, endpoint.TLSServerName, nil, nil); err != nil {
		return nil, err
	}
	return tlsCfg, nil
}

func PreserveAuthority(endpoint EndpointIdentity) bool {
	return endpoint.DialAddr != "" && endpoint.TLSServerName != "" && endpoint.HTTPAuthority != "" && endpoint.TLSServerName != endpoint.HTTPAuthority
}
