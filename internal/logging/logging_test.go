package logging_test

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"falafel/internal/logging"
	"falafel/internal/secrets"
)

func TestLogger_RedactsSensitiveKeys(t *testing.T) {
	buf := &bytes.Buffer{}
	l := logging.New("svc", logging.LevelDebug, false, buf)
	l.Info("ping", map[string]any{
		"token":         "raw-token-value",
		"target_host":   "secret.example",
		"target_port":   443,
		"sni":           "www.example.com",
		"authorization": "Bearer abc",
		"non_sensitive": "visible",
	})
	got := buf.String()
	for _, raw := range []string{
		"raw-token-value",
		"secret.example",
		"www.example.com",
		"Bearer abc",
	} {
		if strings.Contains(got, raw) {
			t.Fatalf("logger leaked %q in output: %s", raw, got)
		}
	}
	if !strings.Contains(got, "non_sensitive=visible") {
		t.Fatalf("expected non-sensitive field to be visible, got %s", got)
	}
	if !strings.Contains(got, "[REDACTED]") {
		t.Fatalf("expected redaction token, got %s", got)
	}
}

func TestLogger_RedactsSecretValuesRegardlessOfKey(t *testing.T) {
	buf := &bytes.Buffer{}
	l := logging.New("svc", logging.LevelInfo, false, buf)
	s := secrets.FromValue("FAKE", "highly-sensitive-string")
	l.Info("debug", map[string]any{
		"benign_label": s, // benign key but value is a Secret
	})
	if strings.Contains(buf.String(), "highly-sensitive-string") {
		t.Fatalf("logger emitted raw Secret value: %s", buf.String())
	}
	if !strings.Contains(buf.String(), "REDACTED") {
		t.Fatalf("expected REDACTED in output, got %s", buf.String())
	}
}

func TestLogger_DebugModeStillRedacts(t *testing.T) {
	buf := &bytes.Buffer{}
	l := logging.New("svc", logging.LevelDebug, false, buf)
	l.Debug("debug-mode", map[string]any{
		"finalizer_secret": "TOPSECRET-DEBUG",
	})
	if strings.Contains(buf.String(), "TOPSECRET-DEBUG") {
		t.Fatalf("debug logger leaked secret: %s", buf.String())
	}
}

func TestLogger_JSONOutputRedacts(t *testing.T) {
	buf := &bytes.Buffer{}
	l := logging.New("svc", logging.LevelInfo, true, buf)
	l.Info("event", map[string]any{
		"replay_token":  "replay-abc-123",
		"benign_field":  "ok",
	})
	var entry map[string]string
	if err := json.Unmarshal(bytes.TrimSpace(buf.Bytes()), &entry); err != nil {
		t.Fatalf("json unmarshal: %v (raw: %s)", err, buf.String())
	}
	if entry["replay_token"] != "[REDACTED]" {
		t.Fatalf("expected replay_token redacted, got %q", entry["replay_token"])
	}
	if entry["benign_field"] != "ok" {
		t.Fatalf("expected benign_field preserved, got %q", entry["benign_field"])
	}
}

func TestLogger_ChildLoggerInheritsAndOverridesFields(t *testing.T) {
	buf := &bytes.Buffer{}
	parent := logging.New("svc", logging.LevelInfo, false, buf)
	child := parent.WithFields(map[string]any{"component": "child"})
	child.Info("hi", map[string]any{"target": "secret.example"})
	got := buf.String()
	if !strings.Contains(got, "component=child") {
		t.Fatalf("expected inherited component field, got %s", got)
	}
	if strings.Contains(got, "secret.example") {
		t.Fatalf("expected target value redacted, got %s", got)
	}
}

func TestLogger_FiltersBelowLevel(t *testing.T) {
	buf := &bytes.Buffer{}
	l := logging.New("svc", logging.LevelWarn, false, buf)
	l.Info("skipped", nil)
	l.Warn("kept", nil)
	if strings.Contains(buf.String(), "skipped") {
		t.Fatalf("expected info to be filtered at warn level")
	}
	if !strings.Contains(buf.String(), "kept") {
		t.Fatalf("expected warn to be emitted")
	}
}
