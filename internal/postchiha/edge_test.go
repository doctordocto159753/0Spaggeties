package postchiha_test

import (
	"errors"
	"testing"

	"falafel/internal/postchiha"
)

func TestSelectEdge_PicksPrimaryForStateful(t *testing.T) {
	edges := []postchiha.EdgeCapabilities{
		{
			Name: "cf", Role: "primary", SupportsLongStream: true, AllowStateful: true, Enabled: true, Weight: 100,
		},
		{
			Name: "vercel", Role: "fallback", SupportsLongStream: false, AllowStateful: false, Enabled: true, Weight: 10,
		},
	}
	got, err := postchiha.SelectEdge(edges, postchiha.TrafficStateful, false)
	if err != nil {
		t.Fatalf("select: %v", err)
	}
	if got.Name != "cf" {
		t.Fatalf("expected cf, got %q", got.Name)
	}
}

func TestSelectEdge_NeverPicksIncompatibleForStateful(t *testing.T) {
	edges := []postchiha.EdgeCapabilities{
		{
			Name: "vercel", Role: "primary", SupportsLongStream: false, AllowStateful: false, Enabled: true,
		},
	}
	_, err := postchiha.SelectEdge(edges, postchiha.TrafficStateful, false)
	if !errors.Is(err, postchiha.ErrNoCompatibleEdge) {
		t.Fatalf("expected ErrNoCompatibleEdge, got %v", err)
	}
}

func TestSelectEdge_LabExcludedWithoutOptIn(t *testing.T) {
	edges := []postchiha.EdgeCapabilities{
		{
			Name: "lab", Role: "lab", SupportsLongStream: true, AllowStateful: true, Enabled: true,
		},
	}
	if _, err := postchiha.SelectEdge(edges, postchiha.TrafficStateful, false); err == nil {
		t.Fatal("expected lab edge to be excluded by default")
	}
	if _, err := postchiha.SelectEdge(edges, postchiha.TrafficStateful, true); err != nil {
		t.Fatalf("expected lab opt-in to succeed, got %v", err)
	}
}

func TestSelectEdge_DisabledIgnored(t *testing.T) {
	edges := []postchiha.EdgeCapabilities{
		{
			Name: "off", Role: "primary", SupportsLongStream: true, AllowStateful: true, Enabled: false,
		},
		{
			Name: "on", Role: "fallback", SupportsLongStream: true, AllowStateful: true, Enabled: true,
		},
	}
	got, err := postchiha.SelectEdge(edges, postchiha.TrafficStateful, false)
	if err != nil {
		t.Fatalf("select: %v", err)
	}
	if got.Name != "on" {
		t.Fatalf("expected on, got %q", got.Name)
	}
}

func TestSelectEdge_StableOrderForEqualScores(t *testing.T) {
	edges := []postchiha.EdgeCapabilities{
		{Name: "b", Role: "primary", SupportsLongStream: true, AllowStateful: true, Enabled: true, Weight: 10},
		{Name: "a", Role: "primary", SupportsLongStream: true, AllowStateful: true, Enabled: true, Weight: 10},
	}
	got, err := postchiha.SelectEdge(edges, postchiha.TrafficStateful, false)
	if err != nil {
		t.Fatalf("select: %v", err)
	}
	// Tie-break by name asc.
	if got.Name != "a" {
		t.Fatalf("expected stable tie-break to pick 'a', got %q", got.Name)
	}
}
