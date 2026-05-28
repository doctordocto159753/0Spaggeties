package gui_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"falafel/internal/config"
	"falafel/internal/gui"
	"falafel/internal/observability"
	"gopkg.in/yaml.v3"
)

func TestWebAPIStatusEventsProfilesAndRuntimeControls(t *testing.T) {
	rt := &fakeRuntime{
		status: observability.RuntimeStatus{
			State:         observability.RuntimeStateReady,
			ActiveProfile: "cdn_finalizer",
			ListenAddrs: []observability.ListenerStatus{
				{Name: "http_connect", Addr: "127.0.0.1:10808"},
				{Name: "socks5", Addr: "127.0.0.1:10809"},
			},
			ProfileHealth: observability.Health{Component: "profile.cdn_finalizer", State: observability.HealthReady},
			Counters:      observability.RuntimeCounters{ActiveStreams: 1, BytesUp: 10, BytesDown: 20},
		},
		events: []observability.Event{
			observability.NewEvent(observability.LevelInfo, "runtime", "runtime.ready", "gateway listening token=secret", map[string]string{"target_host": "example.com"}),
		},
	}
	path := filepath.Join(t.TempDir(), "config.yaml")
	c := gui.NewController(rt)
	web, err := gui.NewWebServer(gui.WebServerOptions{Controller: c, ConfigPath: path, Token: "test-token"})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(web.Handler())
	defer srv.Close()

	status := getJSON(t, srv.URL+"/api/status", "test-token")
	if status["state"] != "ready" || status["http_proxy"] != "127.0.0.1:10808" {
		t.Fatalf("bad status: %#v", status)
	}
	events := getJSON(t, srv.URL+"/api/events", "test-token")
	if strings.Contains(mustJSON(events), "secret") || strings.Contains(mustJSON(events), "example.com") {
		t.Fatalf("events leaked sensitive data: %s", mustJSON(events))
	}
	profiles := getJSON(t, srv.URL+"/api/profiles", "test-token")
	if !strings.Contains(mustJSON(profiles), "mhr_bridge") {
		t.Fatalf("profiles missing mhr_bridge: %s", mustJSON(profiles))
	}

	cfg := validNationalConfig()
	postJSON(t, srv.URL+"/api/config", "test-token", map[string]any{"config": configMap(t, cfg)}, http.StatusOK)
	postJSON(t, srv.URL+"/api/start", "test-token", map[string]any{}, http.StatusOK)
	postJSON(t, srv.URL+"/api/stop", "test-token", map[string]any{}, http.StatusOK)
	if rt.startCount != 1 || rt.stopCount != 1 {
		t.Fatalf("runtime calls mismatch start=%d stop=%d", rt.startCount, rt.stopCount)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("expected saved config: %v", err)
	}
}

func TestWebAPIRejectsMissingTokenAndInvalidConfigDisablesStart(t *testing.T) {
	rt := &fakeRuntime{}
	web, err := gui.NewWebServer(gui.WebServerOptions{Controller: gui.NewController(rt), ConfigPath: filepath.Join(t.TempDir(), "config.yaml"), Token: "test-token"})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(web.Handler())
	defer srv.Close()
	resp, err := http.Get(srv.URL + "/api/status")
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected unauthorized, got %d", resp.StatusCode)
	}
	bad := validNationalConfig()
	bad.Base.ListenPort = -1
	postJSON(t, srv.URL+"/api/validate", "test-token", map[string]any{"config": configMap(t, bad)}, http.StatusOK)
	postJSON(t, srv.URL+"/api/config", "test-token", map[string]any{"config": configMap(t, bad)}, http.StatusBadRequest)
	postJSON(t, srv.URL+"/api/restart", "test-token", map[string]any{}, http.StatusBadRequest)
	if rt.startCount != 0 {
		t.Fatalf("restart bypassed validation and started runtime %d times", rt.startCount)
	}
}

func TestFrontendContainsRequiredMVPBehavior(t *testing.T) {
	body, err := os.ReadFile(filepath.Join("web", "app.js"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(body)
	for _, want := range []string{"legacy_gas_json (unsupported)", "direct_google (unsupported)", "public_socks5_without_auth", "active_profile", "/api/start", "/api/stop"} {
		if !strings.Contains(text, want) {
			t.Fatalf("frontend missing %q", want)
		}
	}
}

func validNationalConfig() config.AppConfig {
	return config.AppConfig{
		ActiveProfile: "national_server",
		Base: config.BaseConfig{
			ListenHost:        "127.0.0.1",
			ListenPort:        10808,
			PublicBindAllowed: false,
			LogLevel:          "info",
			LogFormat:         "text",
			MaxConnections:    256,
			ShutdownGrace:     10 * time.Second,
			ConnectionIdle:    90 * time.Second,
		},
		Profiles: config.ProfilesConfig{
			National: config.NationalProfile{
				Base: config.NationalBase{
					SecretEnv: "OSPAGGETIES_SECRET",
					Workers: []config.WorkerConfig{{
						Name:    "w1",
						EdgeURL: "https://edge.example/stream",
						Weight:  100,
					}},
				},
			},
		},
	}
}

func configMap(t *testing.T, cfg config.AppConfig) map[string]any {
	t.Helper()
	data, err := yaml.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	if err := yaml.Unmarshal(data, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func getJSON(t *testing.T, url, token string) map[string]any {
	t.Helper()
	req, _ := http.NewRequest(http.MethodGet, url, nil)
	req.Header.Set("X-0Spaggeties-UI-Token", token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d", resp.StatusCode)
	}
	var out map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	return out
}

func postJSON(t *testing.T, url, token string, payload any, wantStatus int) map[string]any {
	t.Helper()
	data, _ := json.Marshal(payload)
	req, _ := http.NewRequest(http.MethodPost, url, bytes.NewReader(data))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-0Spaggeties-UI-Token", token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != wantStatus {
		t.Fatalf("status %d want %d", resp.StatusCode, wantStatus)
	}
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return out
}

func mustJSON(v any) string {
	data, _ := json.Marshal(v)
	return string(data)
}
