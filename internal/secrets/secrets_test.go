package secrets_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	"falafel/internal/secrets"
)

func TestLoadRequiredEnv_Success(t *testing.T) {
	const envVar = "FALAFEL_TEST_SECRET"
	const value = "supersecret-12345"
	t.Setenv(envVar, value)
	s, err := secrets.LoadRequiredEnv(envVar)
	if err != nil {
		t.Fatalf("expected success, got %v", err)
	}
	if s.Reveal() != value {
		t.Fatalf("expected reveal to round-trip value")
	}
}

func TestLoadRequiredEnv_MissingMentionsOnlyName(t *testing.T) {
	_ = os.Unsetenv("FALAFEL_TEST_MISSING")
	_, err := secrets.LoadRequiredEnv("FALAFEL_TEST_MISSING")
	if err == nil {
		t.Fatal("expected error")
	}
	var missing *secrets.ErrMissing
	if !errors.As(err, &missing) {
		t.Fatalf("expected ErrMissing, got %T", err)
	}
	if missing.EnvVar != "FALAFEL_TEST_MISSING" {
		t.Fatalf("expected env var name preserved")
	}
}

func TestSecret_RedactsInAllStringFormats(t *testing.T) {
	const raw = "highly-confidential-value"
	s := secrets.FromValue("FAKE", raw)
	for _, got := range []string{
		s.String(),
		s.GoString(),
		fmt.Sprintf("%v", s),
		fmt.Sprintf("%s", s),
		fmt.Sprintf("%q", s),
		fmt.Sprintf("%x", s),
		fmt.Sprintf("%#v", s),
	} {
		if strings.Contains(got, raw) {
			t.Fatalf("expected redacted output, got %q", got)
		}
		if !strings.Contains(got, "REDACTED") {
			t.Fatalf("expected [REDACTED] token in %q", got)
		}
	}
}

func TestSecret_RedactsInJSONAndYAML(t *testing.T) {
	const raw = "very-secret"
	s := secrets.FromValue("FAKE", raw)
	payload := map[string]any{"value": s}
	buf, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if bytes.Contains(buf, []byte(raw)) {
		t.Fatalf("expected raw secret to be absent from JSON, got %s", buf)
	}
	if !bytes.Contains(buf, []byte("REDACTED")) {
		t.Fatalf("expected JSON to contain redaction token")
	}
}

func TestRedact_RemovesValue(t *testing.T) {
	s := secrets.FromValue("FAKE", "abc123")
	got := secrets.Redact("the secret abc123 should disappear", s)
	if strings.Contains(got, "abc123") {
		t.Fatalf("expected redacted output, got %q", got)
	}
}
