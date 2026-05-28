package cdnfinalizer_test

import (
	"context"
	"encoding/base64"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"falafel/internal/cdnfinalizer"
	"falafel/internal/ech"
	"falafel/internal/secrets"
	"falafel/internal/transport"
)

func TestDialerOpensStreamAndEchoes(t *testing.T) {
	var gotRoute string
	var gotTargetHost string
	var gotTargetPort string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotRoute = r.Header.Get("X-Falafel-Route")
		gotTargetHost = r.Header.Get("X-Falafel-Target-Host")
		gotTargetPort = r.Header.Get("X-Falafel-Target-Port")
		if gotRoute == "" {
			http.Error(w, "missing route", http.StatusUnauthorized)
			return
		}
		if err := http.NewResponseController(w).EnableFullDuplex(); err != nil {
			http.Error(w, "no duplex", http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusOK)
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		_, _ = io.Copy(w, r.Body)
	}))
	defer server.Close()

	parsed, _ := url.Parse(server.URL)
	endpoint := cdnfinalizer.Endpoint{
		Name:          "ep1",
		DialAddr:      parsed.Host,
		TLSServerName: parsed.Hostname(),
		HTTPAuthority: parsed.Host,
		StreamPath:    "/",
		UseHTTPS:      false,
		Enabled:       true,
	}
	dialer, err := cdnfinalizer.NewDialer(cdnfinalizer.Options{
		FinalizerID:   "finalizer-prod-1",
		Secret:        secrets.FromValue("FALAFEL_CDN_FINALIZER_SECRET", "secret"),
		KeyID:         "k1",
		TokenTTL:      30 * time.Second,
		ReplayWindow:  10 * time.Second,
		PoolCooldown:  100 * time.Millisecond,
		AllowedPorts:  []int{443},
		DenyPrivateIP: false,
		DenyLoopback:  false,
		DenyLinkLocal: false,
		Endpoints:     []cdnfinalizer.Endpoint{endpoint},
	})
	if err != nil {
		t.Fatalf("new dialer: %v", err)
	}
	stream, err := dialer.DialStream(context.Background(), transport.Target{Host: "example.com", Port: 443})
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer stream.Close()
	if _, err := stream.Write([]byte("ping")); err != nil {
		t.Fatalf("write: %v", err)
	}
	if hc, ok := stream.(transport.HalfCloser); ok {
		_ = hc.CloseWrite()
	}
	data, err := io.ReadAll(stream)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if string(data) != "ping" {
		t.Fatalf("expected echo ping, got %q", data)
	}
	if gotRoute == "" {
		t.Fatal("expected route header to be sent")
	}
	if gotTargetHost != "" {
		t.Fatalf("expected no plaintext target host header, got %q", gotTargetHost)
	}
	if gotTargetPort != "" {
		t.Fatalf("expected no plaintext target port header, got %q", gotTargetPort)
	}
}

func TestDialerECHRequireMissingFailsBeforeRequest(t *testing.T) {
	var requests int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()
	parsed, _ := url.Parse(server.URL)
	dialer, err := cdnfinalizer.NewDialer(cdnfinalizer.Options{
		FinalizerID:   "finalizer-prod-1",
		Secret:        secrets.FromValue("FALAFEL_CDN_FINALIZER_SECRET", "secret"),
		KeyID:         "k1",
		TokenTTL:      30 * time.Second,
		ReplayWindow:  10 * time.Second,
		PoolCooldown:  100 * time.Millisecond,
		AllowedPorts:  []int{443},
		DenyPrivateIP: false,
		DenyLoopback:  false,
		DenyLinkLocal: false,
		ECH: ech.Config{
			Enabled:            true,
			Require:            true,
			FallbackWithoutECH: false,
		},
		Endpoints: []cdnfinalizer.Endpoint{{
			Name:          "ep1",
			DialAddr:      parsed.Host,
			TLSServerName: parsed.Hostname(),
			HTTPAuthority: parsed.Host,
			StreamPath:    "/",
			UseHTTPS:      true,
			Enabled:       true,
		}},
	})
	if err != nil {
		t.Fatalf("new dialer: %v", err)
	}
	_, err = dialer.DialStream(context.Background(), transport.Target{Host: "example.com", Port: 443})
	if err == nil {
		t.Fatal("expected ECH require failure")
	}
	if requests != 0 {
		t.Fatalf("target endpoint was contacted before ECH policy failure: %d", requests)
	}
}

func TestDialerAcceptsStaticECHConfigPath(t *testing.T) {
	cfg := ech.DefaultConfig()
	cfg.Enabled = true
	cfg.Static.ECHConfigListBase64 = base64.StdEncoding.EncodeToString([]byte{0, 3, 1, 2, 3})
	dialer, err := cdnfinalizer.NewDialer(cdnfinalizer.Options{
		FinalizerID:   "finalizer-prod-1",
		Secret:        secrets.FromValue("FALAFEL_CDN_FINALIZER_SECRET", "secret"),
		KeyID:         "k1",
		TokenTTL:      30 * time.Second,
		ReplayWindow:  10 * time.Second,
		PoolCooldown:  100 * time.Millisecond,
		AllowedPorts:  []int{443},
		DenyPrivateIP: false,
		DenyLoopback:  false,
		DenyLinkLocal: false,
		ECH:           cfg,
		Endpoints: []cdnfinalizer.Endpoint{{
			Name:          "ep1",
			DialAddr:      "203.0.113.10:443",
			TLSServerName: "front.example",
			HTTPAuthority: "authority.example",
			StreamPath:    "/stream",
			UseHTTPS:      true,
			Enabled:       true,
		}},
	})
	if err != nil {
		t.Fatalf("new dialer: %v", err)
	}
	if dialer == nil {
		t.Fatal("expected dialer")
	}
}

func TestDialerCompatModeCanExposeTargetHeaders(t *testing.T) {
	var gotTargetHost string
	var gotTargetPort string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotTargetHost = r.Header.Get("X-Falafel-Target-Host")
		gotTargetPort = r.Header.Get("X-Falafel-Target-Port")
		if err := http.NewResponseController(w).EnableFullDuplex(); err != nil {
			http.Error(w, "no duplex", http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusOK)
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		_, _ = io.Copy(w, r.Body)
	}))
	defer server.Close()

	parsed, _ := url.Parse(server.URL)
	endpoint := cdnfinalizer.Endpoint{
		Name:          "ep1",
		DialAddr:      parsed.Host,
		TLSServerName: parsed.Hostname(),
		HTTPAuthority: parsed.Host,
		StreamPath:    "/",
		UseHTTPS:      false,
		Enabled:       true,
	}
	dialer, err := cdnfinalizer.NewDialer(cdnfinalizer.Options{
		FinalizerID:         "finalizer-prod-1",
		Secret:              secrets.FromValue("FALAFEL_CDN_FINALIZER_SECRET", "secret"),
		KeyID:               "k1",
		TokenTTL:            30 * time.Second,
		ReplayWindow:        10 * time.Second,
		PoolCooldown:        100 * time.Millisecond,
		AllowedPorts:        []int{443},
		DenyPrivateIP:       false,
		DenyLoopback:        false,
		DenyLinkLocal:       false,
		ExposeTargetHeaders: true,
		Endpoints:           []cdnfinalizer.Endpoint{endpoint},
	})
	if err != nil {
		t.Fatalf("new dialer: %v", err)
	}
	stream, err := dialer.DialStream(context.Background(), transport.Target{Host: "example.com", Port: 443})
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer stream.Close()
	if _, err := stream.Write([]byte("ping")); err != nil {
		t.Fatalf("write: %v", err)
	}
	if hc, ok := stream.(transport.HalfCloser); ok {
		_ = hc.CloseWrite()
	}
	if _, err := io.ReadAll(stream); err != nil {
		t.Fatalf("read: %v", err)
	}
	if gotTargetHost != "example.com" {
		t.Fatalf("expected compatibility target host header, got %q", gotTargetHost)
	}
	if gotTargetPort != "443" {
		t.Fatalf("expected compatibility target port header, got %q", gotTargetPort)
	}
}
