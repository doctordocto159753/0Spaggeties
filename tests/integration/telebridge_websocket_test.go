package integration_test

import (
	"context"
	"io"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"falafel/internal/telebridge"
	tbauth "falafel/internal/telebridge/auth"
	"falafel/internal/telebridge/carrier"
	"falafel/internal/telebridge/endpoint"
	"falafel/internal/transport"
	"falafel/testkit/faketelegram"
)

func TestIntegration_TeleBridge_WebSocket_FakeTelegramDC(t *testing.T) {
	dc, err := faketelegram.Start()
	if err != nil {
		t.Fatalf("start fake dc: %v", err)
	}
	defer dc.Close()
	host, port := splitHostPort(t, dc.Addr())
	relay := newRelayForIntegration(t, port)
	relayHTTP := httptest.NewServer(relay.Handler())
	defer relayHTTP.Close()
	wsURL := "ws" + strings.TrimPrefix(relayHTTP.URL, "http") + "/telebridge/ws"

	codec, err := tbauth.NewAEADCodec("k1", []byte("secret"), 30*time.Second, 5*time.Second)
	if err != nil {
		t.Fatalf("codec: %v", err)
	}
	provider, err := endpoint.NewHealthAwareProvider([]endpoint.Endpoint{{Name: "relay-ws", URL: wsURL, Carrier: "websocket"}}, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	dialer, err := telebridge.NewClientDialer(telebridge.ClientOptions{
		Sessions: telebridge.NewSessionManager(telebridge.SessionLimits{
			MaxConcurrent: 32,
			MaxLifetime:   2 * time.Minute,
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
		t.Fatalf("dial websocket stream: %v", err)
	}
	defer stream.Close()
	payload := []byte("fake-telegram-ws-roundtrip")
	if _, err := stream.Write(payload); err != nil {
		t.Fatal(err)
	}
	reply := make([]byte, len(payload))
	if _, err := io.ReadFull(stream, reply); err != nil {
		t.Fatal(err)
	}
	if string(reply) != string(payload) {
		t.Fatalf("expected %q, got %q", payload, reply)
	}
}
