package config_test

import (
	"testing"

	"falafel/internal/config"
)

func TestParse_AcceptsMHRBridgeProfileName(t *testing.T) {
	yaml := `
active_profile: mhr_bridge
base:
  listen_host: 127.0.0.1
  listen_port: 10808
profiles:
  mhr_bridge:
    base:
      mode: legacy_gas_json
      gas:
        enabled: true
        script_id: X
        auth_key_env: MHR_AUTH
`
	if _, err := config.Parse([]byte(yaml)); err != nil {
		t.Fatalf("expected mhr_bridge config to parse: %v", err)
	}
}

func TestParse_AcceptsCDNFinalizerProfileName(t *testing.T) {
	yaml := `
active_profile: cdn_finalizer
base:
  listen_host: 127.0.0.1
  listen_port: 10808
profiles:
  cdn_finalizer:
    base:
      secret_env: CDN_SECRET
      endpoints:
        - name: edge
          dial_addr: "203.0.113.1:443"
          tls_server_name: "edge.example.com"
          http_authority: "edge.example.com"
          stream_path: "/stream"
`
	if _, err := config.Parse([]byte(yaml)); err != nil {
		t.Fatalf("expected cdn_finalizer config to parse: %v", err)
	}
}
