package config_test

import (
	"strings"
	"testing"

	"falafel/internal/config"
)

func TestParse_RejectsAllListenersDisabled(t *testing.T) {
	yaml := strings.Replace(baseNational, "listen_port: 10808", "listen_port: 10808\n  http_connect:\n    enabled: false\n  socks5:\n    enabled: false", 1)
	if _, err := config.Parse([]byte(yaml)); err == nil {
		t.Fatal("expected config with all listeners disabled to be rejected")
	}
}

func TestParse_AcceptsSOCKS5OnlyListener(t *testing.T) {
	yaml := strings.Replace(baseNational, "listen_port: 10808", "listen_port: 10808\n  http_connect:\n    enabled: false\n  socks5:\n    enabled: true\n    host: 127.0.0.1\n    port: 10809\n    auth_mode: none", 1)
	if _, err := config.Parse([]byte(yaml)); err != nil {
		t.Fatalf("expected socks5-only listener config to pass: %v", err)
	}
}

func TestParse_RejectsSOCKS5PasswordModeWithoutEnvNames(t *testing.T) {
	yaml := strings.Replace(baseNational, "listen_port: 10808", "listen_port: 10808\n  socks5:\n    enabled: true\n    auth_mode: password", 1)
	if _, err := config.Parse([]byte(yaml)); err == nil {
		t.Fatal("expected missing socks5 username/password env names to fail")
	}
}
