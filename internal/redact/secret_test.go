package redact_test

import (
	"strings"
	"testing"

	"falafel/internal/redact"
)

func TestSecretRedacted(t *testing.T) {
	if got := redact.Secret("super-secret"); got != "[REDACTED]" {
		t.Fatalf("expected redacted secret, got %q", got)
	}
}

func TestTokenPartiallyRedacted(t *testing.T) {
	token := "fl1.abcdefghijklmnopqrstuvwxyz1234567890"
	got := redact.Token(token)
	if strings.Contains(got, token) || strings.Contains(got, "abcdefghijklmnopqrstuvwxyz") {
		t.Fatalf("token leaked: %q", got)
	}
}

func TestScriptIDMasked(t *testing.T) {
	raw := "AKfycbx1234567890abcd"
	got := redact.ScriptID(raw)
	if strings.Contains(got, raw) || !strings.Contains(got, "...") {
		t.Fatalf("script id not masked: %q", got)
	}
}

func TestTargetHostHashed(t *testing.T) {
	raw := "api.telegram.org"
	got := redact.TargetHost(raw)
	if got == raw || strings.Contains(got, "telegram") {
		t.Fatalf("target host not hashed: %q", got)
	}
}

func TestEndpointURLSanitized(t *testing.T) {
	raw := "https://edge.example.com/telebridge/stream?token=abc"
	got := redact.EndpointURL(raw)
	if strings.Contains(got, "token=abc") || strings.Contains(got, "/telebridge/stream") {
		t.Fatalf("endpoint url not sanitized: %q", got)
	}
}
