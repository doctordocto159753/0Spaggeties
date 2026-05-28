package telebridge_test

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"falafel/internal/privacycore"
	"falafel/internal/telebridge"
	tbauth "falafel/internal/telebridge/auth"
	"falafel/internal/telebridge/carrier"
	"falafel/internal/telebridge/endpoint"
	"falafel/internal/transport"
)

func TestRelayRejectsMissingToken(t *testing.T) {
	relay := newRelayForTest(t, false, 0)
	srv := httptest.NewServer(relay.Handler())
	defer srv.Close()
	resp, err := http.Post(srv.URL+"/telebridge/stream", "application/octet-stream", nil)
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected generic 403, got %d", resp.StatusCode)
	}
	if string(body) != "not found\n" {
		t.Fatalf("expected generic body, got %q", string(body))
	}
}

func TestRelayRejectsReplayToken(t *testing.T) {
	echoLn := startEchoDC(t)
	defer echoLn.Close()
	host, port := splitHostPort(t, echoLn.Addr().String())
	relay := newRelayForTest(t, true, port)
	srv := httptest.NewServer(relay.Handler())
	defer srv.Close()

	token := makeRouteToken(t, host, port, "nonce-dup")
	for i := 0; i < 2; i++ {
		req, _ := http.NewRequest(http.MethodPost, srv.URL+"/telebridge/stream", io.NopCloser(io.LimitReader(zeroReader{}, 0)))
		req.Header.Set("X-TeleBridge-Route", token)
		req.Header.Set("X-TeleBridge-Key-ID", "k1")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("request: %v", err)
		}
		resp.Body.Close()
		if i == 0 && resp.StatusCode != http.StatusOK {
			t.Fatalf("first request expected 200, got %d", resp.StatusCode)
		}
		if i == 1 && resp.StatusCode != http.StatusForbidden {
			t.Fatalf("second request expected generic 403, got %d", resp.StatusCode)
		}
	}
}

func TestRelayActiveProbeGenericWrongPath(t *testing.T) {
	relay := newRelayForTest(t, false, 0)
	srv := httptest.NewServer(relay.Handler())
	defer srv.Close()
	resp, err := http.Post(srv.URL+"/wrong", "application/octet-stream", nil)
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound || string(body) != "not found\n" {
		t.Fatalf("expected generic 404, got %d %q", resp.StatusCode, string(body))
	}
}

func TestRelayPublicHealthIsGeneric(t *testing.T) {
	relay := newRelayForTest(t, false, 0)
	srv := httptest.NewServer(relay.Handler())
	defer srv.Close()
	resp, err := http.Get(srv.URL + "/health")
	if err != nil {
		t.Fatalf("get health: %v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if strings.Contains(string(body), "version") || strings.Contains(string(body), "active_sessions") {
		t.Fatalf("public health leaked operational details: %q", string(body))
	}
}

func TestRelayAdminHealthRequiresAuthAndShowsDetails(t *testing.T) {
	t.Setenv("TELEBRIDGE_ADMIN_TOKEN", "admin-secret")
	cfg := relayConfigForTest(false, 0)
	cfg.Server.AdminHealthPath = "/admin/health"
	cfg.Server.AdminTokenEnv = "TELEBRIDGE_ADMIN_TOKEN"
	relay, err := telebridge.NewRelayService(cfg, []byte("secret"))
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(relay.Handler())
	defer srv.Close()
	resp, err := http.Get(srv.URL + "/admin/health")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected forbidden admin health without token, got %d", resp.StatusCode)
	}
	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/admin/health", nil)
	req.Header.Set("Authorization", "Bearer admin-secret")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), "active_sessions") {
		t.Fatalf("expected authorized admin health details, got %d %q", resp.StatusCode, string(body))
	}
}

func TestRelayPolicyRejectsPrivateWhenDisabled(t *testing.T) {
	relay := newRelayForTest(t, false, 0)
	srv := httptest.NewServer(relay.Handler())
	defer srv.Close()
	token := makeRouteToken(t, "127.0.0.1", 443, "nonce-private")
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/telebridge/stream", io.NopCloser(io.LimitReader(zeroReader{}, 0)))
	req.Header.Set("X-TeleBridge-Route", token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", resp.StatusCode)
	}
}

func TestRelayRequiredPrivacyMissingDoesNotDialTarget(t *testing.T) {
	target, accepts := startCountingDC(t)
	defer target.Close()
	host, port := splitHostPort(t, target.Addr().String())
	cfg := relayConfigForTest(true, port)
	cfg.PrivacyCore = privacycore.DefaultConfig()
	cfg.PrivacyCore.Enabled = true
	cfg.PrivacyCore.Required = true
	cfg.PrivacySecret = []byte("privacy-secret")
	relay, err := telebridge.NewRelayService(cfg, []byte("secret"))
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(relay.Handler())
	defer srv.Close()
	token := makeRouteToken(t, host, port, "nonce-privacy-required")
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/telebridge/stream", io.NopCloser(strings.NewReader("")))
	req.Header.Set("X-TeleBridge-Route", token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected privacy-required generic 403, got %d", resp.StatusCode)
	}
	time.Sleep(50 * time.Millisecond)
	if got := accepts.Load(); got != 0 {
		t.Fatalf("target was dialed before privacy negotiation rejection: %d accepts", got)
	}
}

func TestRelayUnknownPrivacyVersionDoesNotDialTarget(t *testing.T) {
	target, accepts := startCountingDC(t)
	defer target.Close()
	host, port := splitHostPort(t, target.Addr().String())
	cfg := relayConfigForTest(true, port)
	cfg.PrivacyCore = privacycore.DefaultConfig()
	cfg.PrivacyCore.Enabled = true
	cfg.PrivacySecret = []byte("privacy-secret")
	relay, err := telebridge.NewRelayService(cfg, []byte("secret"))
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(relay.Handler())
	defer srv.Close()
	token := makeRouteToken(t, host, port, "nonce-privacy-unknown")
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/telebridge/stream", io.NopCloser(strings.NewReader("")))
	req.Header.Set("X-TeleBridge-Route", token)
	req.Header.Set("X-0Spaggeties-Privacy-Core", "pc_v2")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected unknown privacy version generic 403, got %d", resp.StatusCode)
	}
	time.Sleep(50 * time.Millisecond)
	if got := accepts.Load(); got != 0 {
		t.Fatalf("target was dialed before privacy version rejection: %d accepts", got)
	}
}

func TestRelayPrivacyRequestedAgainstDisabledH2DoesNotDialTarget(t *testing.T) {
	target, accepts := startCountingDC(t)
	defer target.Close()
	host, port := splitHostPort(t, target.Addr().String())
	relay := newRelayForTest(t, true, port)
	srv := httptest.NewServer(relay.Handler())
	defer srv.Close()
	token := makeRouteToken(t, host, port, "nonce-h2-disabled-privacy")
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/telebridge/stream", io.NopCloser(strings.NewReader("")))
	req.Header.Set("X-TeleBridge-Route", token)
	req.Header.Set("X-0Spaggeties-Privacy-Core", privacycore.WireVersion)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected privacy-disabled generic 403, got %d", resp.StatusCode)
	}
	time.Sleep(50 * time.Millisecond)
	if got := accepts.Load(); got != 0 {
		t.Fatalf("target was dialed while relay privacy was disabled: %d accepts", got)
	}
}

func TestRelayPrivacyRequestedAgainstDisabledWebSocketDoesNotDialTarget(t *testing.T) {
	target, accepts := startCountingDC(t)
	defer target.Close()
	host, port := splitHostPort(t, target.Addr().String())
	relay := newRelayForTest(t, true, port)
	srv := httptest.NewServer(relay.Handler())
	defer srv.Close()
	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/telebridge/ws"
	stream, err := carrier.NewWebSocketCarrier(time.Second).Open(context.Background(), endpoint.Endpoint{Name: "ws", URL: wsURL}, carrier.StreamSpec{
		RouteToken:  makeRouteToken(t, host, port, "nonce-ws-disabled-privacy"),
		KeyID:       "k1",
		SessionID:   "s-ws-disabled",
		PrivacyCore: true,
	})
	if err == nil {
		_ = stream.Close()
		t.Fatal("expected websocket privacy-disabled rejection")
	}
	if status, ok := err.(carrier.HTTPStatusError); !ok || status.StatusCode != http.StatusForbidden {
		t.Fatalf("expected generic websocket 403, got %T %v", err, err)
	}
	time.Sleep(50 * time.Millisecond)
	if got := accepts.Load(); got != 0 {
		t.Fatalf("target was dialed while websocket relay privacy was disabled: %d accepts", got)
	}
}

func TestRelayUnknownPrivacyVersionWebSocketDoesNotDialTarget(t *testing.T) {
	target, accepts := startCountingDC(t)
	defer target.Close()
	host, port := splitHostPort(t, target.Addr().String())
	cfg := relayConfigForTest(true, port)
	cfg.PrivacyCore = privacycore.DefaultConfig()
	cfg.PrivacyCore.Enabled = true
	cfg.PrivacySecret = []byte("privacy-secret")
	relay, err := telebridge.NewRelayService(cfg, []byte("secret"))
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(relay.Handler())
	defer srv.Close()
	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/telebridge/ws"
	header := http.Header{}
	header.Set("X-TeleBridge-Route", makeRouteToken(t, host, port, "nonce-ws-unknown-privacy"))
	header.Set("X-0Spaggeties-Privacy-Core", "pc_v2")
	conn, resp, err := websocket.DefaultDialer.Dial(wsURL, header)
	if conn != nil {
		_ = conn.Close()
	}
	if err == nil {
		t.Fatal("expected websocket unknown privacy version rejection")
	}
	if resp == nil || resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected generic websocket 403, got resp=%v err=%v", resp, err)
	}
	time.Sleep(50 * time.Millisecond)
	if got := accepts.Load(); got != 0 {
		t.Fatalf("target was dialed before websocket privacy version rejection: %d accepts", got)
	}
}

func TestRelayEgressFailureBeforeStreamIsGeneric(t *testing.T) {
	relay := newRelayForTest(t, true, 1)
	srv := httptest.NewServer(relay.Handler())
	defer srv.Close()
	token := makeRouteToken(t, "127.0.0.1", 1, "nonce-egress-fail")
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/telebridge/stream", io.NopCloser(strings.NewReader("")))
	req.Header.Set("X-TeleBridge-Route", token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusBadGateway || string(body) != "not found\n" {
		t.Fatalf("expected generic egress failure, got %d %q", resp.StatusCode, string(body))
	}
}

func TestRelayStreamsToFakeTelegramDC(t *testing.T) {
	echoLn := startEchoDC(t)
	defer echoLn.Close()
	host, port := splitHostPort(t, echoLn.Addr().String())
	relay := newRelayForTest(t, true, port)
	srv := httptest.NewServer(relay.Handler())
	defer srv.Close()

	token := makeRouteToken(t, host, port, "nonce-ok")
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/telebridge/stream", io.NopCloser(io.LimitReader(stringReader("hello"), 5)))
	req.Header.Set("X-TeleBridge-Route", token)
	req.Header.Set("X-TeleBridge-Key-ID", "k1")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if string(body) != "hello" {
		t.Fatalf("expected hello, got %q", body)
	}
}

func TestRelayWebSocketRejectsMissingToken(t *testing.T) {
	relay := newRelayForTest(t, false, 0)
	srv := httptest.NewServer(relay.Handler())
	defer srv.Close()
	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/telebridge/ws"
	_, err := carrier.NewWebSocketCarrier(time.Second).Open(context.Background(), endpoint.Endpoint{Name: "ws", URL: wsURL}, carrier.StreamSpec{})
	if err == nil {
		t.Fatal("expected websocket missing token rejection")
	}
	if status, ok := err.(carrier.HTTPStatusError); !ok || status.StatusCode != http.StatusForbidden {
		t.Fatalf("expected generic 403, got %T %v", err, err)
	}
}

func TestRelayWebSocketStreamsToFakeTelegramDC(t *testing.T) {
	echoLn := startEchoDC(t)
	defer echoLn.Close()
	host, port := splitHostPort(t, echoLn.Addr().String())
	relay := newRelayForTest(t, true, port)
	srv := httptest.NewServer(relay.Handler())
	defer srv.Close()

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/telebridge/ws"
	codec, err := tbauth.NewAEADCodec("k1", []byte("secret"), 30*time.Second, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	provider, err := endpoint.NewHealthAwareProvider([]endpoint.Endpoint{{Name: "relay-ws", URL: wsURL, Carrier: "websocket"}}, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	dialer, err := telebridge.NewClientDialer(telebridge.ClientOptions{
		Sessions: telebridge.NewSessionManager(telebridge.SessionLimits{
			MaxConcurrent: 16,
			OpenTimeout:   5 * time.Second,
			IdleTimeout:   time.Minute,
			DrainTimeout:  time.Second,
			MaxLifetime:   time.Minute,
		}),
		Carrier:   carrier.NewWebSocketCarrier(5 * time.Second),
		Auth:      codec,
		Endpoints: provider,
		Policy:    telebridge.NewClientPolicyWithRules([]int{port}, false, false, false, true),
	})
	if err != nil {
		t.Fatal(err)
	}
	stream, err := dialer.DialStream(context.Background(), transport.Target{Host: host, Port: port})
	if err != nil {
		t.Fatalf("dial websocket: %v", err)
	}
	defer stream.Close()
	if _, err := stream.Write([]byte("ws-telegram")); err != nil {
		t.Fatal(err)
	}
	body := make([]byte, len("ws-telegram"))
	_, err = io.ReadFull(stream, body)
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "ws-telegram" {
		t.Fatalf("expected echo, got %q", body)
	}
}

func TestRelayWebSocketWithPrivacyCoreEnabled(t *testing.T) {
	echoLn := startEchoDC(t)
	defer echoLn.Close()
	host, port := splitHostPort(t, echoLn.Addr().String())
	privacyCfg := privacycore.DefaultConfig()
	privacyCfg.Enabled = true
	privacyCfg.Padding.Enabled = true
	privacyCfg.Padding.MinPad = 8
	privacyCfg.Padding.MaxPad = 8
	privacyCfg.Padding.MaxOverheadRatio = 1
	relayCfg := relayConfigForTest(true, port)
	relayCfg.PrivacyCore = privacyCfg
	relayCfg.PrivacySecret = []byte("privacy-secret")
	var pads atomic.Int64
	relayCfg.PrivacyFrameObserver = func(t privacycore.FrameType, _ int) {
		if t == privacycore.FramePAD {
			pads.Add(1)
		}
	}
	relay, err := telebridge.NewRelayService(relayCfg, []byte("secret"))
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(relay.Handler())
	defer srv.Close()
	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/telebridge/ws"
	codec, err := tbauth.NewAEADCodec("k1", []byte("secret"), 30*time.Second, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	provider, err := endpoint.NewHealthAwareProvider([]endpoint.Endpoint{{Name: "relay-ws", URL: wsURL, Carrier: "websocket"}}, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	dialer, err := telebridge.NewClientDialer(telebridge.ClientOptions{
		Sessions: telebridge.NewSessionManager(telebridge.SessionLimits{
			MaxConcurrent: 16,
			OpenTimeout:   5 * time.Second,
			IdleTimeout:   time.Minute,
			DrainTimeout:  time.Second,
			MaxLifetime:   time.Minute,
		}),
		Carrier:       carrier.NewWebSocketCarrier(5 * time.Second),
		Auth:          codec,
		Endpoints:     provider,
		Policy:        telebridge.NewClientPolicyWithRules([]int{port}, false, false, false, true),
		PrivacyCore:   privacyCfg,
		PrivacySecret: []byte("privacy-secret"),
	})
	if err != nil {
		t.Fatal(err)
	}
	stream, err := dialer.DialStream(context.Background(), transport.Target{Host: host, Port: port})
	if err != nil {
		t.Fatalf("dial websocket privacy: %v", err)
	}
	defer stream.Close()
	if _, err := stream.Write([]byte("ws-privacy")); err != nil {
		t.Fatal(err)
	}
	body := make([]byte, len("ws-privacy"))
	_, err = io.ReadFull(stream, body)
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "ws-privacy" {
		t.Fatalf("expected echo, got %q", body)
	}
	if pads.Load() == 0 {
		t.Fatal("expected PAD frame over websocket privacy path")
	}
}

func TestFallbackCarrierUsesWebSocketAfterH2NetworkFailure(t *testing.T) {
	echoLn := startEchoDC(t)
	defer echoLn.Close()
	host, port := splitHostPort(t, echoLn.Addr().String())
	relay := newRelayForTest(t, true, port)
	srv := httptest.NewServer(relay.Handler())
	defer srv.Close()
	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/telebridge/ws"
	codec, err := tbauth.NewAEADCodec("k1", []byte("secret"), 30*time.Second, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	provider, err := endpoint.NewHealthAwareProvider([]endpoint.Endpoint{{Name: "bad-h2", URL: "http://127.0.0.1:1/telebridge/stream", Carrier: "h2_post"}}, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	dialer, err := telebridge.NewClientDialer(telebridge.ClientOptions{
		Sessions: telebridge.NewSessionManager(telebridge.SessionLimits{
			MaxConcurrent: 16,
			OpenTimeout:   500 * time.Millisecond,
			IdleTimeout:   time.Minute,
			DrainTimeout:  time.Second,
			MaxLifetime:   time.Minute,
		}),
		Carrier: &carrier.FallbackCarrier{
			Primary:          carrier.NewH2PostCarrier(200 * time.Millisecond),
			Fallback:         carrier.NewWebSocketCarrier(2 * time.Second),
			FallbackEndpoint: endpoint.Endpoint{Name: "relay-ws", URL: wsURL, Carrier: "websocket"},
		},
		Auth:      codec,
		Endpoints: provider,
		Policy:    telebridge.NewClientPolicyWithRules([]int{port}, false, false, false, true),
	})
	if err != nil {
		t.Fatal(err)
	}
	stream, err := dialer.DialStream(context.Background(), transport.Target{Host: host, Port: port})
	if err != nil {
		t.Fatalf("expected websocket fallback: %v", err)
	}
	defer stream.Close()
	if _, err := stream.Write([]byte("fallback")); err != nil {
		t.Fatal(err)
	}
	body := make([]byte, len("fallback"))
	_, err = io.ReadFull(stream, body)
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "fallback" {
		t.Fatalf("expected fallback echo, got %q", body)
	}
}

func TestWebSocketCarrierRejectsTokenOrMetadataInURL(t *testing.T) {
	_, err := carrier.NewWebSocketCarrier(time.Second).Open(context.Background(), endpoint.Endpoint{Name: "bad", URL: "ws://example.invalid/telebridge/ws?token=secret"}, carrier.StreamSpec{})
	if err == nil {
		t.Fatal("expected websocket endpoint URL query rejection")
	}
}

func TestRelayStreamsWithPrivacyCoreEnabled(t *testing.T) {
	echoLn := startEchoDC(t)
	defer echoLn.Close()
	host, port := splitHostPort(t, echoLn.Addr().String())
	privacyCfg := privacycore.DefaultConfig()
	privacyCfg.Enabled = true
	privacyCfg.Padding.Enabled = true
	privacyCfg.Padding.MinPad = 8
	privacyCfg.Padding.MaxPad = 8
	privacyCfg.Padding.MaxOverheadRatio = 1

	relayCfg := relayConfigForTest(true, port)
	relayCfg.PrivacyCore = privacyCfg
	relayCfg.PrivacySecret = []byte("privacy-secret")
	var pads atomic.Int64
	relayCfg.PrivacyFrameObserver = func(t privacycore.FrameType, _ int) {
		if t == privacycore.FramePAD {
			pads.Add(1)
		}
	}
	relay, err := telebridge.NewRelayService(relayCfg, []byte("secret"))
	if err != nil {
		t.Fatalf("new relay: %v", err)
	}
	srv := httptest.NewServer(relay.Handler())
	defer srv.Close()

	provider, err := endpoint.NewHealthAwareProvider([]endpoint.Endpoint{{
		Name:    "relay",
		URL:     srv.URL + "/telebridge/stream",
		Carrier: "h2_post",
	}}, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	codec, err := tbauth.NewAEADCodec("k1", []byte("secret"), 30*time.Second, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	dialer, err := telebridge.NewClientDialer(telebridge.ClientOptions{
		Sessions: telebridge.NewSessionManager(telebridge.SessionLimits{
			MaxConcurrent: 16,
			OpenTimeout:   5 * time.Second,
			IdleTimeout:   time.Minute,
			DrainTimeout:  time.Second,
			MaxLifetime:   time.Minute,
		}),
		Carrier:       carrier.NewH2PostCarrier(5 * time.Second),
		Auth:          codec,
		Endpoints:     provider,
		Policy:        telebridge.NewClientPolicyWithRules([]int{port}, false, false, false, true),
		PrivacyCore:   privacyCfg,
		PrivacySecret: []byte("privacy-secret"),
	})
	if err != nil {
		t.Fatal(err)
	}
	stream, err := dialer.DialStream(context.Background(), transport.Target{Host: host, Port: port})
	if err != nil {
		t.Fatalf("dial privacy telebridge: %v", err)
	}
	defer stream.Close()
	if _, err := stream.Write([]byte("privacy")); err != nil {
		t.Fatalf("write: %v", err)
	}
	if hc, ok := stream.(transport.HalfCloser); ok {
		_ = hc.CloseWrite()
	}
	body, err := io.ReadAll(stream)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if string(body) != "privacy" {
		t.Fatalf("expected privacy echo, got %q", string(body))
	}
	if pads.Load() == 0 {
		t.Fatal("expected relay to observe and discard at least one PAD frame")
	}
}

func TestRelayStreamsWithPrivacyCoreTimingEnabled(t *testing.T) {
	echoLn, firstByteAt := startTimedEchoDC(t)
	defer echoLn.Close()
	host, port := splitHostPort(t, echoLn.Addr().String())
	privacyCfg := privacycore.DefaultConfig()
	privacyCfg.Enabled = true
	privacyCfg.Timing.Enabled = true
	privacyCfg.Timing.MinDelay = 25 * time.Millisecond
	privacyCfg.Timing.MaxDelay = 35 * time.Millisecond
	relayCfg := relayConfigForTest(true, port)
	relayCfg.PrivacyCore = privacyCfg
	relayCfg.PrivacySecret = []byte("privacy-secret")
	relay, err := telebridge.NewRelayService(relayCfg, []byte("secret"))
	if err != nil {
		t.Fatalf("new relay: %v", err)
	}
	srv := httptest.NewServer(relay.Handler())
	defer srv.Close()
	provider, err := endpoint.NewHealthAwareProvider([]endpoint.Endpoint{{
		Name:    "relay",
		URL:     srv.URL + "/telebridge/stream",
		Carrier: "h2_post",
	}}, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	codec, err := tbauth.NewAEADCodec("k1", []byte("secret"), 30*time.Second, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	dialer, err := telebridge.NewClientDialer(telebridge.ClientOptions{
		Sessions: telebridge.NewSessionManager(telebridge.SessionLimits{
			MaxConcurrent: 16,
			OpenTimeout:   5 * time.Second,
			IdleTimeout:   time.Minute,
			DrainTimeout:  time.Second,
			MaxLifetime:   time.Minute,
		}),
		Carrier:       carrier.NewH2PostCarrier(5 * time.Second),
		Auth:          codec,
		Endpoints:     provider,
		Policy:        telebridge.NewClientPolicyWithRules([]int{port}, false, false, false, true),
		PrivacyCore:   privacyCfg,
		PrivacySecret: []byte("privacy-secret"),
	})
	if err != nil {
		t.Fatal(err)
	}
	stream, err := dialer.DialStream(context.Background(), transport.Target{Host: host, Port: port})
	if err != nil {
		t.Fatalf("dial privacy telebridge: %v", err)
	}
	defer stream.Close()
	start := time.Now()
	if _, err := stream.Write([]byte("timing")); err != nil {
		t.Fatalf("write: %v", err)
	}
	if hc, ok := stream.(transport.HalfCloser); ok {
		_ = hc.CloseWrite()
	}
	select {
	case seen := <-firstByteAt:
		elapsed := seen.Sub(start)
		if elapsed < 20*time.Millisecond || elapsed > 500*time.Millisecond {
			t.Fatalf("expected timing delay within bounds, got %s", elapsed)
		}
	case <-time.After(time.Second):
		t.Fatal("fake Telegram DC did not receive timed payload")
	}
}

func TestPrivacyCoreClientFailsWhenRelayDoesNotAccept(t *testing.T) {
	echoLn := startEchoDC(t)
	defer echoLn.Close()
	host, port := splitHostPort(t, echoLn.Addr().String())
	relay := newRelayForTest(t, true, port)
	srv := httptest.NewServer(relay.Handler())
	defer srv.Close()
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/telebridge/stream", strings.NewReader(""))
	req.Header.Set("X-TeleBridge-Route", makeRouteToken(t, host, port, "nonce-disabled-relay-old"))
	req.Header.Set("X-0Spaggeties-Privacy-Core", privacycore.WireVersion)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected privacy-enabled client request to fail when relay does not accept Privacy Core, got %d", resp.StatusCode)
	}
}

func newRelayForTest(t *testing.T, allowLoopback bool, extraPort int) *telebridge.RelayService {
	t.Helper()
	cfg := relayConfigForTest(allowLoopback, extraPort)
	relay, err := telebridge.NewRelayService(cfg, []byte("secret"))
	if err != nil {
		t.Fatalf("new relay: %v", err)
	}
	return relay
}

func relayConfigForTest(allowLoopback bool, extraPort int) telebridge.TeleBridgeConfig {
	ports := []int{80, 443, 5222}
	if extraPort > 0 {
		ports = append(ports, extraPort)
	}
	cfg := telebridge.TeleBridgeConfig{
		Role: "relay",
		Auth: telebridge.AuthConfig{
			KeyID:     "k1",
			TokenTTL:  30 * time.Second,
			ClockSkew: 5 * time.Second,
		},
		Replay: telebridge.ReplayConfig{
			MaxEntries: 1000,
		},
		Policy: telebridge.PolicyConfig{
			AllowPorts:       ports,
			DenyPrivateRange: !allowLoopback,
			DenyLoopback:     !allowLoopback,
			DenyLinkLocal:    !allowLoopback,
			DenyMulticast:    true,
		},
		Server: telebridge.RelayServerConf{
			H2Path:     "/telebridge/stream",
			HealthPath: "/health",
		},
		Limits: telebridge.RelayLimits{
			MaxConcurrentSessions: 16,
			MaxSessionDuration:    10 * time.Second,
			DialTimeout:           2 * time.Second,
		},
	}
	return cfg
}

func makeRouteToken(t *testing.T, host string, port int, nonce string) string {
	t.Helper()
	codec, err := tbauth.NewAEADCodec("k1", []byte("secret"), 30*time.Second, 5*time.Second)
	if err != nil {
		t.Fatalf("new codec: %v", err)
	}
	token, err := codec.SealRoute(tbauth.RouteMeta{
		Version:    1,
		SessionID:  "s1",
		TargetHost: host,
		TargetPort: port,
		ClientID:   "c1",
		IssuedAt:   time.Now().Unix(),
		ExpiresAt:  time.Now().Add(10 * time.Second).Unix(),
		NonceID:    nonce,
		KeyID:      "k1",
	})
	if err != nil {
		t.Fatalf("seal token: %v", err)
	}
	return token
}

func startEchoDC(t *testing.T) net.Listener {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				_, _ = io.Copy(c, c)
			}(conn)
		}
	}()
	return ln
}

func startTimedEchoDC(t *testing.T) (net.Listener, <-chan time.Time) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	firstByteAt := make(chan time.Time, 1)
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				buf := make([]byte, 1024)
				first := true
				for {
					n, err := c.Read(buf)
					if n > 0 {
						if first {
							first = false
							firstByteAt <- time.Now()
						}
						_, _ = c.Write(buf[:n])
					}
					if err != nil {
						return
					}
				}
			}(conn)
		}
	}()
	return ln, firstByteAt
}

func startCountingDC(t *testing.T) (net.Listener, *atomic.Int64) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	var accepts atomic.Int64
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			accepts.Add(1)
			_ = conn.Close()
		}
	}()
	return ln, &accepts
}

func splitHostPort(t *testing.T, addr string) (string, int) {
	t.Helper()
	host, portRaw, err := net.SplitHostPort(addr)
	if err != nil {
		t.Fatalf("split: %v", err)
	}
	port, err := strconv.Atoi(portRaw)
	if err != nil {
		t.Fatalf("atoi: %v", err)
	}
	return host, port
}

type zeroReader struct{}

func (zeroReader) Read(_ []byte) (int, error) { return 0, io.EOF }

type stringReader string

func (s stringReader) Read(p []byte) (int, error) {
	if len(s) == 0 {
		return 0, io.EOF
	}
	n := copy(p, []byte(s))
	return n, io.EOF
}
