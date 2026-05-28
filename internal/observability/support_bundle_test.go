package observability_test

import (
	"archive/zip"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"falafel/internal/observability"
)

func TestWriteSupportBundle(t *testing.T) {
	dir := t.TempDir()
	path, err := observability.WriteSupportBundle(dir, observability.BundleInput{
		Status: observability.RuntimeStatus{
			State: observability.RuntimeStateReady,
		},
		Events: []observability.Event{
			observability.NewEvent(observability.LevelInfo, "runtime", "runtime.started", "ok", nil),
		},
		Metrics: observability.MetricSnapshot{},
	})
	if err != nil {
		t.Fatalf("bundle: %v", err)
	}
	if filepath.Dir(path) != dir {
		t.Fatalf("expected bundle under %s, got %s", dir, path)
	}
	if !strings.Contains(filepath.Base(path), "0spaggeties-support-") {
		t.Fatalf("expected 0spaggeties bundle prefix, got %s", filepath.Base(path))
	}
	zr, err := zip.OpenReader(path)
	if err != nil {
		t.Fatalf("open zip: %v", err)
	}
	defer zr.Close()
	if len(zr.File) == 0 {
		t.Fatal("expected files in bundle")
	}
	_, err = os.Stat(path)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
}

func TestWriteSupportBundleSanitizesUnsafeConfig(t *testing.T) {
	dir := t.TempDir()
	path, err := observability.WriteSupportBundle(dir, observability.BundleInput{
		Config: map[string]any{
			"secret_env":             "REAL_SECRET",
			"token":                  "abcd",
			"target_host":            "api.telegram.org",
			"deployment_id":          "AKfycbx1234567890",
			"endpoint_url":           "https://edge.example.com/stream?token=abc",
			"ech_config_list_base64": "AAQBAgM=",
			"ca_private_key":         "-----BEGIN PRIVATE KEY-----",
			"normal_message":         "runtime started",
			"nested_sensitive":       map[string]any{"password": "123456"},
		},
	})
	if err != nil {
		t.Fatalf("bundle: %v", err)
	}
	zr, err := zip.OpenReader(path)
	if err != nil {
		t.Fatalf("open zip: %v", err)
	}
	defer zr.Close()
	var cfgFile *zip.File
	for _, f := range zr.File {
		if f.Name == "config.sanitized.json" {
			cfgFile = f
			break
		}
	}
	if cfgFile == nil {
		t.Fatal("expected config.sanitized.json in bundle")
	}
	rc, err := cfgFile.Open()
	if err != nil {
		t.Fatalf("open config: %v", err)
	}
	defer rc.Close()
	var payload map[string]any
	if err := json.NewDecoder(rc).Decode(&payload); err != nil {
		t.Fatalf("decode config: %v", err)
	}
	assertMissing(t, payload, "secret_env")
	assertMissing(t, payload, "token")
	assertNotEqual(t, payload["target_host"], "api.telegram.org")
	assertNotEqual(t, payload["deployment_id"], "AKfycbx1234567890")
	assertNotEqual(t, payload["endpoint_url"], "https://edge.example.com/stream?token=abc")
	assertMissing(t, payload, "ech_config_list_base64")
	assertMissing(t, payload, "ca_private_key")
	nested, _ := payload["nested_sensitive"].(map[string]any)
	assertMissing(t, nested, "password")
}

func assertNotEqual(t *testing.T, got, forbidden any) {
	t.Helper()
	if got == forbidden {
		t.Fatalf("unexpected unsafe value %v", forbidden)
	}
}

func assertMissing(t *testing.T, payload map[string]any, key string) {
	t.Helper()
	if _, ok := payload[key]; ok {
		t.Fatalf("expected key %q to be excluded", key)
	}
}
