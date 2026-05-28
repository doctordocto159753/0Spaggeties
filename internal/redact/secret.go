package redact

import (
	"crypto/sha256"
	"encoding/hex"
	"net/url"
	"strings"
)

func Secret(_ string) string { return "[REDACTED]" }

func Token(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	if len(s) <= 12 {
		return "tok:" + shortHash(s)
	}
	return s[:6] + "..." + s[len(s)-4:]
}

func ScriptID(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	if len(s) <= 8 {
		return "****"
	}
	return s[:4] + "..." + s[len(s)-4:]
}

func TargetHost(host string) string {
	host = strings.TrimSpace(host)
	if host == "" {
		return ""
	}
	return "h:" + shortHash(strings.ToLower(host))
}

func EndpointURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "invalid-url"
	}
	if u.Scheme == "" || u.Host == "" {
		return "invalid-url"
	}
	return u.Scheme + "://" + u.Host + "/..."
}

func KeyID(kid string) string {
	kid = strings.TrimSpace(kid)
	if kid == "" {
		return ""
	}
	if len(kid) <= 6 {
		return kid
	}
	return kid[:3] + "..." + kid[len(kid)-2:]
}

func shortHash(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:6])
}
