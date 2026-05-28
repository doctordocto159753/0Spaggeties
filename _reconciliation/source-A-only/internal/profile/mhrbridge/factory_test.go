package mhrbridge_test

import (
	"context"
	"testing"

	"falafel/internal/config"
	"falafel/internal/logging"
	"falafel/internal/profile"
	profmhr "falafel/internal/profile/mhrbridge"
)

const directWorkerConfigYAML = `
version: 1
active_profile: mhr_bridge
base:
  listen_host: 127.0.0.1
  listen_port: 10808
profiles:
  mhr_bridge:
    base:
      mode: direct_worker
      worker:
        enabled: true
        secret_env: MHR_WORKER_SECRET
        endpoints:
          - name: w1
            stream_url: http://127.0.0.1:18080/stream
            weight: 1
`

func TestFactoryBuildDirectWorkerWithoutGASSecret(t *testing.T) {
	t.Setenv("MHR_WORKER_SECRET", "worker_secret")
	cfg, err := config.Parse([]byte(directWorkerConfigYAML))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	rt, err := profmhr.Factory{}.Build(context.Background(), profile.BuildDeps{
		Config: cfg,
		Logger: logging.New("test", logging.LevelInfo, false, nil),
	})
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if rt.Name() != string(config.ProfileMHRBridge) {
		t.Fatalf("unexpected runtime name: %s", rt.Name())
	}
}
