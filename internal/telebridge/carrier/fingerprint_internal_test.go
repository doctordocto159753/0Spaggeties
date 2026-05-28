package carrier

import (
	"context"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"falafel/internal/fingerprint"
	"falafel/internal/telebridge/endpoint"
)

func TestH2CarrierUsesFingerprintTLSServerName(t *testing.T) {
	cfg := fingerprint.DefaultConfig()
	carrier, err := NewH2PostCarrierWithFingerprint(time.Second, cfg)
	if err != nil {
		t.Fatal(err)
	}
	client, err := carrier.clientFor(endpoint.Endpoint{
		Name:       "edge",
		URL:        "https://edge.example/telebridge/stream",
		SNI:        "front.example",
		HostHeader: "authority.example",
	})
	if err != nil {
		t.Fatal(err)
	}
	tr := client.Transport.(*http.Transport)
	if tr.TLSClientConfig == nil || tr.TLSClientConfig.ServerName != "front.example" {
		t.Fatalf("unexpected TLS ServerName: %#v", tr.TLSClientConfig)
	}
	if len(tr.TLSClientConfig.NextProtos) == 0 || tr.TLSClientConfig.NextProtos[0] != "h2" {
		t.Fatalf("expected h2 ALPN, got %#v", tr.TLSClientConfig.NextProtos)
	}
}

func TestH2CarrierAppliesStaticECHConfig(t *testing.T) {
	cfg := fingerprint.DefaultConfig()
	cfg.ECH.Enabled = true
	cfg.ECH.Static.ECHConfigListBase64 = base64.StdEncoding.EncodeToString([]byte{0, 3, 1, 2, 3})
	carrier, err := NewH2PostCarrierWithFingerprint(time.Second, cfg)
	if err != nil {
		t.Fatal(err)
	}
	client, err := carrier.clientFor(endpoint.Endpoint{Name: "edge", URL: "https://edge.example/telebridge/stream", SNI: "front.example", HostHeader: "authority.example"})
	if err != nil {
		t.Fatal(err)
	}
	tr := client.Transport.(*http.Transport)
	if len(tr.TLSClientConfig.EncryptedClientHelloConfigList) == 0 {
		t.Fatal("expected h2 carrier TLS config to include ECHConfigList")
	}
	if tr.TLSClientConfig.ServerName != "front.example" || tr.TLSClientConfig.NextProtos[0] != "h2" {
		t.Fatalf("ECH changed TLS identity/ALPN: %#v", tr.TLSClientConfig)
	}
}

func TestWebSocketCarrierUsesFingerprintTLSServerName(t *testing.T) {
	cfg := fingerprint.DefaultConfig()
	cfg.TLS.ALPN.Values = []string{"http/1.1"}
	carrier, err := NewWebSocketCarrierWithFingerprint(time.Second, cfg)
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse("wss://edge.example/telebridge/ws")
	dialer := websocket.Dialer{}
	if err := carrier.applyTLS(&dialer, u, endpoint.Endpoint{SNI: "front.example", HostHeader: "authority.example"}); err != nil {
		t.Fatal(err)
	}
	if dialer.TLSClientConfig == nil || dialer.TLSClientConfig.ServerName != "front.example" {
		t.Fatalf("unexpected websocket TLS config: %#v", dialer.TLSClientConfig)
	}
	if got := dialer.TLSClientConfig.NextProtos; len(got) != 1 || got[0] != "http/1.1" {
		t.Fatalf("expected websocket ALPN http/1.1, got %#v", got)
	}
}

func TestWebSocketCarrierAppliesStaticECHConfig(t *testing.T) {
	cfg := fingerprint.DefaultConfig()
	cfg.TLS.ALPN.Values = []string{"http/1.1"}
	cfg.ECH.Enabled = true
	cfg.ECH.Static.ECHConfigListBase64 = base64.StdEncoding.EncodeToString([]byte{0, 3, 1, 2, 3})
	carrier, err := NewWebSocketCarrierWithFingerprint(time.Second, cfg)
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse("wss://edge.example/telebridge/ws")
	dialer := websocket.Dialer{}
	if err := carrier.applyTLS(&dialer, u, endpoint.Endpoint{SNI: "front.example", HostHeader: "authority.example"}); err != nil {
		t.Fatal(err)
	}
	if len(dialer.TLSClientConfig.EncryptedClientHelloConfigList) == 0 {
		t.Fatal("expected websocket carrier TLS config to include ECHConfigList")
	}
	if got := dialer.TLSClientConfig.NextProtos; len(got) != 1 || got[0] != "http/1.1" {
		t.Fatalf("expected websocket ALPN unchanged, got %#v", got)
	}
}

func TestH2CarrierPreservesHostAndDoesNotLeakTargetHeaders(t *testing.T) {
	seen := make(chan *http.Request, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen <- r
		_ = http.NewResponseController(w).EnableFullDuplex()
		w.WriteHeader(http.StatusOK)
		if flusher, ok := w.(http.Flusher); ok {
			flusher.Flush()
		}
	}))
	defer srv.Close()
	carrier := NewH2PostCarrier(time.Second)
	stream, err := carrier.Open(context.Background(), endpoint.Endpoint{
		Name:       "relay",
		URL:        srv.URL + "/telebridge/stream",
		HostHeader: "authority.example",
	}, StreamSpec{
		SessionID:  "s1",
		TargetHost: "telegram.example",
		TargetPort: 443,
		RouteToken: "sealed-token",
		KeyID:      "k1",
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = stream.Close()
	req := <-seen
	if req.Host != "authority.example" {
		t.Fatalf("expected Host authority.example, got %q", req.Host)
	}
	if req.UserAgent() != "" || strings.Contains(strings.ToLower(req.UserAgent()), "0spaggeties") {
		t.Fatalf("default carrier User-Agent should be omitted, got %q", req.UserAgent())
	}
	if req.URL.RawQuery != "" {
		t.Fatalf("route token or metadata leaked in query: %q", req.URL.RawQuery)
	}
	for _, key := range []string{"X-TeleBridge-Target-Host", "X-TeleBridge-Target-Port", "X-MHR-Target-Host"} {
		if req.Header.Get(key) != "" {
			t.Fatalf("target metadata leaked in header %s", key)
		}
	}
}

func TestWebSocketHealthUsesFingerprintTLSAndNoToken(t *testing.T) {
	cfg := fingerprint.DefaultConfig()
	cfg.TLS.ALPN.Values = []string{"http/1.1"}
	carrier, err := NewWebSocketCarrierWithFingerprint(time.Second, cfg)
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse("wss://edge.example/telebridge/ws")
	client, err := carrier.healthClientFor(u, endpoint.Endpoint{
		Name:       "ws",
		URL:        "wss://edge.example/telebridge/ws",
		SNI:        "front.example",
		HostHeader: "authority.example",
	})
	if err != nil {
		t.Fatal(err)
	}
	tr := client.Transport.(*http.Transport)
	if tr.TLSClientConfig == nil || tr.TLSClientConfig.ServerName != "front.example" {
		t.Fatalf("health TLS policy mismatch: %#v", tr.TLSClientConfig)
	}

	seen := make(chan *http.Request, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen <- r
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()
	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/telebridge/ws"
	health := carrier.Health(context.Background(), endpoint.Endpoint{Name: "ws", URL: wsURL})
	if !health.OK {
		t.Fatalf("expected health OK, got %#v", health)
	}
	req := <-seen
	if req.Header.Get("X-TeleBridge-Route") != "" || req.Header.Get("X-TeleBridge-Key-ID") != "" {
		t.Fatalf("health leaked auth headers: %#v", req.Header)
	}
	if req.URL.RawQuery != "" {
		t.Fatalf("health URL leaked query data: %q", req.URL.RawQuery)
	}
}

func TestWebSocketHealthRejectsEndpointQuery(t *testing.T) {
	carrier := NewWebSocketCarrier(time.Second)
	health := carrier.Health(context.Background(), endpoint.Endpoint{Name: "bad", URL: "ws://edge.example/telebridge/ws?token=secret"})
	if health.OK || !strings.Contains(health.Detail, "query") {
		t.Fatalf("expected query rejection, got %#v", health)
	}
}

func TestChromeLikeWithoutUTLSFailsClearly(t *testing.T) {
	cfg := fingerprint.DefaultConfig()
	cfg.Profile = fingerprint.ProfileChromeLike
	cfg.TLS.Library = "stdlib"
	if _, err := NewH2PostCarrierWithFingerprint(time.Second, cfg); err == nil {
		t.Fatal("expected chrome_like without uTLS to fail")
	}
}

func TestFallbackCarrierSelectsAnotherHealthyWebSocketEndpoint(t *testing.T) {
	provider, err := endpoint.NewHealthAwareProvider([]endpoint.Endpoint{
		{Name: "ws-bad", URL: "ws://bad.example"},
		{Name: "ws-good", URL: "ws://good.example"},
	}, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	fallback := &FallbackCarrier{
		Primary:             failingCarrier{err: errors.New("network down")},
		Fallback:            sequenceCarrier{},
		FallbackProvider:    provider,
		MaxFallbackAttempts: 2,
	}
	stream, err := fallback.Open(context.Background(), endpoint.Endpoint{Name: "h2", URL: "http://bad.example"}, StreamSpec{})
	if err != nil {
		t.Fatalf("expected second fallback endpoint to succeed: %v", err)
	}
	_ = stream.Close()
}

type failingCarrier struct{ err error }

func (c failingCarrier) Name() string { return "failing" }
func (c failingCarrier) Open(context.Context, endpoint.Endpoint, StreamSpec) (io.ReadWriteCloser, error) {
	return nil, c.err
}
func (c failingCarrier) Health(context.Context, endpoint.Endpoint) Health { return Health{} }

type sequenceCarrier struct{}

func (c sequenceCarrier) Name() string { return "websocket" }
func (c sequenceCarrier) Open(_ context.Context, ep endpoint.Endpoint, _ StreamSpec) (io.ReadWriteCloser, error) {
	if ep.Name == "ws-bad" {
		return nil, errors.New("timeout")
	}
	return nopStream{}, nil
}
func (c sequenceCarrier) Health(context.Context, endpoint.Endpoint) Health { return Health{} }

type nopStream struct{}

func (nopStream) Read([]byte) (int, error)    { return 0, io.EOF }
func (nopStream) Write(p []byte) (int, error) { return len(p), nil }
func (nopStream) Close() error                { return nil }
