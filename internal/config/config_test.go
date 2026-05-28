package config_test

import (
	"errors"
	"strings"
	"testing"

	"falafel/internal/config"
)

const baseNational = `
active_profile: national_server
base:
  listen_host: 127.0.0.1
  listen_port: 10808
profiles:
  national_server:
    base:
      secret_env: FALAFEL_NATIONAL_SECRET
      workers:
        - name: primary
          edge_url: https://edge-a.example/stream
`

const baseReality = `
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

const basePostchi = `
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
          url: https://np.example/stream
      edge_workers:
        - name: cf-primary
          platform: cloudflare
          edge_url: https://cf.example/stream
          role: primary
          supports_long_stream: true
          supports_websocket: true
          supports_http2_streaming: true
          max_stream_duration: unbounded
          allow_stateful_tunnel: true
          weight: 100
      finalizer_required: true
      finalizer_secret_env: FALAFEL_FINALIZER_SECRET
      edge_route_id: de-primary
      edge_hint: cf-primary
`

const baseMHRDirectWorker = `
active_profile: mhr_bridge
base:
  listen_host: 127.0.0.1
  listen_port: 10811
profiles:
  mhr_bridge:
    base:
      mode: direct_worker
      worker_secret_env: FALAFEL_MHR_WORKER_SECRET
      worker_endpoints:
        - name: worker-a
          edge_url: https://worker-a.example/stream
`

const baseCDNFinalizer = `
active_profile: cdn_finalizer
base:
  listen_host: 127.0.0.1
  listen_port: 10812
profiles:
  cdn_finalizer:
    base:
      secret_env: FALAFEL_CDN_FINALIZER_SECRET
      finalizer_id: finalizer-prod-1
      endpoints:
        - name: cdn-primary
          cdn_provider: iran-cdn
          weight: 100
          dial_addr: 203.0.113.10:443
          tls_server_name: front.example.ir
          http_authority: front.example.ir
          stream_path: /stream
          health_url: https://front.example.ir/health
    advanced:
      enabled: true
      pool:
        strategy: health_aware
      stream:
        carrier: h2_post
      auth:
        key_id: k1
      replay:
        enabled: true
      policy:
        allowed_ports: [443, 80, 5222]
        deny_private_ip: true
        deny_loopback: true
        deny_link_local: true
        hide_target_in_logs: true
`

func TestParse_AcceptsCanonicalNational(t *testing.T) {
	cfg, err := config.Parse([]byte(baseNational))
	if err != nil {
		t.Fatalf("expected national parse: %v", err)
	}
	if got := cfg.Profiles.National.Base.SecretEnv; got != "FALAFEL_NATIONAL_SECRET" {
		t.Fatalf("expected env name preserved, got %q", got)
	}
	if cfg.Base.ListenHost != "127.0.0.1" {
		t.Fatalf("listen host default not applied: %q", cfg.Base.ListenHost)
	}
}

func TestParse_AcceptsCanonicalReality(t *testing.T) {
	cfg, err := config.Parse([]byte(baseReality))
	if err != nil {
		t.Fatalf("expected reality parse: %v", err)
	}
	if cfg.Profiles.Reality.Base.Flow != "xtls-rprx-vision" {
		t.Fatalf("default flow not applied: %q", cfg.Profiles.Reality.Base.Flow)
	}
}

func TestParse_AcceptsCanonicalPostchi(t *testing.T) {
	if _, err := config.Parse([]byte(basePostchi)); err != nil {
		t.Fatalf("expected postchi parse: %v", err)
	}
}

func TestParse_AcceptsCanonicalMHRDirectWorker(t *testing.T) {
	if _, err := config.Parse([]byte(baseMHRDirectWorker)); err != nil {
		t.Fatalf("expected mhr direct_worker parse: %v", err)
	}
}

func TestParse_AcceptsCanonicalCDNFinalizer(t *testing.T) {
	if _, err := config.Parse([]byte(baseCDNFinalizer)); err != nil {
		t.Fatalf("expected cdn_finalizer parse: %v", err)
	}
}

func TestParse_RejectsPublicBindWhenNotAllowed(t *testing.T) {
	yaml := strings.Replace(baseNational, "listen_host: 127.0.0.1", "listen_host: 0.0.0.0", 1)
	_, err := config.Parse([]byte(yaml))
	if err == nil {
		t.Fatal("expected public bind to be rejected")
	}
}

func TestParse_AllowsPublicBindWhenOptedIn(t *testing.T) {
	yaml := strings.Replace(baseNational, "listen_host: 127.0.0.1", "listen_host: 0.0.0.0\n  public_bind_allowed: true", 1)
	if _, err := config.Parse([]byte(yaml)); err != nil {
		t.Fatalf("expected public bind opt-in to succeed: %v", err)
	}
}

func TestParse_RejectsUnknownProfile(t *testing.T) {
	yaml := strings.Replace(baseNational, "active_profile: national_server", "active_profile: local", 1)
	_, err := config.Parse([]byte(yaml))
	if err == nil {
		t.Fatal("expected local profile to be rejected")
	}
	if !strings.Contains(err.Error(), `"local"`) {
		t.Fatalf("error should mention only invalid profile name, got %q", err)
	}
}

func TestParse_RejectsRealityRawSecret(t *testing.T) {
	yaml := strings.Replace(baseReality, "uuid_env: FALAFEL_REALITY_UUID", "uuid_env: aabbccdd-eeff-0011-2233-445566778899", 1)
	_, err := config.Parse([]byte(yaml))
	if err == nil {
		t.Fatal("expected raw uuid value to be rejected")
	}
}

func TestParse_RejectsRealityForbiddenFields(t *testing.T) {
	yaml := baseReality + "\n    tester:\n      cidrs: [\"203.0.113.0/24\"]\n"
	_, err := config.Parse([]byte(yaml))
	if err == nil {
		t.Fatal("expected scanner/tester field to be rejected via strict YAML")
	}
}

// TestParse_RealityForbiddenFieldsAreAllRejected proves every entry in
// the documented denylist is structurally rejected by the strict decoder,
// catching regressions where a future field rename re-introduces a key.
func TestParse_RealityForbiddenFieldsAreAllRejected(t *testing.T) {
	for _, field := range config.RealityForbiddenFields {
		t.Run(field, func(t *testing.T) {
			yaml := baseReality + "    " + field + ": value\n"
			if _, err := config.Parse([]byte(yaml)); err == nil {
				t.Fatalf("expected forbidden field %q to be rejected", field)
			}
		})
	}
}

func TestParse_RejectsInsecureNationalWorker(t *testing.T) {
	yaml := strings.Replace(baseNational, "https://edge-a.example/stream", "http://edge-a.example/stream", 1)
	_, err := config.Parse([]byte(yaml))
	if err == nil {
		t.Fatal("expected http worker URL to be rejected")
	}
}

func TestParse_AllowsInsecureNationalWorkerWhenOptedIn(t *testing.T) {
	yaml := strings.Replace(baseNational, "https://edge-a.example/stream", "http://edge-a.example/stream", 1)
	yaml += "    advanced:\n      enabled: true\n      allow_insecure_worker_urls: true\n      transport:\n        stream_copy_buffer_kb: 32\n"
	if _, err := config.Parse([]byte(yaml)); err != nil {
		t.Fatalf("expected insecure opt-in to succeed: %v", err)
	}
}

func TestParse_RejectsPostchiStatefulOnIncompatibleEdge(t *testing.T) {
	yaml := strings.Replace(basePostchi,
		"supports_long_stream: true\n          supports_websocket: true\n          supports_http2_streaming: true\n          max_stream_duration: unbounded\n          allow_stateful_tunnel: true",
		"supports_long_stream: false\n          supports_websocket: true\n          supports_http2_streaming: false\n          max_stream_duration: 5s\n          allow_stateful_tunnel: true",
		1,
	)
	_, err := config.Parse([]byte(yaml))
	if err == nil {
		t.Fatal("expected stateful tunnel on short-duration edge to be rejected")
	}
}

func TestParse_RejectsPostchiDirectEdgeWithoutAdvanced(t *testing.T) {
	yaml := strings.Replace(basePostchi, "finalizer_required: true\n", "finalizer_required: false\n", 1)
	yaml = strings.Replace(yaml, "      finalizer_secret_env: FALAFEL_FINALIZER_SECRET\n", "", 1)
	yaml += "    advanced:\n      direct_edge:\n        enabled: true\n      envelope:\n        outer_ttl: 30s\n        inner_ttl: 30s\n        replay_cache_size: 100\n      stream:\n        copy_buffer_kb: 32\n"
	_, err := config.Parse([]byte(yaml))
	if err == nil {
		t.Fatal("expected direct_edge without advanced.enabled to be rejected")
	}
}

func TestParse_RejectsPostchiDirectEdgeWithoutWorkerPolicyAck(t *testing.T) {
	yaml := strings.Replace(basePostchi, "finalizer_required: true\n", "finalizer_required: false\n", 1)
	yaml = strings.Replace(yaml, "      finalizer_secret_env: FALAFEL_FINALIZER_SECRET\n", "", 1)
	yaml += `    advanced:
      enabled: true
      stream:
        copy_buffer_kb: 32
      envelope:
        outer_ttl: 30s
        inner_ttl: 30s
        replay_cache_size: 100
        allowed_clock_skew: 60s
      postchi_balancing:
        strategy: failover
      edge_balancing:
        strategy: failover
      health_check:
        interval: 30s
        timeout: 5s
        failure_threshold: 3
        recovery_threshold: 2
      retry:
        max_attempts: 2
        per_attempt_timeout: 10s
      direct_edge:
        enabled: true
`
	if _, err := config.Parse([]byte(yaml)); err == nil {
		t.Fatal("expected direct_edge without worker_destination_policy_acknowledged to be rejected")
	}
}

func TestParse_AcceptsPostchiDirectEdgeWithWorkerPolicyAck(t *testing.T) {
	yaml := strings.Replace(basePostchi, "finalizer_required: true\n", "finalizer_required: false\n", 1)
	yaml = strings.Replace(yaml, "      finalizer_secret_env: FALAFEL_FINALIZER_SECRET\n", "", 1)
	yaml += `    advanced:
      enabled: true
      stream:
        copy_buffer_kb: 32
      envelope:
        outer_ttl: 30s
        inner_ttl: 30s
        replay_cache_size: 100
        allowed_clock_skew: 60s
      postchi_balancing:
        strategy: failover
      edge_balancing:
        strategy: failover
      health_check:
        interval: 30s
        timeout: 5s
        failure_threshold: 3
        recovery_threshold: 2
      retry:
        max_attempts: 2
        per_attempt_timeout: 10s
      direct_edge:
        enabled: true
        worker_destination_policy_acknowledged: true
`
	if _, err := config.Parse([]byte(yaml)); err != nil {
		t.Fatalf("expected direct_edge ack to validate: %v", err)
	}
}

func TestParse_RejectsPostchiMissingFinalizerWhenRequired(t *testing.T) {
	yaml := strings.Replace(basePostchi,
		"      finalizer_secret_env: FALAFEL_FINALIZER_SECRET\n",
		"",
		1,
	)
	_, err := config.Parse([]byte(yaml))
	if err == nil {
		t.Fatal("expected missing finalizer_secret_env to be rejected")
	}
}

func TestParse_RejectsPostchiLegacyFinalizerLocatorByDefault(t *testing.T) {
	yaml := basePostchi + `
      finalizer:
        server: 203.0.113.10
        port: 443
`
	_, err := config.Parse([]byte(yaml))
	if err == nil {
		t.Fatal("expected legacy finalizer locator in YAML to be rejected")
	}
	if !errors.Is(err, config.ErrPostchiClientFinalizerLocatorForbidden) {
		t.Fatalf("wanted ErrPostchiClientFinalizerLocatorForbidden, got %v", err)
	}
}

func TestParse_RejectsPostchiLegacyFinalizerURLField(t *testing.T) {
	yaml := basePostchi + `
      finalizer:
        url: https://finalizer-attacker.example/
`
	_, err := config.Parse([]byte(yaml))
	if err == nil {
		t.Fatal("expected finalizer.url to be rejected (unknown field)")
	}
}

func TestParse_RejectsLegacyFinalizerLocatorEvenWhenExplicitlyOptedIn(t *testing.T) {
	yaml := strings.Replace(basePostchi,
		"      edge_hint: cf-primary\n",
		"      finalizer:\n        server: migration.example.com\n        port: 443\n      edge_hint: cf-primary\n",
		1)
	yaml += `
    advanced:
      enabled: true
      allow_legacy_client_finalizer_locator: true
      stream:
        copy_buffer_kb: 64
      envelope:
        outer_ttl: 30s
        inner_ttl: 30s
        replay_cache_size: 10000
        allowed_clock_skew: 60s
      postchi_balancing:
        strategy: failover
      edge_balancing:
        strategy: failover
      health_check:
        interval: 30s
        timeout: 5s
        failure_threshold: 3
        recovery_threshold: 2
      retry:
        max_attempts: 2
        per_attempt_timeout: 10s
      direct_edge:
        enabled: false
`
	_, err := config.Parse([]byte(yaml))
	if err == nil {
		t.Fatal("expected legacy opt-in to be rejected; finalizer locator is edge-only")
	}
}

func TestParse_RejectsPostchiLocatorLikeEdgeRouteID(t *testing.T) {
	cases := []string{
		"178.162.253.217",
		"finalizer.example.com",
		"https://edge.example/route",
		"x:443",
		"finalizer-route",
	}
	for _, route := range cases {
		t.Run(route, func(t *testing.T) {
			yaml := strings.Replace(basePostchi, "      edge_route_id: de-primary\n", "      edge_route_id: "+route+"\n", 1)
			if _, err := config.Parse([]byte(yaml)); err == nil {
				t.Fatalf("expected locator-like edge_route_id %q to be rejected", route)
			}
		})
	}
}

func TestParse_AppliesGlobalAndRealityDefaults(t *testing.T) {
	cfg, err := config.Parse([]byte(baseReality))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if cfg.Base.MaxConnections != config.DefaultMaxConnections {
		t.Fatalf("expected default max_connections, got %d", cfg.Base.MaxConnections)
	}
	if cfg.Profiles.Reality.Advanced.Xray.Fingerprint != config.DefaultRealityFingerprint {
		t.Fatalf("expected default fingerprint, got %q", cfg.Profiles.Reality.Advanced.Xray.Fingerprint)
	}
	if cfg.Profiles.Reality.Advanced.Stream.CopyBufferKiB != config.DefaultStreamCopyBufferKiB {
		t.Fatalf("expected default stream buffer, got %d", cfg.Profiles.Reality.Advanced.Stream.CopyBufferKiB)
	}
}

func TestParse_RejectsMHRLegacyGASJSONAsRequestResponseOnly(t *testing.T) {
	yaml := `
active_profile: mhr_bridge
base:
  listen_host: 127.0.0.1
  listen_port: 10811
profiles:
  mhr_bridge:
    base:
      mode: legacy_gas_json
      google_ip: 142.250.190.14
      front_domain: www.google.com
      auth_key_env: FALAFEL_MHR_AUTH_KEY
      script_ids: [AKfycbx1]
    legacy_gas_json:
      enabled: true
`
	if _, err := config.Parse([]byte(yaml)); err == nil {
		t.Fatalf("expected mhr legacy mode to be rejected for transparent runtime")
	} else if !strings.Contains(err.Error(), "legacy_gas_json is request/response only") {
		t.Fatalf("expected request/response-only message, got: %v", err)
	}
}

func TestParse_RejectsRawTCPViaGAS(t *testing.T) {
	yaml := strings.Replace(baseMHRDirectWorker, "mode: direct_worker", "mode: raw_tcp_via_gas", 1)
	if _, err := config.Parse([]byte(yaml)); err == nil {
		t.Fatal("expected raw tcp over gas to be rejected")
	} else if !strings.Contains(err.Error(), "Apps Script cannot carry raw TCP") {
		t.Fatalf("expected raw TCP limitation message, got: %v", err)
	}
}

func TestParse_AcceptsMHRBootstrapWorker(t *testing.T) {
	yaml := `
active_profile: mhr_bridge
base:
  listen_host: 127.0.0.1
  listen_port: 10811
profiles:
  mhr_bridge:
    base:
      mode: bootstrap_worker
      auth_key_env: FALAFEL_MHR_AUTH_KEY
      script_ids: [AKfycbx1]
      worker_secret_env: FALAFEL_MHR_WORKER_SECRET
      worker_endpoints:
        - name: worker-a
          edge_url: https://worker-a.example/stream
`
	if _, err := config.Parse([]byte(yaml)); err != nil {
		t.Fatalf("expected mhr bootstrap mode parse: %v", err)
	}
}

func TestParse_RejectsMHRVerifySSLDisabled(t *testing.T) {
	yaml := `
active_profile: mhr_bridge
base:
  listen_host: 127.0.0.1
  listen_port: 10811
profiles:
  mhr_bridge:
    base:
      mode: bootstrap_worker
      auth_key_env: FALAFEL_MHR_AUTH_KEY
      script_ids: [AKfycbx1]
      worker_secret_env: FALAFEL_MHR_WORKER_SECRET
      worker_endpoints:
        - name: worker-a
          edge_url: https://worker-a.example/stream
    advanced:
      verify_ssl: false
`
	if _, err := config.Parse([]byte(yaml)); err == nil {
		t.Fatal("expected mhr verify_ssl=false to be rejected")
	} else if !strings.Contains(err.Error(), "verify_ssl=false") {
		t.Fatalf("expected verify_ssl error, got: %v", err)
	}
}

func TestParse_RejectsMHRDirectGoogleAsNotImplemented(t *testing.T) {
	yaml := `
active_profile: mhr_bridge
base:
  listen_host: 127.0.0.1
  listen_port: 10811
profiles:
  mhr_bridge:
    base:
      mode: direct_google
      google_ip: 142.250.190.14
      front_domain: www.google.com
      auth_key_env: FALAFEL_MHR_AUTH_KEY
`
	if _, err := config.Parse([]byte(yaml)); err == nil {
		t.Fatal("expected direct_google mode to be rejected as not implemented")
	} else if !strings.Contains(err.Error(), "mhr_bridge mode direct_google is not implemented in V0.3") {
		t.Fatalf("expected explicit V0.3 message, got: %v", err)
	}
}

func TestParse_RejectsMHRMissingWorkerEndpointInWorkerMode(t *testing.T) {
	yaml := `
active_profile: mhr_bridge
base:
  listen_host: 127.0.0.1
  listen_port: 10811
profiles:
  mhr_bridge:
    base:
      mode: direct_worker
      worker_secret_env: FALAFEL_MHR_WORKER_SECRET
`
	if _, err := config.Parse([]byte(yaml)); err == nil {
		t.Fatal("expected missing worker_endpoints in worker mode to fail")
	}
}

func TestParse_RejectsMHRRawSecretInYAML(t *testing.T) {
	yaml := strings.Replace(baseMHRDirectWorker, "worker_secret_env: FALAFEL_MHR_WORKER_SECRET", "worker_secret_env: top-secret-raw-value", 1)
	if _, err := config.Parse([]byte(yaml)); err == nil {
		t.Fatal("expected raw worker secret to be rejected")
	}
}

func TestParse_RejectsMHRInvalidMode(t *testing.T) {
	yaml := strings.Replace(baseMHRDirectWorker, "mode: direct_worker", "mode: banana_mode", 1)
	if _, err := config.Parse([]byte(yaml)); err == nil {
		t.Fatal("expected invalid mhr mode to be rejected")
	}
}

func TestParse_AcceptsMHROpaqueTeleBridgeStrategy(t *testing.T) {
	yaml := baseMHRDirectWorker + `
    advanced:
      opaque_stream:
        strategy: telebridge
`
	if _, err := config.Parse([]byte(yaml)); err != nil {
		t.Fatalf("expected telebridge opaque strategy to pass: %v", err)
	}
}

func TestParse_RejectsMHROpaqueUnknownStrategy(t *testing.T) {
	yaml := baseMHRDirectWorker + `
    advanced:
      opaque_stream:
        strategy: unknown
`
	if _, err := config.Parse([]byte(yaml)); err == nil {
		t.Fatal("expected unknown opaque strategy to fail")
	}
}

func TestParse_RejectsCDNFinalizerMissingEndpoint(t *testing.T) {
	yaml := strings.Replace(baseCDNFinalizer, "      endpoints:\n        - name: cdn-primary\n          cdn_provider: iran-cdn\n          weight: 100\n          dial_addr: 203.0.113.10:443\n          tls_server_name: front.example.ir\n          http_authority: front.example.ir\n          stream_path: /stream\n          health_url: https://front.example.ir/health\n", "", 1)
	if _, err := config.Parse([]byte(yaml)); err == nil {
		t.Fatal("expected missing endpoints to be rejected")
	}
}

func TestParse_RejectsCDNFinalizerMissingSecretEnv(t *testing.T) {
	yaml := strings.Replace(baseCDNFinalizer, "secret_env: FALAFEL_CDN_FINALIZER_SECRET", "secret_env: ", 1)
	if _, err := config.Parse([]byte(yaml)); err == nil {
		t.Fatal("expected missing secret_env to be rejected")
	}
}

func TestParse_RejectsCDNFinalizerMissingTLSServerName(t *testing.T) {
	yaml := strings.Replace(baseCDNFinalizer, "tls_server_name: front.example.ir", "tls_server_name: ", 1)
	if _, err := config.Parse([]byte(yaml)); err == nil {
		t.Fatal("expected missing tls_server_name to be rejected")
	}
}

func TestParse_RejectsCDNFinalizerMissingHTTPAuthority(t *testing.T) {
	yaml := strings.Replace(baseCDNFinalizer, "http_authority: front.example.ir", "http_authority: ", 1)
	if _, err := config.Parse([]byte(yaml)); err == nil {
		t.Fatal("expected missing http_authority to be rejected")
	}
}

func TestParse_RejectsCDNFinalizerMissingStreamPath(t *testing.T) {
	yaml := strings.Replace(baseCDNFinalizer, "stream_path: /stream", "stream_path: stream", 1)
	if _, err := config.Parse([]byte(yaml)); err == nil {
		t.Fatal("expected bad stream_path to be rejected")
	}
}

func TestParse_RejectsCDNFinalizerRawSecret(t *testing.T) {
	yaml := strings.Replace(baseCDNFinalizer, "secret_env: FALAFEL_CDN_FINALIZER_SECRET", "secret_env: this-is-a-raw-secret", 1)
	if _, err := config.Parse([]byte(yaml)); err == nil {
		t.Fatal("expected raw secret to be rejected")
	}
}

func TestParse_CDNFinalizerCompatExposeTargetHeadersDefaultsFalse(t *testing.T) {
	cfg, err := config.Parse([]byte(baseCDNFinalizer))
	if err != nil {
		t.Fatalf("parse config: %v", err)
	}
	if cfg.Profiles.CDNFinalizer.Advanced.Compat.ExposeTargetHeaders {
		t.Fatal("expected expose_target_headers to be disabled by default")
	}
}

func TestParse_RejectsCDNFinalizerCompatExposeHeadersWithoutAdvancedEnabled(t *testing.T) {
	yaml := strings.Replace(baseCDNFinalizer, "      enabled: true", "      enabled: false", 1)
	yaml += `
      compat:
        expose_target_headers: true
`
	if _, err := config.Parse([]byte(yaml)); err == nil {
		t.Fatal("expected expose_target_headers without advanced.enabled to fail")
	}
}
