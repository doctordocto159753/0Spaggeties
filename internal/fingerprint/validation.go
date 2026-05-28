package fingerprint

import (
	"fmt"
	"strings"
)

func (c Config) Validate(production bool) error {
	c.ApplyDefaults()
	if !validProfile(c.Profile) {
		return fmt.Errorf("%w: %s", ErrUnsupportedProfile, c.Profile)
	}
	if production && c.Profile == ProfileCustomDevOnly && !c.DevMode {
		return fmt.Errorf("%w: custom_dev_only is not allowed in production", ErrInvalidConfig)
	}
	if production && c.TLS.AllowInsecureTLS {
		return fmt.Errorf("%w: allow_insecure_tls is forbidden in production", ErrInvalidConfig)
	}
	if production && !c.TLS.VerifyTLS {
		return fmt.Errorf("%w: tls.verify_tls=false is forbidden in production", ErrInvalidConfig)
	}
	if c.Profile == ProfileChromeLike && c.TLS.Library != "utls" {
		return ErrUTLSUnavailable
	}
	if err := ValidateALPN(c, "h2_post"); err != nil {
		return err
	}
	if err := ValidateHTTP2(c.HTTP2, "h2_post"); err != nil {
		return err
	}
	if err := ValidateWebSocket(c); err != nil {
		return err
	}
	if err := ValidateOutboundHeaders(c, production); err != nil {
		return err
	}
	if err := c.ECH.Validate(); err != nil {
		return err
	}
	if c.ECH.Enabled && production && !c.TLS.VerifyTLS {
		return fmt.Errorf("%w: ECH requires TLS verification", ErrInvalidConfig)
	}
	if c.QUIC.Enabled && c.QUIC.RequireExplicitAcknowledgement && !c.QUIC.Acknowledged {
		return fmt.Errorf("%w: QUIC enablement requires explicit experimental acknowledgement", ErrInvalidConfig)
	}
	if production && c.QUIC.Enabled {
		return fmt.Errorf("%w: QUIC is not implemented in P2", ErrInvalidConfig)
	}
	if !c.QUIC.Enabled {
		for _, v := range c.TLS.ALPN.Values {
			if strings.EqualFold(v, "h3") {
				return fmt.Errorf("%w: h3 ALPN requires QUIC, which is disabled in P2", ErrInvalidConfig)
			}
		}
	}
	return nil
}

func ValidateALPN(c Config, carrier string) error {
	values := EffectiveALPN(c, carrier)
	has := func(want string) bool {
		for _, v := range values {
			if v == want {
				return true
			}
		}
		return false
	}
	switch carrier {
	case "h2_post":
		if !has("h2") {
			return fmt.Errorf("%w: h2_post carrier requires h2 ALPN", ErrInvalidConfig)
		}
	case "websocket":
		if !has("http/1.1") && !c.WebSocket.AllowHTTP2RFC8441 {
			return fmt.Errorf("%w: HTTP/1.1 WebSocket requires http/1.1 ALPN", ErrInvalidConfig)
		}
	}
	for _, v := range values {
		if v == "h3" && !c.QUIC.Enabled {
			return fmt.Errorf("%w: h3 ALPN requires QUIC", ErrInvalidConfig)
		}
	}
	return nil
}

func EffectiveALPN(c Config, carrier string) []string {
	if len(c.TLS.ALPN.Values) > 0 {
		out := make([]string, len(c.TLS.ALPN.Values))
		copy(out, c.TLS.ALPN.Values)
		return out
	}
	if carrier == "websocket" {
		return []string{"http/1.1"}
	}
	return []string{"h2", "http/1.1"}
}
