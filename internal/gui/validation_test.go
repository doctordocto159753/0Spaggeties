package gui_test

import (
	"strings"
	"testing"

	"falafel/internal/config"
	"falafel/internal/gui"
)

func TestValidationPublicBindWarning(t *testing.T) {
	cfg := &config.AppConfig{
		ActiveProfile: "national_server",
		Base: config.BaseConfig{
			ListenHost: "0.0.0.0",
			ListenPort: 8085,
			LogLevel:   "info",
			LogFormat:  "text",
		},
	}
	out := gui.ValidateConfigModel(cfg)
	if out.OK {
		t.Fatal("expected blocking warning due to missing public_bind_allowed")
	}
}

func TestValidationWarnsOnCDNFinalizerTargetHeaderCompat(t *testing.T) {
	raw := `
active_profile: cdn_finalizer
base:
  listen_host: 127.0.0.1
  listen_port: 10808
profiles:
  cdn_finalizer:
    base:
      secret_env: FALAFEL_CDN_FINALIZER_SECRET
      finalizer_id: finalizer-prod-1
      endpoints:
        - name: cdn-primary
          cdn_provider: edge
          weight: 100
          dial_addr: 203.0.113.10:443
          tls_server_name: front.example.ir
          http_authority: front.example.ir
          stream_path: /stream
    advanced:
      enabled: true
      pool:
        strategy: health_aware
      stream:
        carrier: h2_post
      auth:
        key_id: k1
      replay:
        enabled: false
      policy:
        allowed_ports: [443]
      compat:
        expose_target_headers: true
`
	cfg, err := config.Parse([]byte(raw))
	if err != nil {
		t.Fatalf("parse config: %v", err)
	}
	out := gui.ValidateConfigModel(cfg)
	found := false
	for _, warning := range out.Warnings {
		if warning.Code == "cdn_finalizer_target_header_compat" && strings.Contains(warning.Message, "plaintext target metadata") {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected compatibility warning, got %+v", out.Warnings)
	}
}
