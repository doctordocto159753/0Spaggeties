package gui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"falafel/internal/config"
)

func TestWebAPIConfigGETSanitizesUnsafeValues(t *testing.T) {
	web, err := NewWebServer(WebServerOptions{Controller: NewController(nil), ConfigPath: filepath.Join(t.TempDir(), "config.yaml"), Token: "test-token"})
	if err != nil {
		t.Fatal(err)
	}
	web.cfg = config.AppConfig{
		ActiveProfile: "mhr_bridge",
		Base: config.BaseConfig{
			ListenHost:  "127.0.0.1",
			ListenPort:  10808,
			SOCKS5:      config.SOCKS5{PasswordEnv: "raw-password-value"},
			HTTPConnect: config.HTTPConnect{},
		},
		Profiles: config.ProfilesConfig{
			MHRBridge: config.MHRBridgeProfile{
				Base: config.MHRBridgeBase{
					AuthKeyEnv:      "not an env var",
					WorkerSecretEnv: "MHR_WORKER_SECRET",
				},
			},
		},
	}
	srv := httptest.NewServer(web.Handler())
	defer srv.Close()

	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/api/config", nil)
	req.Header.Set("X-0Spaggeties-UI-Token", "test-token")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d", resp.StatusCode)
	}
	var body map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	encoded, _ := json.Marshal(body)
	text := string(encoded)
	for _, forbidden := range []string{"raw-password-value", "not an env var"} {
		if strings.Contains(text, forbidden) {
			t.Fatalf("config endpoint leaked unsafe value %q in %s", forbidden, text)
		}
	}
	if !strings.Contains(text, "MHR_WORKER_SECRET") {
		t.Fatalf("safe env-var reference should remain visible: %s", text)
	}
}
