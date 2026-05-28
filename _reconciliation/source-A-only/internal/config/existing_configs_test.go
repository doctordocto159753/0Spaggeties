package config_test

import (
	"path/filepath"
	"testing"

	"falafel/internal/config"
)

func TestLoadExistingFalafelConfigs(t *testing.T) {
	for _, name := range []string{
		"national_server.yaml",
		"postchiha.yaml",
		"reality_server.yaml",
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join("..", "..", "configs", name)
			if _, err := config.Load(path); err != nil {
				t.Fatalf("load failed: %v", err)
			}
		})
	}
}
