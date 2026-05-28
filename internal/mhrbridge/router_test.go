package mhrbridge_test

import (
	"context"
	"testing"

	"falafel/internal/config"
	"falafel/internal/mhrbridge"
	"falafel/internal/transport"
)

func TestRouterDirectGoogleForGoogleHost(t *testing.T) {
	r := mhrbridge.NewRouter(config.MHRModeDirectGoogle, mhrbridge.NewClassifier(nil, true, true))
	decision, err := r.Route(context.Background(), transport.Target{Host: "www.youtube.com", Port: 443})
	if err != nil {
		t.Fatalf("route: %v", err)
	}
	if decision.Path != mhrbridge.PathDirectGoogle {
		t.Fatalf("expected direct_google, got %q", decision.Path)
	}
}

func TestRouterLegacyOpaqueDenied(t *testing.T) {
	r := mhrbridge.NewRouter(config.MHRModeLegacyGASJSON, mhrbridge.NewClassifier(nil, true, true))
	decision, err := r.Route(context.Background(), transport.Target{Host: "example.com", Port: 5222})
	if err != nil {
		t.Fatalf("route: %v", err)
	}
	if decision.Path != mhrbridge.PathUnsupportedOpaque {
		t.Fatalf("expected unsupported_opaque, got %q", decision.Path)
	}
}
