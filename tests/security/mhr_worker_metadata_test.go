package security_test

import (
	"context"
	"io"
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

func TestSecurity_MHRWorkerHidesPlaintextTargetMetadata(t *testing.T) {
	var gotTargetHost, gotTargetPort, gotRoute string
	workerSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotTargetHost = r.Header.Get("X-MHR-Target-Host")
		gotTargetPort = r.Header.Get("X-MHR-Target-Port")
		gotRoute = r.Header.Get("X-Falafel-Route")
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

	parsed, err := url.Parse(workerSrv.URL)
	if err != nil {
		t.Fatalf("parse worker url: %v", err)
	}
	opts := mhrbridge.Options{
		Mode:                  config.MHRModeDirectWorker,
		WorkerSecret:          secrets.FromValue("MHR_WORKER_SECRET", "worker-secret"),
		RequestTimeout:        5 * time.Second,
		ConnectTimeout:        5 * time.Second,
		DenyPrivateIP:         false,
		DenyLoopback:          false,
		ScriptCooldown429:     10 * time.Minute,
		ScriptCooldownTimeout: 30 * time.Second,
		WorkerStrategy:        worker.StrategyFailover,
		WorkerSpecs: []worker.Spec{{
			Name: "worker-a",
			Endpoint: worker.EndpointIdentity{
				DialAddr:      parsed.Host,
				HTTPAuthority: parsed.Host,
				StreamPath:    "/",
				UseHTTPS:      strings.EqualFold(parsed.Scheme, "https"),
			},
		}},
	}
	dialer, err := mhrbridge.NewDialer(opts)
	if err != nil {
		t.Fatalf("new dialer: %v", err)
	}
	stream, err := dialer.DialStream(context.Background(), transport.Target{Host: "example.com", Port: 443})
	if err != nil {
		t.Fatalf("dial stream: %v", err)
	}
	if _, err := stream.Write([]byte("ping")); err != nil {
		t.Fatalf("write: %v", err)
	}
	if hc, ok := stream.(transport.HalfCloser); ok {
		_ = hc.CloseWrite()
	}
	_, _ = io.ReadAll(stream)
	_ = stream.Close()

	if gotTargetHost != "" || gotTargetPort != "" {
		t.Fatalf("plaintext target headers leaked host=%q port=%q", gotTargetHost, gotTargetPort)
	}
	if gotRoute == "" {
		t.Fatal("expected sealed route token header")
	}
}
