package postchiha_test

import (
	"context"
	"testing"

	"falafel/internal/config"
	"falafel/internal/logging"
	"falafel/internal/profile"
	profpostchi "falafel/internal/profile/postchiha"
)

const postchiConfigYAML = `
version: 1
active_profile: postchiha
base:
  listen_host: 127.0.0.1
  listen_port: 10810
profiles:
  postchiha:
    base:
      postchi_secret_env: FALAFEL_POSTCHI_SECRET
      postchi_workers:
        - name: national-primary
          url: http://worker-a/stream
      edge_workers:
        - name: cf-primary
          platform: cloudflare
          edge_url: http://edge-a/stream
          role: primary
          supports_long_stream: true
          supports_websocket: true
          supports_http2_streaming: true
          max_stream_duration: unbounded
          allow_stateful_tunnel: true
          weight: 100
      finalizer_required: true
      finalizer_secret_env: FALAFEL_FINALIZER_SECRET
      edge_route_id: opaque-edge-route
      edge_hint: cf-primary
    advanced:
      enabled: true
      allow_insecure_worker_urls: true
      postchi_balancing:
        strategy: failover
      edge_balancing:
        strategy: failover
      health_check:
        enabled: false
        interval: 30s
        timeout: 5s
        failure_threshold: 3
        recovery_threshold: 2
      retry:
        max_attempts: 1
        per_attempt_timeout: 1s
      envelope:
        outer_ttl: 30s
        inner_ttl: 30s
        replay_cache_size: 100
        allowed_clock_skew: 10s
      stream:
        copy_buffer_kb: 64
        idle_timeout: 30s
`

func loadPostchiConfig(t *testing.T) *config.AppConfig {
	t.Helper()
	cfg, err := config.Parse([]byte(postchiConfigYAML))
	if err != nil {
		t.Fatalf("parse config: %v", err)
	}
	return cfg
}

func TestFactoryBuildFailsWithoutOuterSecret(t *testing.T) {
	t.Setenv("FALAFEL_POSTCHI_SECRET", "")
	t.Setenv("FALAFEL_FINALIZER_SECRET", "inner")
	cfg := loadPostchiConfig(t)
	_, err := profpostchi.Factory{}.Build(context.Background(), profile.BuildDeps{
		Config: cfg,
		Logger: logging.New("test", logging.LevelInfo, false, nil),
	})
	if err == nil {
		t.Fatal("expected missing outer secret error")
	}
}

func TestFactoryBuildFailsWithoutInnerSecret(t *testing.T) {
	t.Setenv("FALAFEL_POSTCHI_SECRET", "outer")
	t.Setenv("FALAFEL_FINALIZER_SECRET", "")
	cfg := loadPostchiConfig(t)
	_, err := profpostchi.Factory{}.Build(context.Background(), profile.BuildDeps{
		Config: cfg,
		Logger: logging.New("test", logging.LevelInfo, false, nil),
	})
	if err == nil {
		t.Fatal("expected missing inner secret error")
	}
}

func TestFactoryBuildSucceedsAndRuntimeHealthReady(t *testing.T) {
	t.Setenv("FALAFEL_POSTCHI_SECRET", "outer")
	t.Setenv("FALAFEL_FINALIZER_SECRET", "inner")
	cfg := loadPostchiConfig(t)
	rt, err := profpostchi.Factory{}.Build(context.Background(), profile.BuildDeps{
		Config: cfg,
		Logger: logging.New("test", logging.LevelInfo, false, nil),
	})
	if err != nil {
		t.Fatalf("build failed: %v", err)
	}
	if rt.Name() != string(config.ProfilePostchi) {
		t.Fatalf("unexpected runtime name: %s", rt.Name())
	}
	if rt.Dialer() == nil {
		t.Fatal("expected non-nil dialer")
	}
	if err := rt.Start(context.Background()); err != nil {
		t.Fatalf("start failed: %v", err)
	}
	health := rt.Health(context.Background())
	if health.State != profile.HealthReady {
		t.Fatalf("expected ready health, got %s", health.State)
	}
	if err := rt.Stop(context.Background()); err != nil {
		t.Fatalf("stop failed: %v", err)
	}
	if err := rt.Stop(context.Background()); err != nil {
		t.Fatalf("second stop failed: %v", err)
	}
}
