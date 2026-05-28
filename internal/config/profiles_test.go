package config_test

import (
	"strings"
	"testing"

	"falafel/internal/config"
)

func TestParseProfile_Supported(t *testing.T) {
	for _, name := range []config.ProfileName{
		config.ProfileNational,
		config.ProfileReality,
		config.ProfilePostchi,
		config.ProfileMHRBridge,
		config.ProfileCDNFinalizer,
	} {
		got, err := config.ParseProfile(string(name))
		if err != nil {
			t.Fatalf("expected %q to parse, got %v", name, err)
		}
		if got != name {
			t.Fatalf("expected %q, got %q", name, got)
		}
	}
}

func TestParseProfile_RejectsDeprecated(t *testing.T) {
	for _, name := range []string{"local", "foreign_server", "foreign", "reality"} {
		if _, err := config.ParseProfile(name); err == nil {
			t.Fatalf("expected %q to be rejected", name)
		}
	}
}

func TestParseProfile_RejectsEmptyAndUnknown(t *testing.T) {
	if _, err := config.ParseProfile(""); err == nil {
		t.Fatal("expected empty profile to fail")
	}
	if _, err := config.ParseProfile("global_relay"); err == nil {
		t.Fatal("expected unknown profile to fail")
	}
}

func TestParseProfile_ErrorMessageNamesOnlyInvalid(t *testing.T) {
	_, err := config.ParseProfile("local")
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), `"local"`) {
		t.Fatalf("error should mention only the invalid profile, got %q", err)
	}
}
