// Package xray builds the Xray-core JSON used by the reality_server
// profile. The package contains no network I/O — it produces a []byte that
// is fed to the embedded core in the runtime layer.
//
// The builder is intentionally narrow: it accepts only the explicit fields
// the operator configured. No scanner, no tester, no CIDR probing, no
// hidden endpoint substitution. Tests assert that the generated JSON
// contains no such fields.
package xray

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// ErrConfig is the public sentinel for any failure encountered while
// building a REALITY JSON configuration. The error always wraps a more
// specific cause but callers should branch on this sentinel, not on the
// wrapped text.
var ErrConfig = errors.New("xray: invalid configuration")

// ErrStartup is the public sentinel for any failure encountered while
// starting the embedded Xray instance. It is also the value returned by
// engine_noxray.go's stub so production code can detect a misconfigured
// diagnostic build without parsing strings.
var ErrStartup = errors.New("xray: engine start failed")

// RealityOptions captures the explicit identity the operator configured.
// Each field is required; the validator at the config layer rejects empty
// values. UUID/PublicKey/ShortID are taken from environment variables and
// reach this builder as cleartext only for the duration of the call.
type RealityOptions struct {
	Server      string
	Port        int
	UUID        string
	PublicKey   string
	ShortID     string
	SNI         string
	Flow        string
	Fingerprint string
	Network     string
	Security    string
	Encryption  string
	// StubInboundPort is the loopback SOCKS inbound port embedded into the
	// generated JSON. Falafel's runtime dialer allocates an ephemeral port
	// via net.Listen("tcp", "127.0.0.1:0") so multiple engines never collide.
	// Standalone exported client.json from share tooling uses the historical
	// placeholder 38447 for operator-facing stability.
	StubInboundPort int
}

// RealityEndpoint is one entry in a balancer config.
type RealityEndpoint struct {
	Name   string
	Server string
	Port   int
}

// BuildRealityClientConfig produces the single-endpoint Xray JSON.
//
// The returned bytes are a complete Xray instance configuration with one
// VLESS+REALITY outbound. The caller is responsible for handing the bytes
// to the embedded core; this function never opens a socket.
func BuildRealityClientConfig(opts RealityOptions) ([]byte, error) {
	if err := opts.validate(); err != nil {
		return nil, err
	}
	conf := baseConfig(opts)
	conf["outbounds"] = []map[string]any{
		buildOutbound("reality-out", opts.Server, opts.Port, opts),
	}
	return json.Marshal(conf)
}

// BuildRealityBalancerConfig builds an Xray config that uses Xray's own
// balancer to spread traffic across the provided endpoints. Falafel never
// implements a Go-side balancer for REALITY; the routing decision is
// delegated to Xray.
func BuildRealityBalancerConfig(opts RealityOptions, endpoints []RealityEndpoint) ([]byte, error) {
	if err := opts.validate(); err != nil {
		return nil, err
	}
	if len(endpoints) == 0 {
		return nil, fmt.Errorf("%w: xray balancer requires at least one endpoint", ErrConfig)
	}
	conf := baseConfig(opts)
	tags := make([]string, 0, len(endpoints))
	outbounds := make([]map[string]any, 0, len(endpoints))
	seen := make(map[string]struct{}, len(endpoints))
	for i, ep := range endpoints {
		tag := fmt.Sprintf("reality-out-%s", normalizeTag(ep.Name))
		if _, dup := seen[tag]; dup {
			return nil, fmt.Errorf("%w: xray balancer endpoint tag %q (index %d) is duplicated", ErrConfig, tag, i)
		}
		seen[tag] = struct{}{}
		tags = append(tags, tag)
		outbounds = append(outbounds, buildOutbound(tag, ep.Server, ep.Port, opts))
	}
	conf["outbounds"] = outbounds
	conf["routing"] = map[string]any{
		"domainStrategy": "AsIs",
		"balancers": []map[string]any{
			{
				"tag":      "reality-balancer",
				"selector": tags,
			},
		},
		"rules": []map[string]any{
			{
				"type":        "field",
				"network":     "tcp,udp",
				"balancerTag": "reality-balancer",
			},
		},
	}
	return json.Marshal(conf)
}

func (o RealityOptions) validate() error {
	switch {
	case strings.TrimSpace(o.Server) == "":
		return fmt.Errorf("%w: Server is required", ErrConfig)
	case o.Port < 1 || o.Port > 65535:
		return fmt.Errorf("%w: Port must be between 1 and 65535", ErrConfig)
	case strings.TrimSpace(o.UUID) == "":
		return fmt.Errorf("%w: UUID is required", ErrConfig)
	case strings.TrimSpace(o.PublicKey) == "":
		return fmt.Errorf("%w: PublicKey is required", ErrConfig)
	case strings.TrimSpace(o.SNI) == "":
		return fmt.Errorf("%w: SNI is required", ErrConfig)
	case o.StubInboundPort < 1 || o.StubInboundPort > 65535:
		return fmt.Errorf("%w: StubInboundPort must be between 1 and 65535", ErrConfig)
	}
	return nil
}

func baseConfig(opts RealityOptions) map[string]any {
	return map[string]any{
		"log": map[string]any{
			"loglevel": "error",
		},
		// Lightweight local stub so embedded xray-core accepts the JSON in
		// laptops-only client mode. Listening on loopback avoids remote
		// exposure; Falafel does not route Falafel traffic through this SOCKS
		// port — it exists only because some Xray releases reject zero-inbound
		// minimal configs during StartInstance parsing.
		"inbounds": []map[string]any{
			{
				"tag":      "embedded-stub-in",
				"listen":   "127.0.0.1",
				"port":     opts.StubInboundPort,
				"protocol": "socks",
				"settings": map[string]any{
					"auth": "noauth",
					"udp":  false,
				},
				"sniffing": map[string]any{
					"enabled": false,
				},
			},
		},
	}
}

// decodeRealityPubKeyFlexible accepts common operator-facing REALITY keys
// (standard or URL-safe base64, with or without padding). When parsing
// succeeds, the key must decode to exactly 32 bytes — Xray expects that.
func decodeRealityPubKeyFlexible(raw string) ([]byte, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil, false
	}
	for _, enc := range []*base64.Encoding{
		base64.StdEncoding,
		base64.URLEncoding,
		base64.RawStdEncoding,
		base64.RawURLEncoding,
	} {
		b, err := enc.DecodeString(s)
		if err == nil && len(b) == 32 {
			return b, true
		}
	}
	return nil, false
}

// coerceRealityPublicKeyForXray emits a value xray infra/conf parses with
// base64.RawURLEncoding. Non-decodable placeholders pass through untouched.
func coerceRealityPublicKeyForXray(raw string) string {
	if b, ok := decodeRealityPubKeyFlexible(raw); ok {
		return base64.RawURLEncoding.EncodeToString(b)
	}
	return raw
}

func buildOutbound(tag, server string, port int, opts RealityOptions) map[string]any {
	user := map[string]any{
		"id":         opts.UUID,
		"encryption": opts.Encryption,
	}
	if opts.Flow != "" {
		user["flow"] = opts.Flow
	}
	return map[string]any{
		"tag":      tag,
		"protocol": "vless",
		"settings": map[string]any{
			"vnext": []map[string]any{
				{
					"address": server,
					"port":    port,
					"users":   []map[string]any{user},
				},
			},
		},
		"streamSettings": map[string]any{
			"network":  opts.Network,
			"security": opts.Security,
			// Client-side REALITY uses publicKey (see upstream Xray JSON samples).
			// The legacy alias "password" is not emitted — it diverges from the
			// official schema and breaks interoperability with external clients.
			"realitySettings": map[string]any{
				"serverName":  opts.SNI,
				"fingerprint": opts.Fingerprint,
				"publicKey":   coerceRealityPublicKeyForXray(opts.PublicKey),
				"shortId":     opts.ShortID,
			},
		},
	}
}

func normalizeTag(name string) string {
	s := strings.ToLower(strings.TrimSpace(name))
	out := make([]rune, 0, len(s))
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			out = append(out, r)
		default:
			out = append(out, '-')
		}
	}
	if len(out) == 0 {
		return "endpoint"
	}
	return string(out)
}
