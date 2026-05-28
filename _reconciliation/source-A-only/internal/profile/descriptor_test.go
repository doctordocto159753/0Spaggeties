package profile_test

import (
	"testing"

	"falafel/internal/config"
	"falafel/internal/profile"
)

func TestDescriptorsCoverAllSupportedProfiles(t *testing.T) {
	seen := map[config.ProfileName]bool{}
	for _, d := range profile.Descriptors() {
		seen[d.Name] = true
	}
	for _, name := range config.SupportedProfiles() {
		if !seen[name] {
			t.Fatalf("missing descriptor for %s", name)
		}
	}
}
