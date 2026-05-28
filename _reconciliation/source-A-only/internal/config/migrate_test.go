package config_test

import (
	"strings"
	"testing"

	"falafel/internal/config"
)

func TestMigrate_ListenAddrAndDisableSOCKS5(t *testing.T) {
	raw := `
active_profile: national_server
gateway:
  listen_addr: "127.0.0.1:12000"
  disable_socks5: true
profiles:
  national_server:
    base:
      secret_env: FALAFEL_NATIONAL_SECRET
      workers:
        - name: p
          edge_url: https://edge.example/stream
`
	cfg, err := config.Parse([]byte(raw))
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}
	if cfg.Base.ListenHost != "127.0.0.1" || cfg.Base.ListenPort != 12000 {
		t.Fatalf("migration failed, got %s:%d", cfg.Base.ListenHost, cfg.Base.ListenPort)
	}
	if cfg.Base.SOCKS5Enabled {
		t.Fatal("expected socks5 disabled from migration")
	}
}

func TestMigrate_RejectsOldMHRProfileName(t *testing.T) {
	raw := `
active_profile: mhr_cfw_fused
profiles: {}
`
	_, err := config.Parse([]byte(raw))
	if err == nil {
		t.Fatal("expected parse failure")
	}
	if !strings.Contains(err.Error(), "mhr_bridge") {
		t.Fatalf("expected migration guidance, got %v", err)
	}
}
