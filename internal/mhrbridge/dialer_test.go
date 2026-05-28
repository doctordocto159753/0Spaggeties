package mhrbridge_test

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"falafel/internal/config"
	"falafel/internal/mhrbridge"
	"falafel/internal/secrets"
	"falafel/internal/transport"
	"falafel/internal/worker"
)

func TestDialerDirectWorkerEcho(t *testing.T) {
	workerSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-MHR-Worker-Secret") != "worker-secret" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		if r.Header.Get("X-MHR-Target-Host") != "" || r.Header.Get("X-MHR-Target-Port") != "" {
			http.Error(w, "target headers must be sealed, not plaintext", http.StatusBadRequest)
			return
		}
		if r.Header.Get("X-Falafel-Route") == "" || r.Header.Get("X-Falafel-Key-ID") == "" {
			http.Error(w, "missing route token", http.StatusUnauthorized)
			return
		}
		if r.Header.Get("X-Falafel-Wire") != "mhr_fused_v1" {
			http.Error(w, "bad wire", http.StatusBadRequest)
			return
		}
		if err := http.NewResponseController(w).EnableFullDuplex(); err != nil {
			http.Error(w, "full duplex unsupported", http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusOK)
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		buf := make([]byte, 2048)
		for {
			n, err := r.Body.Read(buf)
			if n > 0 {
				_, _ = w.Write(buf[:n])
				if f, ok := w.(http.Flusher); ok {
					f.Flush()
				}
			}
			if err != nil {
				return
			}
		}
	}))
	defer workerSrv.Close()

	opts := testDirectWorkerOptions(t, workerSrv.URL)
	d, err := mhrbridge.NewDialer(opts)
	if err != nil {
		t.Fatalf("new dialer: %v", err)
	}
	stream, err := d.DialStream(context.Background(), transport.Target{Host: "example.com", Port: 443})
	if err != nil {
		t.Fatalf("dial stream: %v", err)
	}
	defer stream.Close()
	if _, err := stream.Write([]byte("ping")); err != nil {
		t.Fatalf("write: %v", err)
	}
	if hc, ok := stream.(transport.HalfCloser); ok {
		_ = hc.CloseWrite()
	}
	out, err := io.ReadAll(stream)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if string(out) != "ping" {
		t.Fatalf("expected echo ping, got %q", out)
	}
}

func TestDialerBootstrapWorkerUsesGASTicket(t *testing.T) {
	workerSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-MHR-Bootstrap-Ticket") != "ticket-123" {
			http.Error(w, "missing ticket", http.StatusForbidden)
			return
		}
		if r.Header.Get("X-MHR-Worker-Secret") != "worker-secret" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		if r.Header.Get("X-MHR-Target-Host") != "" || r.Header.Get("X-MHR-Target-Port") != "" {
			http.Error(w, "target headers must be sealed, not plaintext", http.StatusBadRequest)
			return
		}
		if r.Header.Get("X-Falafel-Route") == "" || r.Header.Get("X-Falafel-Key-ID") == "" {
			http.Error(w, "missing route token", http.StatusUnauthorized)
			return
		}
		if r.Header.Get("X-Falafel-Wire") != "mhr_fused_v1" {
			http.Error(w, "bad wire", http.StatusBadRequest)
			return
		}
		if err := http.NewResponseController(w).EnableFullDuplex(); err != nil {
			http.Error(w, "full duplex unsupported", http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusOK)
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		_, _ = io.Copy(w, r.Body)
	}))
	defer workerSrv.Close()

	gasSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer r.Body.Close()
		var payload map[string]any
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			http.Error(w, "bad payload", http.StatusBadRequest)
			return
		}
		if payload["auth_key"] != "gas-auth" {
			http.Error(w, "bad auth", http.StatusForbidden)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"ticket": "ticket-123"})
	}))
	defer gasSrv.Close()

	opts := testDirectWorkerOptions(t, workerSrv.URL)
	opts.Mode = config.MHRModeBootstrapWorker
	opts.ScriptIDs = []string{gasSrv.URL}
	opts.GASHost = ""
	opts.AuthKey = secrets.FromValue("MHR_GAS_AUTH", "gas-auth")

	d, err := mhrbridge.NewDialer(opts)
	if err != nil {
		t.Fatalf("new dialer: %v", err)
	}
	stream, err := d.DialStream(context.Background(), transport.Target{Host: "example.com", Port: 443})
	if err != nil {
		t.Fatalf("dial stream: %v", err)
	}
	defer stream.Close()
	if _, err := stream.Write([]byte("pong")); err != nil {
		t.Fatalf("write: %v", err)
	}
	if hc, ok := stream.(transport.HalfCloser); ok {
		_ = hc.CloseWrite()
	}
	out, err := io.ReadAll(stream)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if string(out) != "pong" {
		t.Fatalf("expected echo pong, got %q", out)
	}
}

func TestDialerOpaqueDelegatesToTeleBridgeWhenConfigured(t *testing.T) {
	delegate := transport.StreamDialerFunc(func(ctx context.Context, target transport.Target) (io.ReadWriteCloser, error) {
		left, right := net.Pipe()
		go func() {
			defer right.Close()
			_, _ = right.Write([]byte("ok"))
		}()
		return left, nil
	})
	opts := mhrbridge.Options{
		Mode:                  config.MHRModeLegacyGASJSON,
		AuthKey:               secrets.FromValue("MHR_GAS_AUTH", "gas-auth"),
		ScriptIDs:             []string{"https://example.invalid/script"},
		GASHost:               "",
		RequestTimeout:        3 * time.Second,
		ConnectTimeout:        3 * time.Second,
		DenyPrivateIP:         false,
		DenyLoopback:          false,
		ScriptCooldown429:     10 * time.Minute,
		ScriptCooldownTimeout: 30 * time.Second,
		OpaqueStreamStrategy:  "telebridge",
		OpaqueDialer:          delegate,
	}
	d, err := mhrbridge.NewDialer(opts)
	if err != nil {
		t.Fatalf("new dialer: %v", err)
	}
	stream, err := d.DialStream(context.Background(), transport.Target{Host: "telegram.example", Port: 5222})
	if err != nil {
		t.Fatalf("dial stream: %v", err)
	}
	defer stream.Close()
	buf := make([]byte, 2)
	if _, err := io.ReadFull(stream, buf); err != nil {
		t.Fatalf("read: %v", err)
	}
	if string(buf) != "ok" {
		t.Fatalf("expected delegated stream payload, got %q", buf)
	}
}

func TestDialerOpaqueRejectedWithoutDelegate(t *testing.T) {
	opts := mhrbridge.Options{
		Mode:                  config.MHRModeLegacyGASJSON,
		AuthKey:               secrets.FromValue("MHR_GAS_AUTH", "gas-auth"),
		ScriptIDs:             []string{"https://example.invalid/script"},
		GASHost:               "",
		RequestTimeout:        3 * time.Second,
		ConnectTimeout:        3 * time.Second,
		DenyPrivateIP:         false,
		DenyLoopback:          false,
		ScriptCooldown429:     10 * time.Minute,
		ScriptCooldownTimeout: 30 * time.Second,
	}
	d, err := mhrbridge.NewDialer(opts)
	if err != nil {
		t.Fatalf("new dialer: %v", err)
	}
	_, err = d.DialStream(context.Background(), transport.Target{Host: "telegram.example", Port: 5222})
	if err == nil {
		t.Fatal("expected opaque stream rejection")
	}
}

func TestDialerDirectWorkerLegacyTargetHeadersCompatibility(t *testing.T) {
	workerSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-MHR-Target-Host") == "" || r.Header.Get("X-MHR-Target-Port") == "" {
			http.Error(w, "expected legacy plaintext target headers", http.StatusBadRequest)
			return
		}
		if err := http.NewResponseController(w).EnableFullDuplex(); err != nil {
			http.Error(w, "full duplex unsupported", http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusOK)
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		_, _ = io.Copy(w, r.Body)
	}))
	defer workerSrv.Close()

	opts := testDirectWorkerOptions(t, workerSrv.URL)
	opts.LegacyTargetHeaders = true
	d, err := mhrbridge.NewDialer(opts)
	if err != nil {
		t.Fatalf("new dialer: %v", err)
	}
	stream, err := d.DialStream(context.Background(), transport.Target{Host: "example.com", Port: 443})
	if err != nil {
		t.Fatalf("dial stream: %v", err)
	}
	defer stream.Close()
	if _, err := stream.Write([]byte("legacy")); err != nil {
		t.Fatalf("write: %v", err)
	}
	if hc, ok := stream.(transport.HalfCloser); ok {
		_ = hc.CloseWrite()
	}
	body, err := io.ReadAll(stream)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if string(body) != "legacy" {
		t.Fatalf("expected legacy echo, got %q", body)
	}
}

func testDirectWorkerOptions(t *testing.T, rawURL string) mhrbridge.Options {
	t.Helper()
	parsed, err := url.Parse(rawURL)
	if err != nil {
		t.Fatalf("parse url: %v", err)
	}
	ep := worker.EndpointIdentity{
		DialAddr:      parsed.Host,
		HTTPAuthority: parsed.Host,
		StreamPath:    "/",
		UseHTTPS:      strings.EqualFold(parsed.Scheme, "https"),
	}
	return mhrbridge.Options{
		Mode:                  config.MHRModeDirectWorker,
		RequestTimeout:        5 * time.Second,
		ConnectTimeout:        5 * time.Second,
		DenyPrivateIP:         false,
		DenyLoopback:          false,
		ScriptCooldown429:     10 * time.Minute,
		ScriptCooldownTimeout: 30 * time.Second,
		WorkerSpecs: []worker.Spec{
			{
				Name:     "worker-a",
				Endpoint: ep,
			},
		},
		WorkerStrategy: worker.StrategyFailover,
		WorkerTune: worker.HTTPTune{
			ForceHTTP2:            false,
			DisableCompression:    true,
			IdleTimeout:           10 * time.Second,
			ResponseHeaderTimeout: 10 * time.Second,
		},
		WorkerSecret: secrets.FromValue("MHR_WORKER_SECRET", "worker-secret"),
	}
}
