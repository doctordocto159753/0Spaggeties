package config_test

import (
	"reflect"
	"testing"

	"falafel/internal/config"
)

func TestNormalizeScriptIDs(t *testing.T) {
	got := config.NormalizeScriptIDs("a", []string{"a", "b", "", "b"})
	want := []string{"a", "b"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("want %v got %v", want, got)
	}
}

func TestNormalizeFrontDomains(t *testing.T) {
	got := config.NormalizeFrontDomains("", nil)
	if len(got) != 1 || got[0] == "" {
		t.Fatalf("expected default front domain, got %v", got)
	}
}

func TestNormalizeGoogleIPs(t *testing.T) {
	got := config.NormalizeGoogleIPs("1.1.1.1", []string{"1.1.1.1", "8.8.8.8"})
	want := []string{"1.1.1.1", "8.8.8.8"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("want %v got %v", want, got)
	}
}
