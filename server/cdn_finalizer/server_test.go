package cdnfinalizer_test

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	sharedauth "falafel/internal/auth"
	"falafel/internal/cdnfinalizer"
	"falafel/internal/privacycore"
	replaybackend "falafel/internal/replay"
	"falafel/internal/secrets"
	"falafel/internal/transport"
	serverpkg "falafel/server/cdn_finalizer"
)

func TestServerHealth(t *testing.T) {
	srv := newTestServer(t, false, 0)
	httpSrv := httptest.NewServer(srv.Handler())
	defer httpSrv.Close()
	resp, err := http.Get(httpSrv.URL + "/health")
	if err != nil {
		t.Fatalf("health request: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 health, got %d", resp.StatusCode)
	}
	var payload map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		t.Fatal(err)
	}
	if _, ok := payload["version"]; ok {
		t.Fatal("public health leaked version")
	}
	if _, ok := payload["finalizer_id"]; ok {
		t.Fatal("public health leaked finalizer id")
	}
}

func TestServerAdminHealthRequiresAuthAndShowsDetails(t *testing.T) {
	cfg := serverConfigForTest(false, 0)
	cfg.Server.AdminHealthPath = "/admin/health"
	cfg.Server.AdminTokenEnv = "CDN_ADMIN_TOKEN"
	t.Setenv("CDN_ADMIN_TOKEN", "admin-secret")
	srv, err := serverpkg.NewServer(cfg, []byte("secret"))
	if err != nil {
		t.Fatal(err)
	}
	httpSrv := httptest.NewServer(srv.Handler())
	defer httpSrv.Close()
	resp, err := http.Get(httpSrv.URL + "/admin/health")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected unauthorized admin health to be forbidden, got %d", resp.StatusCode)
	}
	req, _ := http.NewRequest(http.MethodGet, httpSrv.URL+"/admin/health", nil)
	req.Header.Set("Authorization", "Bearer admin-secret")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var payload map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		t.Fatal(err)
	}
	if payload["finalizer_id"] != "finalizer-prod-1" || payload["version"] == "" {
		t.Fatalf("expected admin health details, got %#v", payload)
	}
}

func TestLoadConfigRejectsMissingPrivacyKeyEnv(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "finalizer.yaml")
	if err := os.WriteFile(cfgPath, []byte(`
server:
  listen: "127.0.0.1:0"
  finalizer_id: finalizer-prod-1
auth:
  key_id: k1
  key_env: CDN_AUTH_KEY
privacy_core:
  enabled: true
  encryption:
    key_env: CDN_PRIVACY_KEY
policy:
  allow_ports: [443]
`), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	t.Setenv("CDN_AUTH_KEY", "auth-secret")
	if _, _, err := serverpkg.LoadConfig(cfgPath); err == nil {
		t.Fatal("expected missing privacy key env failure")
	}
}

func TestLoadConfigLoadsPrivacyKeyEnv(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "finalizer.yaml")
	if err := os.WriteFile(cfgPath, []byte(`
server:
  listen: "127.0.0.1:0"
  finalizer_id: finalizer-prod-1
auth:
  key_id: k1
  key_env: CDN_AUTH_KEY
privacy_core:
  enabled: true
  encryption:
    key_env: CDN_PRIVACY_KEY
policy:
  allow_ports: [443]
`), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	t.Setenv("CDN_AUTH_KEY", "auth-secret")
	t.Setenv("CDN_PRIVACY_KEY", "privacy-secret")
	cfg, _, err := serverpkg.LoadConfig(cfgPath)
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	if string(cfg.PrivacySecret) != "privacy-secret" {
		t.Fatal("expected privacy secret to be loaded from key_env")
	}
}

func TestLoadConfigLoadsAuthKeyringFromEnv(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "finalizer.yaml")
	if err := os.WriteFile(cfgPath, []byte(`
server:
  listen: "127.0.0.1:0"
  finalizer_id: finalizer-prod-1
auth:
  active_key_id: k2
  keys:
    - id: k1
      env: CDN_AUTH_OLD
      usage: ["open"]
    - id: k2
      env: CDN_AUTH_NEW
      usage: ["seal", "open"]
policy:
  allow_ports: [443]
`), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	t.Setenv("CDN_AUTH_OLD", "old-secret")
	t.Setenv("CDN_AUTH_NEW", "new-secret")
	cfg, secret, err := serverpkg.LoadConfig(cfgPath)
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	if string(secret) != "new-secret" {
		t.Fatalf("expected active secret, got %q", string(secret))
	}
	if cfg.AuthKeyring == nil {
		t.Fatal("expected auth keyring from config")
	}
	codec, err := cdnfinalizer.NewAuthCodecWithKeyring(cfg.AuthKeyring, 30*time.Second, 5*time.Second, "finalizer-prod-1", nil)
	if err != nil {
		t.Fatal(err)
	}
	token, err := codec.Seal(cdnfinalizer.RouteMeta{Version: 1, SessionID: "s-new", TargetHost: "example.com", TargetPort: 443, IssuedAt: time.Now().Unix(), ExpiresAt: time.Now().Add(20 * time.Second).Unix(), NonceID: "nonce-config-keyring"})
	if err != nil {
		t.Fatalf("active key should seal: %v", err)
	}
	if _, err := codec.Open(token); err != nil {
		t.Fatalf("active key should open: %v", err)
	}
}

func TestServerRejectsMissingToken(t *testing.T) {
	srv := newTestServer(t, false, 0)
	httpSrv := httptest.NewServer(srv.Handler())
	defer httpSrv.Close()
	resp, err := http.Post(httpSrv.URL+"/stream", "application/octet-stream", nil)
	if err != nil {
		t.Fatalf("stream request: %v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected generic 403, got %d", resp.StatusCode)
	}
	if string(body) != "not found\n" {
		t.Fatalf("expected generic body, got %q", string(body))
	}
}

func TestServerRejectsReplayToken(t *testing.T) {
	targetLn := startEchoTarget(t)
	defer targetLn.Close()

	host, port := splitAddr(t, targetLn.Addr().String())
	srv := newTestServer(t, true, port)
	httpSrv := httptest.NewServer(srv.Handler())
	defer httpSrv.Close()

	token := makeToken(t, host, port, "nonce-reuse")
	for i := 0; i < 2; i++ {
		req, _ := http.NewRequest(http.MethodPost, httpSrv.URL+"/stream", io.NopCloser(io.LimitReader(zeroReader{}, 0)))
		req.Header.Set("X-Falafel-Route", token)
		req.Header.Set("X-Falafel-Key-ID", "k1")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("stream request: %v", err)
		}
		resp.Body.Close()
		if i == 0 && resp.StatusCode != http.StatusOK {
			t.Fatalf("first request expected 200, got %d", resp.StatusCode)
		}
		if i == 1 && resp.StatusCode != http.StatusForbidden {
			t.Fatalf("second request expected generic 403 replay, got %d", resp.StatusCode)
		}
	}
}

func TestSharedReplayBackendRejectsAcrossFinalizers(t *testing.T) {
	targetLn := startEchoTarget(t)
	defer targetLn.Close()
	host, port := splitAddr(t, targetLn.Addr().String())
	backend := replaybackend.NewMemoryBackend(replaybackend.DefaultConfig())
	cfgA := serverConfigForTest(true, port)
	cfgB := serverConfigForTest(true, port)
	cfgA.ReplayBackend = backend
	cfgB.ReplayBackend = backend
	srvA, err := serverpkg.NewServer(cfgA, []byte("secret"))
	if err != nil {
		t.Fatal(err)
	}
	srvB, err := serverpkg.NewServer(cfgB, []byte("secret"))
	if err != nil {
		t.Fatal(err)
	}
	httpA := httptest.NewServer(srvA.Handler())
	defer httpA.Close()
	httpB := httptest.NewServer(srvB.Handler())
	defer httpB.Close()
	token := makeToken(t, host, port, "nonce-shared-replay")
	for i, url := range []string{httpA.URL + "/stream", httpB.URL + "/stream"} {
		req, _ := http.NewRequest(http.MethodPost, url, io.NopCloser(io.LimitReader(zeroReader{}, 0)))
		req.Header.Set("X-Falafel-Route", token)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("stream request %d: %v", i, err)
		}
		resp.Body.Close()
		if i == 0 && resp.StatusCode != http.StatusOK {
			t.Fatalf("first request expected 200, got %d", resp.StatusCode)
		}
		if i == 1 && resp.StatusCode != http.StatusForbidden {
			t.Fatalf("second finalizer should reject shared replay, got %d", resp.StatusCode)
		}
	}
}

func TestServerActiveProbeGenericWrongPathAndRateLimit(t *testing.T) {
	srv := newTestServer(t, false, 0)
	httpSrv := httptest.NewServer(srv.Handler())
	defer httpSrv.Close()
	resp, err := http.Post(httpSrv.URL+"/wrong", "application/octet-stream", nil)
	if err != nil {
		t.Fatalf("wrong path request: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound || string(body) != "not found\n" {
		t.Fatalf("expected generic 404, got %d %q", resp.StatusCode, string(body))
	}
	if string(body) == "1.0.0" {
		t.Fatal("unauthenticated response leaked version")
	}
}

func TestServerRejectsPrivateTarget(t *testing.T) {
	srv := newTestServer(t, false, 0)
	httpSrv := httptest.NewServer(srv.Handler())
	defer httpSrv.Close()

	token := makeToken(t, "127.0.0.1", 443, "nonce-private")
	req, _ := http.NewRequest(http.MethodPost, httpSrv.URL+"/stream", io.NopCloser(io.LimitReader(zeroReader{}, 0)))
	req.Header.Set("X-Falafel-Route", token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("stream request: %v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for private target, got %d", resp.StatusCode)
	}
	if string(body) != "not found\n" {
		t.Fatalf("expected generic policy body, got %q", body)
	}
}

func TestPrivacyRequirementRejectsBeforeTargetDial(t *testing.T) {
	targetLn, accepts := startCountingTarget(t)
	defer targetLn.Close()
	host, port := splitAddr(t, targetLn.Addr().String())
	cfg := serverConfigForTest(true, port)
	pc := privacycore.DefaultConfig()
	pc.Enabled = true
	pc.Required = true
	cfg.PrivacyCore = pc
	cfg.PrivacySecret = []byte("privacy-secret")
	srv, err := serverpkg.NewServer(cfg, []byte("secret"))
	if err != nil {
		t.Fatal(err)
	}
	httpSrv := httptest.NewServer(srv.Handler())
	defer httpSrv.Close()
	token := makeToken(t, host, port, "nonce-missing-privacy")
	req, _ := http.NewRequest(http.MethodPost, httpSrv.URL+"/stream", nil)
	req.Header.Set("X-Falafel-Route", token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected forbidden, got %d", resp.StatusCode)
	}
	time.Sleep(50 * time.Millisecond)
	if accepts.Load() != 0 {
		t.Fatal("target was dialed before privacy negotiation rejection")
	}
}

func TestUnknownPrivacyVersionRejectsBeforeTargetDial(t *testing.T) {
	targetLn, accepts := startCountingTarget(t)
	defer targetLn.Close()
	host, port := splitAddr(t, targetLn.Addr().String())
	cfg := serverConfigForTest(true, port)
	srv, err := serverpkg.NewServer(cfg, []byte("secret"))
	if err != nil {
		t.Fatal(err)
	}
	httpSrv := httptest.NewServer(srv.Handler())
	defer httpSrv.Close()
	token := makeToken(t, host, port, "nonce-bad-privacy")
	req, _ := http.NewRequest(http.MethodPost, httpSrv.URL+"/stream", nil)
	req.Header.Set("X-Falafel-Route", token)
	req.Header.Set("X-0Spaggeties-Privacy-Core", "pc_v999")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected forbidden, got %d", resp.StatusCode)
	}
	time.Sleep(50 * time.Millisecond)
	if accepts.Load() != 0 {
		t.Fatal("target was dialed before malformed privacy rejection")
	}
}

func TestPrivacyRequestedAgainstDisabledServerRejectsBeforeTargetDial(t *testing.T) {
	targetLn, accepts := startCountingTarget(t)
	defer targetLn.Close()
	host, port := splitAddr(t, targetLn.Addr().String())
	cfg := serverConfigForTest(true, port)
	srv, err := serverpkg.NewServer(cfg, []byte("secret"))
	if err != nil {
		t.Fatal(err)
	}
	httpSrv := httptest.NewServer(srv.Handler())
	defer httpSrv.Close()
	token := makeToken(t, host, port, "nonce-disabled-privacy")
	req, _ := http.NewRequest(http.MethodPost, httpSrv.URL+"/stream", io.NopCloser(zeroReader{}))
	req.Header.Set("X-Falafel-Route", token)
	req.Header.Set("X-0Spaggeties-Privacy-Core", privacycore.WireVersion)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected generic privacy mismatch 403, got %d", resp.StatusCode)
	}
	time.Sleep(50 * time.Millisecond)
	if accepts.Load() != 0 {
		t.Fatal("target was dialed while server-side Privacy Core was disabled")
	}
}

func TestServerStreamsToTarget(t *testing.T) {
	targetLn := startEchoTarget(t)
	defer targetLn.Close()
	host, port := splitAddr(t, targetLn.Addr().String())

	srv := newTestServer(t, true, port)
	httpSrv := httptest.NewServer(srv.Handler())
	defer httpSrv.Close()

	token := makeToken(t, host, port, "nonce-stream")
	req, _ := http.NewRequest(http.MethodPost, httpSrv.URL+"/stream", io.NopCloser(io.LimitReader(stringReader("hello"), 5)))
	req.Header.Set("X-Falafel-Route", token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("stream request: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	if string(body) != "hello" {
		t.Fatalf("expected echo hello, got %q", body)
	}
}

func TestServerEgressFailureBeforeStreamIsGeneric(t *testing.T) {
	srv := newTestServer(t, true, 1)
	httpSrv := httptest.NewServer(srv.Handler())
	defer httpSrv.Close()
	token := makeToken(t, "127.0.0.1", 1, "nonce-egress-fail")
	req, _ := http.NewRequest(http.MethodPost, httpSrv.URL+"/stream", nil)
	req.Header.Set("X-Falafel-Route", token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusBadGateway || string(body) != "not found\n" {
		t.Fatalf("expected generic bad gateway, got %d %q", resp.StatusCode, body)
	}
}

func TestServerStreamsWithPrivacyCoreEnabled(t *testing.T) {
	targetLn := startEchoTarget(t)
	defer targetLn.Close()
	host, port := splitAddr(t, targetLn.Addr().String())

	cfg := privacycore.DefaultConfig()
	cfg.Enabled = true
	cfg.Padding.Enabled = true
	cfg.Padding.MinPad = 8
	cfg.Padding.MaxPad = 8
	cfg.Padding.MaxOverheadRatio = 1
	var pads atomic.Int64
	srvCfg := serverConfigForTest(true, port)
	srvCfg.PrivacyCore = cfg
	srvCfg.PrivacySecret = []byte("privacy-secret")
	srvCfg.PrivacyFrameObserver = func(t privacycore.FrameType, _ int) {
		if t == privacycore.FramePAD {
			pads.Add(1)
		}
	}
	privacySrv, err := serverpkg.NewServer(srvCfg, []byte("secret"))
	if err != nil {
		t.Fatalf("new privacy server: %v", err)
	}
	httpSrv := httptest.NewServer(privacySrv.Handler())
	defer httpSrv.Close()
	parsed, _ := url.Parse(httpSrv.URL)
	dialer, err := cdnfinalizer.NewDialer(cdnfinalizer.Options{
		FinalizerID:   "finalizer-prod-1",
		Secret:        secrets.FromValue("FALAFEL_CDN_FINALIZER_SECRET", "secret"),
		KeyID:         "k1",
		TokenTTL:      30 * time.Second,
		ReplayWindow:  10 * time.Second,
		PoolCooldown:  100 * time.Millisecond,
		AllowedPorts:  []int{port},
		DenyPrivateIP: false,
		DenyLoopback:  false,
		DenyLinkLocal: false,
		PrivacyCore:   cfg,
		PrivacySecret: []byte("privacy-secret"),
		Endpoints: []cdnfinalizer.Endpoint{{
			Name:          "local",
			DialAddr:      parsed.Host,
			TLSServerName: parsed.Hostname(),
			HTTPAuthority: parsed.Host,
			StreamPath:    "/stream",
			UseHTTPS:      false,
			Enabled:       true,
		}},
	})
	if err != nil {
		t.Fatalf("new dialer: %v", err)
	}
	stream, err := dialer.DialStream(context.Background(), transport.Target{Host: host, Port: port})
	if err != nil {
		t.Fatalf("dial privacy stream: %v", err)
	}
	defer stream.Close()
	if _, err := stream.Write([]byte("privacy")); err != nil {
		t.Fatalf("write: %v", err)
	}
	if hc, ok := stream.(transport.HalfCloser); ok {
		_ = hc.CloseWrite()
	}
	body, err := io.ReadAll(stream)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if string(body) != "privacy" {
		t.Fatalf("expected privacy echo, got %q", string(body))
	}
	if pads.Load() == 0 {
		t.Fatal("expected server to observe and discard at least one PAD frame")
	}
}

func TestPrivacyCoreTimingAppliesToCDNFinalizerStream(t *testing.T) {
	targetLn, firstByteAt := startTimedEchoTarget(t)
	defer targetLn.Close()
	host, port := splitAddr(t, targetLn.Addr().String())
	cfg := privacycore.DefaultConfig()
	cfg.Enabled = true
	cfg.Timing.Enabled = true
	cfg.Timing.MinDelay = 25 * time.Millisecond
	cfg.Timing.MaxDelay = 35 * time.Millisecond
	srvCfg := serverConfigForTest(true, port)
	srvCfg.PrivacyCore = cfg
	srvCfg.PrivacySecret = []byte("privacy-secret")
	privacySrv, err := serverpkg.NewServer(srvCfg, []byte("secret"))
	if err != nil {
		t.Fatalf("new privacy server: %v", err)
	}
	httpSrv := httptest.NewServer(privacySrv.Handler())
	defer httpSrv.Close()
	parsed, _ := url.Parse(httpSrv.URL)
	dialer, err := cdnfinalizer.NewDialer(cdnfinalizer.Options{
		FinalizerID:   "finalizer-prod-1",
		Secret:        secrets.FromValue("FALAFEL_CDN_FINALIZER_SECRET", "secret"),
		KeyID:         "k1",
		TokenTTL:      30 * time.Second,
		ReplayWindow:  10 * time.Second,
		PoolCooldown:  100 * time.Millisecond,
		AllowedPorts:  []int{port},
		DenyPrivateIP: false,
		DenyLoopback:  false,
		DenyLinkLocal: false,
		PrivacyCore:   cfg,
		PrivacySecret: []byte("privacy-secret"),
		Endpoints: []cdnfinalizer.Endpoint{{
			Name:          "local",
			DialAddr:      parsed.Host,
			TLSServerName: parsed.Hostname(),
			HTTPAuthority: parsed.Host,
			StreamPath:    "/stream",
			UseHTTPS:      false,
			Enabled:       true,
		}},
	})
	if err != nil {
		t.Fatalf("new dialer: %v", err)
	}
	stream, err := dialer.DialStream(context.Background(), transport.Target{Host: host, Port: port})
	if err != nil {
		t.Fatalf("dial privacy stream: %v", err)
	}
	defer stream.Close()
	start := time.Now()
	if _, err := stream.Write([]byte("timing")); err != nil {
		t.Fatalf("write: %v", err)
	}
	if hc, ok := stream.(transport.HalfCloser); ok {
		_ = hc.CloseWrite()
	}
	select {
	case seen := <-firstByteAt:
		elapsed := seen.Sub(start)
		if elapsed < 20*time.Millisecond || elapsed > 500*time.Millisecond {
			t.Fatalf("expected timing delay within bounds, got %s", elapsed)
		}
	case <-time.After(time.Second):
		t.Fatal("target did not receive timed payload")
	}
}

func TestPrivacyCoreClientFailsWhenServerDoesNotAccept(t *testing.T) {
	targetLn := startEchoTarget(t)
	defer targetLn.Close()
	host, port := splitAddr(t, targetLn.Addr().String())
	srv := newTestServer(t, true, port)
	httpSrv := httptest.NewServer(srv.Handler())
	defer httpSrv.Close()
	req, _ := http.NewRequest(http.MethodPost, httpSrv.URL+"/stream", strings.NewReader(""))
	req.Header.Set("X-Falafel-Route", makeToken(t, host, port, "nonce-disabled-finalizer-old"))
	req.Header.Set("X-0Spaggeties-Privacy-Core", privacycore.WireVersion)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected privacy-enabled request to fail when server does not accept Privacy Core, got %d", resp.StatusCode)
	}
}

func newTestServer(t *testing.T, allowLocalTarget bool, extraPort int) *serverpkg.Server {
	t.Helper()
	cfg := serverConfigForTest(allowLocalTarget, extraPort)
	srv, err := serverpkg.NewServer(cfg, []byte("secret"))
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	return srv
}

func serverConfigForTest(allowLocalTarget bool, extraPort int) serverpkg.Config {
	allowPorts := []int{80, 443, 5222}
	if extraPort > 0 {
		allowPorts = append(allowPorts, extraPort)
	}
	cfg := serverpkg.Config{
		Server: serverpkg.ServerConfig{
			FinalizerID: "finalizer-prod-1",
			StreamPath:  "/stream",
			HealthPath:  "/health",
		},
		Auth: serverpkg.AuthConfig{
			KeyID:     "k1",
			TokenTTL:  30 * time.Second,
			ClockSkew: 5 * time.Second,
		},
		Replay: serverpkg.ReplayConfig{
			Enabled:    true,
			MaxEntries: 1000,
		},
		Policy: serverpkg.PolicyConfig{
			AllowPorts:        allowPorts,
			DenyPrivateRanges: !allowLocalTarget,
			DenyLoopback:      !allowLocalTarget,
			DenyLinkLocal:     !allowLocalTarget,
			DenyMulticast:     true,
		},
		Limits: serverpkg.LimitsConfig{
			MaxConcurrentSessions: 16,
			MaxSessionDuration:    10 * time.Second,
			DialTimeout:           2 * time.Second,
		},
	}
	return cfg
}

func makeToken(t *testing.T, host string, port int, nonce string) string {
	t.Helper()
	codec, err := cdnfinalizer.NewAuthCodec("k1", []byte("secret"), 30*time.Second, 5*time.Second, "finalizer-prod-1")
	if err != nil {
		t.Fatalf("new codec: %v", err)
	}
	token, err := codec.Seal(cdnfinalizer.RouteMeta{
		Version:     1,
		SessionID:   "s1",
		TargetHost:  host,
		TargetPort:  port,
		FinalizerID: "finalizer-prod-1",
		IssuedAt:    time.Now().Unix(),
		ExpiresAt:   time.Now().Add(10 * time.Second).Unix(),
		NonceID:     nonce,
	})
	if err != nil {
		t.Fatalf("seal token: %v", err)
	}
	return token
}

func TestServerKeyringOldOpenNewSeal(t *testing.T) {
	oldRing, err := sharedauth.NewSingleKeyring("k1", []byte("old-secret"))
	if err != nil {
		t.Fatal(err)
	}
	oldCodec, err := cdnfinalizer.NewAuthCodecWithKeyring(oldRing, 30*time.Second, 5*time.Second, "finalizer-prod-1", nil)
	if err != nil {
		t.Fatal(err)
	}
	oldToken, err := oldCodec.Seal(cdnfinalizer.RouteMeta{Version: 1, SessionID: "s-old", TargetHost: "127.0.0.1", TargetPort: 443, IssuedAt: time.Now().Unix(), ExpiresAt: time.Now().Add(30 * time.Second).Unix(), NonceID: "old-nonce"})
	if err != nil {
		t.Fatal(err)
	}
	keyring, err := sharedauth.NewKeyring("k2", []sharedauth.Key{
		{ID: "k1", Material: []byte("old-secret"), Usage: []string{sharedauth.KeyUsageOpen}},
		{ID: "k2", Material: []byte("new-secret"), Usage: []string{sharedauth.KeyUsageSeal, sharedauth.KeyUsageOpen}},
	})
	if err != nil {
		t.Fatal(err)
	}
	codec, err := cdnfinalizer.NewAuthCodecWithKeyring(keyring, 30*time.Second, 5*time.Second, "finalizer-prod-1", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := codec.Open(oldToken); err != nil {
		t.Fatalf("old open key should open: %v", err)
	}
	newToken, err := codec.Seal(cdnfinalizer.RouteMeta{Version: 1, SessionID: "s-new", TargetHost: "127.0.0.1", TargetPort: 443, IssuedAt: time.Now().Unix(), ExpiresAt: time.Now().Add(30 * time.Second).Unix(), NonceID: "new-nonce"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := oldCodec.Open(newToken); err == nil {
		t.Fatal("old single-key codec must not open new active key token")
	}
}

func startEchoTarget(t *testing.T) net.Listener {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen target: %v", err)
	}
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				_, _ = io.Copy(c, c)
			}(conn)
		}
	}()
	return ln
}

func startCountingTarget(t *testing.T) (net.Listener, *atomic.Int64) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen target: %v", err)
	}
	var accepts atomic.Int64
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			accepts.Add(1)
			_ = conn.Close()
		}
	}()
	return ln, &accepts
}

func startTimedEchoTarget(t *testing.T) (net.Listener, <-chan time.Time) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen target: %v", err)
	}
	firstByteAt := make(chan time.Time, 1)
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				buf := make([]byte, 1024)
				first := true
				for {
					n, err := c.Read(buf)
					if n > 0 {
						if first {
							first = false
							firstByteAt <- time.Now()
						}
						_, _ = c.Write(buf[:n])
					}
					if err != nil {
						return
					}
				}
			}(conn)
		}
	}()
	return ln, firstByteAt
}

func splitAddr(t *testing.T, addr string) (string, int) {
	t.Helper()
	host, portRaw, err := net.SplitHostPort(addr)
	if err != nil {
		t.Fatalf("split addr: %v", err)
	}
	port, err := strconv.Atoi(portRaw)
	if err != nil {
		t.Fatalf("parse port: %v", err)
	}
	return host, port
}

type zeroReader struct{}

func (zeroReader) Read(_ []byte) (int, error) { return 0, io.EOF }

type stringReader string

func (s stringReader) Read(p []byte) (int, error) {
	if len(s) == 0 {
		return 0, io.EOF
	}
	n := copy(p, []byte(s))
	return n, io.EOF
}
