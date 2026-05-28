package config_test

import (
	"strings"
	"testing"

	"falafel/internal/config"
)

func TestParse_RejectsPublicSOCKS5BindWhenNotAllowed(t *testing.T) {
	yaml := strings.Replace(baseNational, "listen_port: 10808", "listen_port: 10808\n  socks5_enabled: true\n  socks5_host: 0.0.0.0\n  socks5_port: 10880", 1)
	_, err := config.Parse([]byte(yaml))
	if err == nil {
		t.Fatal("expected public socks5 bind to be rejected")
	}
}

func TestParse_AllowsSOCKS5WhenPublicBindOptedIn(t *testing.T) {
	yaml := strings.Replace(baseNational, "listen_port: 10808", "listen_port: 10808\n  public_bind_allowed: true\n  socks5_enabled: true\n  socks5_host: 0.0.0.0\n  socks5_port: 10880", 1)
	if _, err := config.Parse([]byte(yaml)); err != nil {
		t.Fatalf("expected socks5 config to parse: %v", err)
	}
}
