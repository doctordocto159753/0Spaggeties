package config_test

import (
	"errors"
	"testing"

	"falafel/internal/config"
)

func TestNormalizeNationalWorkerEndpoint_IPDial_WithTLSSNIAndAuthority(t *testing.T) {
	w := config.WorkerConfig{
		Name:          "edge",
		DialAddr:      "198.51.100.10:443",
		TLSServerName: "front.example.net",
		HTTPAuthority: "front.example.net",
		StreamPath:    "/stream",
	}
	ep, err := config.NormalizeNationalWorkerEndpoint(&w, false, false)
	if err != nil {
		t.Fatalf("got err: %v", err)
	}
	if ep.DialAddr != "198.51.100.10:443" {
		t.Fatalf("dial addr: got %q", ep.DialAddr)
	}
	if ep.TLSServerName != "front.example.net" || ep.HTTPAuthority != "front.example.net" {
		t.Fatalf("tls/name: %+v", ep)
	}
	if ep.StreamPath != "/stream" || !ep.UseHTTPS || ep.TLSSkipVerify {
		t.Fatalf("unexpected: %+v", ep)
	}
}

func TestNormalizeNationalWorkerEndpoint_SeparateSNIAndHTTPAuthority(t *testing.T) {
	w := config.WorkerConfig{
		Name:          "w",
		EdgeURL:       "https://shared-cdn.example:443/oldpath",
		TLSServerName: "tls-only.example",
		HTTPAuthority: "host-header.example",
	}
	ep, err := config.NormalizeNationalWorkerEndpoint(&w, false, false)
	if err != nil {
		t.Fatal(err)
	}
	if ep.TLSServerName != "tls-only.example" || ep.HTTPAuthority != "host-header.example" {
		t.Fatalf("%+v", ep)
	}
}

func TestNormalizeNationalWorkerEndpoint_IPDial_MissingTLSNameFails(t *testing.T) {
	w := config.WorkerConfig{
		Name:          "bad",
		DialAddr:      "198.51.100.22:443",
		HTTPAuthority: "authority.example",
		StreamPath:    "/stream",
	}
	_, err := config.NormalizeNationalWorkerEndpoint(&w, false, false)
	if err == nil {
		t.Fatal("expected error for IP dial without tls_server_name")
	}
	if !errors.Is(err, config.ErrWorkerMissingTLSServerName) {
		t.Fatalf("want ErrWorkerMissingTLSServerName, got %v", err)
	}
}

func TestNormalizeNationalWorkerEndpoint_EdgeURLConvenience(t *testing.T) {
	w := config.WorkerConfig{Name: "w", EdgeURL: "https://cf.example/stream-path"}
	ep, err := config.NormalizeNationalWorkerEndpoint(&w, false, false)
	if err != nil {
		t.Fatal(err)
	}
	if ep.DialAddr != "cf.example:443" {
		t.Fatalf("dial: %q", ep.DialAddr)
	}
	if ep.TLSServerName != "cf.example" || ep.HTTPAuthority != "cf.example" {
		t.Fatalf("names: %+v", ep)
	}
	if ep.StreamPath != "/stream-path" {
		t.Fatalf("path: %q", ep.StreamPath)
	}
}

func TestNormalizeNationalWorkerEndpoint_ProductionTlsSkipFails(t *testing.T) {
	w := config.WorkerConfig{
		Name:          "bad",
		EdgeURL:       "https://a/stream",
		TLSSkipVerify: true,
	}
	_, err := config.NormalizeNationalWorkerEndpoint(&w, false, false)
	if err == nil {
		t.Fatal("expected tls_skip_verify to be rejected unless test allow flag")
	}
	if !errors.Is(err, config.ErrWorkerProductionTLSInsecure) {
		t.Fatalf("got %v", err)
	}
}

func TestNormalizePostchiWorkerEndpoint_FromURL(t *testing.T) {
	pw := config.PostchiWorkerConfig{Name: "p", URL: "https://postchi.example/path"}
	ep, err := config.NormalizePostchiWorkerEndpoint(&pw, false, false)
	if err != nil {
		t.Fatal(err)
	}
	if ep.DialAddr != "postchi.example:443" || ep.StreamPath != "/path" {
		t.Fatalf("%+v", ep)
	}
}

func TestNormalizeEdgeWorkerEndpoint_FromEdgeURL(t *testing.T) {
	e := config.EdgeWorkerConfig{Name: "e", EdgeURL: "https://edge.example/long"}
	ep, err := config.NormalizeEdgeWorkerEndpoint(&e, false, false)
	if err != nil {
		t.Fatal(err)
	}
	if ep.DialAddr != "edge.example:443" || ep.StreamPath != "/long" {
		t.Fatalf("%+v", ep)
	}
}
