package config_test

import (
	"testing"

	"falafel/internal/config"
)

func TestParse_MHRBridgeLegacyGasJSON(t *testing.T) {
	yaml := `
version: 1
active_profile: mhr_bridge
base:
  listen_host: 127.0.0.1
  listen_port: 8085
profiles:
  mhr_bridge:
    base:
      mode: legacy_gas_json
      gas:
        enabled: true
        google_ip: "216.239.38.120"
        front_domain: "www.google.com"
        script_ids: ["ID1","ID2"]
        auth_key_env: "MHR_CFW_AUTH_KEY"
`
	if _, err := config.Parse([]byte(yaml)); err != nil {
		t.Fatalf("expected parse success: %v", err)
	}
}

func TestParse_MHRBridgeDirectWorkerRequiresEndpoints(t *testing.T) {
	yaml := `
version: 1
active_profile: mhr_bridge
base:
  listen_host: 127.0.0.1
  listen_port: 8085
profiles:
  mhr_bridge:
    base:
      mode: direct_worker
      worker:
        enabled: true
        secret_env: MHR_SECRET
        endpoints: []
`
	if _, err := config.Parse([]byte(yaml)); err == nil {
		t.Fatal("expected validation failure")
	}
}

func TestParse_CDNFinalizerExample(t *testing.T) {
	yaml := `
version: 1
active_profile: cdn_finalizer
base:
  listen_host: 127.0.0.1
  listen_port: 8085
profiles:
  cdn_finalizer:
    base:
      secret_env: FALAFEL_CDN_FINALIZER_SECRET
      finalizer_id: finalizer-prod-1
      endpoints:
        - name: cdn-primary
          dial_addr: "203.0.113.10:443"
          tls_server_name: "front.example.ir"
          http_authority: "front.example.ir"
          stream_path: "/stream"
`
	if _, err := config.Parse([]byte(yaml)); err != nil {
		t.Fatalf("expected parse success: %v", err)
	}
}

func TestParse_RejectsUnsupportedVersion(t *testing.T) {
	yaml := `
version: 2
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
	if _, err := config.Parse([]byte(yaml)); err == nil {
		t.Fatal("expected version rejection")
	}
}
