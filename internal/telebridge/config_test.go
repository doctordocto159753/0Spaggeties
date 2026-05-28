package telebridge_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	sharedauth "falafel/internal/auth"
	"falafel/internal/telebridge"
	tbauth "falafel/internal/telebridge/auth"
)

func TestLoadConfigRelayRole(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "relay.yaml")
	if err := os.WriteFile(cfgPath, []byte(`
telebridge:
  role: relay
  server:
    listen: "127.0.0.1:8080"
    h2_path: "/telebridge/stream"
    health_path: "/health"
  auth:
    key_id: k1
    key_env: TELEBRIDGE_AUTH_KEY
    token_ttl: 30s
  policy:
    allow_ports: [80, 443, 5222]
`), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	t.Setenv("TELEBRIDGE_AUTH_KEY", "secret")
	cfg, secret, err := telebridge.LoadConfig(cfgPath)
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	if cfg.Role != "relay" {
		t.Fatalf("expected role relay, got %q", cfg.Role)
	}
	if len(secret) == 0 {
		t.Fatal("expected non-empty secret")
	}
}

func TestLoadConfigKeyringOldOpenNewSeal(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "keyring.yaml")
	if err := os.WriteFile(cfgPath, []byte(`
telebridge:
  role: relay
  server:
    listen: "127.0.0.1:8080"
  auth:
    active_key_id: k2
    keys:
      - id: k1
        env: TELEBRIDGE_OLD_KEY
        usage: ["open"]
      - id: k2
        env: TELEBRIDGE_NEW_KEY
        usage: ["seal", "open"]
    token_ttl: 30s
  policy:
    allow_ports: [443]
`), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TELEBRIDGE_OLD_KEY", "old-secret")
	t.Setenv("TELEBRIDGE_NEW_KEY", "new-secret")
	cfg, secret, err := telebridge.LoadConfig(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(secret) != "new-secret" {
		t.Fatalf("expected active secret, got %q", secret)
	}
	codec, err := tbauth.NewAEADCodecWithKeyringAndAudience(cfg.AuthKeyring, cfg.Auth.TokenTTL, cfg.Auth.ClockSkew, "relay-001", nil)
	if err != nil {
		t.Fatal(err)
	}
	token, err := codec.SealRoute(tbauth.RouteMeta{TargetHost: "example.com", TargetPort: 443})
	if err != nil {
		t.Fatal(err)
	}
	opened, err := codec.OpenRoute(token)
	if err != nil {
		t.Fatal(err)
	}
	if opened.KeyID != "k2" {
		t.Fatalf("active key should seal, got %q", opened.KeyID)
	}
	oldRing, _ := sharedauth.NewSingleKeyring("k1", []byte("old-secret"))
	oldCodec, err := tbauth.NewAEADCodecWithKeyringAndAudience(oldRing, cfg.Auth.TokenTTL, cfg.Auth.ClockSkew, "relay-001", nil)
	if err != nil {
		t.Fatal(err)
	}
	oldToken, err := oldCodec.SealRoute(tbauth.RouteMeta{TargetHost: "example.com", TargetPort: 443})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := codec.OpenRouteWithReplay(context.Background(), oldToken); err != nil {
		t.Fatalf("old open key should open: %v", err)
	}
}

func TestLoadConfigExpiredKeyRejected(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "expired.yaml")
	past := time.Now().Add(-time.Hour).UTC().Format(time.RFC3339)
	if err := os.WriteFile(cfgPath, []byte(`
telebridge:
  role: relay
  server:
    listen: "127.0.0.1:8080"
  auth:
    active_key_id: k1
    keys:
      - id: k1
        env: TELEBRIDGE_EXPIRED_KEY
        usage: ["seal", "open"]
        not_after: `+past+`
    token_ttl: 30s
  policy:
    allow_ports: [443]
`), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TELEBRIDGE_EXPIRED_KEY", "expired-secret")
	cfg, _, err := telebridge.LoadConfig(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	codec, err := tbauth.NewAEADCodecWithKeyring(cfg.AuthKeyring, cfg.Auth.TokenTTL, cfg.Auth.ClockSkew)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := codec.SealRoute(tbauth.RouteMeta{TargetHost: "example.com", TargetPort: 443}); err == nil {
		t.Fatal("expected expired active key to reject sealing")
	}
}

func TestLoadConfigRejectsMissingKeyEnv(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "bad.yaml")
	if err := os.WriteFile(cfgPath, []byte(`
telebridge:
  role: relay
  server:
    listen: "127.0.0.1:8080"
  auth:
    key_id: k1
    key_env: TELEBRIDGE_AUTH_KEY
    token_ttl: 30s
  policy:
    allow_ports: [80]
`), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	if _, _, err := telebridge.LoadConfig(cfgPath); err == nil {
		t.Fatal("expected missing env failure")
	}
}

func TestLoadConfigRejectsMissingPrivacyKeyEnv(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "privacy.yaml")
	if err := os.WriteFile(cfgPath, []byte(`
telebridge:
  role: relay
  server:
    listen: "127.0.0.1:8080"
  auth:
    key_id: k1
    key_env: TELEBRIDGE_AUTH_KEY
    token_ttl: 30s
  privacy_core:
    enabled: true
    encryption:
      key_env: TELEBRIDGE_PRIVACY_KEY
  policy:
    allow_ports: [80]
`), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	t.Setenv("TELEBRIDGE_AUTH_KEY", "auth-secret")
	if _, _, err := telebridge.LoadConfig(cfgPath); err == nil {
		t.Fatal("expected missing privacy env failure")
	}
}

func TestLoadConfigLoadsPrivacyKeyEnv(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "privacy-ok.yaml")
	if err := os.WriteFile(cfgPath, []byte(`
telebridge:
  role: relay
  server:
    listen: "127.0.0.1:8080"
  auth:
    key_id: k1
    key_env: TELEBRIDGE_AUTH_KEY
    token_ttl: 30s
  privacy_core:
    enabled: true
    encryption:
      key_env: TELEBRIDGE_PRIVACY_KEY
  policy:
    allow_ports: [80]
`), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	t.Setenv("TELEBRIDGE_AUTH_KEY", "auth-secret")
	t.Setenv("TELEBRIDGE_PRIVACY_KEY", "privacy-secret")
	cfg, _, err := telebridge.LoadConfig(cfgPath)
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	if string(cfg.PrivacySecret) != "privacy-secret" {
		t.Fatal("expected privacy secret to be loaded from key_env")
	}
}

func TestLoadConfigRejectsPublicClientSOCKS5WithoutAuth(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "public-socks.yaml")
	if err := os.WriteFile(cfgPath, []byte(`
telebridge:
  role: client
  client:
    socks5:
      enabled: true
      host: "0.0.0.0"
      port: 1080
      auth_mode: none
  carrier:
    h2:
      endpoints:
        - name: h2
          url: "https://edge.example.com/telebridge/stream"
  auth:
    key_id: k1
    key_env: TELEBRIDGE_AUTH_KEY
    token_ttl: 30s
  policy:
    allow_ports: [443]
`), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TELEBRIDGE_AUTH_KEY", "auth-secret")
	if _, _, err := telebridge.LoadConfig(cfgPath); err == nil {
		t.Fatal("expected public SOCKS5 without auth to be rejected")
	}
}
