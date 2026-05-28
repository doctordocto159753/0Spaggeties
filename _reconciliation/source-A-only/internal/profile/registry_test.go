package profile_test

import (
	"context"
	"errors"
	"testing"

	"falafel/internal/config"
	"falafel/internal/profile"
)

type fakeFactory struct{ name config.ProfileName }

func (f fakeFactory) Name() config.ProfileName { return f.name }
func (f fakeFactory) Build(context.Context, profile.BuildDeps) (profile.Runtime, error) {
	return nil, errors.New("test")
}

func TestRegistryRejectsDuplicateFactory(t *testing.T) {
	r := profile.NewRegistry()
	if err := r.Register(fakeFactory{name: config.ProfileNational}); err != nil {
		t.Fatalf("first register failed: %v", err)
	}
	if err := r.Register(fakeFactory{name: config.ProfileNational}); err == nil {
		t.Fatal("expected duplicate register failure")
	}
}

func TestRegistryRejectsUnknownProfile(t *testing.T) {
	r := profile.NewRegistry()
	if _, err := r.Build(context.Background(), "missing", profile.BuildDeps{}); err == nil {
		t.Fatal("expected unknown profile error")
	}
}
