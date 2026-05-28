package mhrbridge

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"falafel/internal/secrets"
	"falafel/internal/transport"
	"falafel/internal/worker"
)

func TestDialer_DirectWorkerEcho(t *testing.T) {
	workerSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer r.Body.Close()
		w.WriteHeader(http.StatusOK)
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		_, _ = io.Copy(w, r.Body)
	}))
	defer workerSrv.Close()

	opts := Options{
		Mode: ModeDirectWorker,
		Policy: HostPolicy{
			DenyPrivateIP: false,
			DenyLoopback:  false,
		},
		Worker: WorkerOptions{
			Enabled: true,
			Secret:  secrets.FromValue("MHR_SECRET", "secret"),
			Wire:    "mhr_fused_v1",
			Endpoints: []WorkerEndpoint{
				{
					Name:      "w1",
					Weight:    1,
					StreamURL: workerSrv.URL + "/stream",
					Identity:  endpointIdentityForURL(t, workerSrv.URL+"/stream"),
					Enabled:   true,
				},
			},
		},
		Timeout: 10 * time.Second,
	}
	dialer, err := NewDialer(opts)
	if err != nil {
		t.Fatalf("new dialer: %v", err)
	}
	stream, err := dialer.DialStream(context.Background(), target("example.com", 443))
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer stream.Close()
	_, _ = stream.Write([]byte("hello"))
	if hc, ok := stream.(interface{ CloseWrite() error }); ok {
		_ = hc.CloseWrite()
	}
	resp, err := io.ReadAll(stream)
	if err != nil {
		t.Fatalf("read echo: %v", err)
	}
	if string(resp) != "hello" {
		t.Fatalf("expected echo, got %q", string(resp))
	}
}

func TestDialer_BootstrapWorkerUsesTicket(t *testing.T) {
	const ticket = "ticket-123"
	gasSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer r.Body.Close()
		var req map[string]any
		_ = json.NewDecoder(r.Body).Decode(&req)
		_ = json.NewEncoder(w).Encode(map[string]string{"ticket": ticket})
	}))
	defer gasSrv.Close()

	workerSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer r.Body.Close()
		if r.Header.Get("X-MHR-Bootstrap-Ticket") != ticket {
			http.Error(w, "missing ticket", http.StatusForbidden)
			return
		}
		w.WriteHeader(http.StatusOK)
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		_, _ = io.Copy(w, r.Body)
	}))
	defer workerSrv.Close()

	opts := Options{
		Mode: ModeBootstrapWorker,
		Policy: HostPolicy{
			DenyPrivateIP: false,
			DenyLoopback:  false,
		},
		GAS: GASOptions{
			Enabled:        true,
			ScriptIDs:      []string{gasSrv.URL},
			GASHost:        "script.google.com",
			AuthKey:        secrets.FromValue("MHR_AUTH", "auth"),
			RequestTimeout: 10 * time.Second,
		},
		Worker: WorkerOptions{
			Enabled: true,
			Secret:  secrets.FromValue("MHR_SECRET", "secret"),
			Wire:    "mhr_fused_v1",
			Endpoints: []WorkerEndpoint{
				{
					Name:      "w1",
					Weight:    1,
					StreamURL: workerSrv.URL + "/stream",
					Identity:  endpointIdentityForURL(t, workerSrv.URL+"/stream"),
					Enabled:   true,
				},
			},
		},
	}
	dialer, err := NewDialer(opts)
	if err != nil {
		t.Fatalf("new dialer: %v", err)
	}
	stream, err := dialer.DialStream(context.Background(), target("example.com", 443))
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer stream.Close()
	_, _ = stream.Write([]byte("ok"))
	if hc, ok := stream.(interface{ CloseWrite() error }); ok {
		_ = hc.CloseWrite()
	}
	resp, err := io.ReadAll(stream)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if string(resp) != "ok" {
		t.Fatalf("expected echo, got %q", resp)
	}
}

func target(host string, port int) transport.Target { return transport.Target{Host: host, Port: port} }

func endpointIdentityForURL(t *testing.T, raw string) worker.EndpointIdentity {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatalf("parse url: %v", err)
	}
	useHTTPS := u.Scheme == "https"
	return worker.EndpointIdentity{
		DialAddr:      u.Host,
		TLSServerName: u.Hostname(),
		HTTPAuthority: u.Host,
		StreamPath:    u.Path,
		UseHTTPS:      useHTTPS,
	}
}
