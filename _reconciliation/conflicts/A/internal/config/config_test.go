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
