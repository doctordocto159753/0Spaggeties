package mhrbridge

import (
	"context"
	"testing"

	"falafel/internal/transport"
)

func TestRouterDirectGoogleForGoogleHost(t *testing.T) {
	router := NewRouter(ModeDirectGoogle, NewClassifier(nil), HostPolicy{})
	decision, err := router.Route(context.Background(), transport.Target{Host: "www.google.com", Port: 443})
	if err != nil {
		t.Fatalf("route error: %v", err)
	}
	if decision.Path != PathDirectGoogle {
		t.Fatalf("expected direct google path, got %s", decision.Path)
	}
}

func TestRouterLegacyRejectsOpaque(t *testing.T) {
	router := NewRouter(ModeLegacyGASJSON, NewClassifier(nil), HostPolicy{})
	decision, err := router.Route(context.Background(), transport.Target{Host: "example.com", Port: 5222})
	if err != nil {
		t.Fatalf("route error: %v", err)
	}
	if decision.Path != PathUnsupportedOpaque {
		t.Fatalf("expected opaque path, got %s", decision.Path)
	}
}

