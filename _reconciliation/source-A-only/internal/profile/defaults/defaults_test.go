package defaults_test

import (
	"context"
	"strings"
	"testing"

	"falafel/internal/config"
	"falafel/internal/logging"
	"falafel/internal/profile"
	"falafel/internal/profile/defaults"
)

func TestNewRegistryRegistersKnownProfiles(t *testing.T) {
	r, err := defaults.NewRegistry()
	if err != nil {
		t.Fatalf("new registry: %v", err)
	}
	for _, name := range []config.ProfileName{
		config.ProfileNational,
		config.ProfilePostchi,
		config.ProfileReality,
		config.ProfileMHRBridge,
		config.ProfileCDNFinalizer,
	} {
		_, err := r.Build(context.Background(), name, profile.BuildDeps{
			Config: &config.AppConfig{},
			Logger: logging.New("test", logging.LevelInfo, false, nil),
		})
		if err != nil && strings.Contains(err.Error(), "unknown profile factory") {
			t.Fatalf("missing factory for %s", name)
		}
	}
}
