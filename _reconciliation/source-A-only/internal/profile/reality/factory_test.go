package reality_test

import (
	"context"
	"errors"
	"testing"

	"falafel/internal/config"
	"falafel/internal/logging"
	"falafel/internal/profile"
	profreality "falafel/internal/profile/reality"
)

const realityConfigYAML = `
version: 1
active_profile: reality_server
base:
  listen_host: 127.0.0.1
  listen_port: 10809
profiles:
  reality_server:
    base:
      server: reality.example.com
      port: 443
      uuid_env: FALAFEL_REALITY_UUID
      public_key_env: FALAFEL_REALITY_PUBLIC_KEY
      short_id_env: FALAFEL_REALITY_SHORT_ID
      sni: www.example.com
`

func loadRealityConfig(t *testing.T) *config.AppConfig {
	t.Helper()
	cfg, err := config.Parse([]byte(realityConfigYAML))
	if err != nil {
		t.Fatalf("parse config: %v", err)
	}
	return cfg
}

func TestFactoryBuildFailsWithoutUUIDSecret(t *testing.T) {
	t.Setenv("FALAFEL_REALITY_UUID", "")
	t.Setenv("FALAFEL_REALITY_PUBLIC_KEY", "pub")
	t.Setenv("FALAFEL_REALITY_SHORT_ID", "sid")
	cfg := loadRealityConfig(t)
	_, err := profreality.Factory{}.Build(context.Background(), profile.BuildDeps{
		Config: cfg,
		Logger: logging.New("test", logging.LevelInfo, false, nil),
	})
	if err == nil {
		t.Fatal("expected missing uuid secret error")
	}
}

func TestFactoryBuildSucceedsAndKeepsLazyStart(t *testing.T) {
	t.Setenv("FALAFEL_REALITY_UUID", "00000000-0000-0000-0000-000000000000")
	t.Setenv("FALAFEL_REALITY_PUBLIC_KEY", "pub")
	t.Setenv("FALAFEL_REALITY_SHORT_ID", "abcd")
	cfg := loadRealityConfig(t)
	rt, err := profreality.Factory{}.Build(context.Background(), profile.BuildDeps{
		Config: cfg,
		Logger: logging.New("test", logging.LevelInfo, false, nil),
	})
	if err != nil {
		t.Fatalf("build failed: %v", err)
	}
	if rt.Name() != string(config.ProfileReality) {
		t.Fatalf("unexpected name: %s", rt.Name())
	}
	if err := rt.Start(context.Background()); err != nil {
		t.Fatalf("start failed: %v", err)
	}
	health := rt.Health(context.Background())
	if health.State != profile.HealthReady || health.Mode != "uninitialised" {
		t.Fatalf("expected lazy-ready health, got state=%s mode=%s", health.State, health.Mode)
	}
	if err := rt.Stop(context.Background()); err != nil {
		t.Fatalf("stop failed: %v", err)
	}
	if err := rt.Start(context.Background()); !errors.Is(err, profile.ErrClosed) {
		t.Fatalf("expected ErrClosed after stop, got %v", err)
	}
}
