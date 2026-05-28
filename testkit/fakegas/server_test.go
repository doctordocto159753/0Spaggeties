package fakegas

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestFakeGASProductionStyleTicket(t *testing.T) {
	srv := New()
	defer srv.Close()
	resp := post(t, srv.URL(), map[string]any{
		"auth_key":    "gas-auth",
		"target_host": "example.com",
		"target_port": 443,
		"mode":        "bootstrap_worker",
	})
	if resp["ticket"] == "" {
		t.Fatalf("missing ticket: %#v", resp)
	}
	parts := strings.Split(resp["ticket"].(string), ".")
	if len(parts) != 2 {
		t.Fatalf("ticket shape mismatch: %q", resp["ticket"])
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		t.Fatal(err)
	}
	var claims map[string]any
	if err := json.Unmarshal(payload, &claims); err != nil {
		t.Fatal(err)
	}
	if claims["audience"] != "mhr-worker" || claims["mode"] != "bootstrap_worker" {
		t.Fatalf("unexpected claims: %#v", claims)
	}
}

func TestFakeGASRejectsAuthModeAndTarget(t *testing.T) {
	srv := New()
	defer srv.Close()
	for _, payload := range []map[string]any{
		{"auth_key": "bad", "target_host": "example.com", "target_port": 443, "mode": "bootstrap_worker"},
		{"auth_key": "gas-auth", "target_host": "example.com", "target_port": 443, "mode": "legacy_gas_json"},
		{"auth_key": "gas-auth", "target_host": "127.0.0.1", "target_port": 443, "mode": "bootstrap_worker"},
	} {
		body, _ := json.Marshal(payload)
		resp, err := http.Post(srv.URL(), "application/json", bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode < 400 {
			t.Fatalf("expected rejection for %#v, got %d", payload, resp.StatusCode)
		}
	}
}

func post(t *testing.T, url string, payload map[string]any) map[string]any {
	t.Helper()
	body, _ := json.Marshal(payload)
	resp, err := http.Post(url, "application/json", bytes.NewReader(body))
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
