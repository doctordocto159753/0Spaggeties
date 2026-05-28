package telebridge_test

import (
	"context"
	"io"
	"net/http/httptest"
	"testing"
	"time"

	"falafel/internal/telebridge"
	tbauth "falafel/internal/telebridge/auth"
	"falafel/internal/telebridge/carrier"
	"falafel/internal/telebridge/endpoint"
	"falafel/internal/transport"
)

func TestClientDialerThroughRelayEcho(t *testing.T) {
	echoLn := startEchoDC(t)
	defer echoLn.Close()
	host, port := splitHostPort(t, echoLn.Addr().String())

	relay := newRelayForTest(t, true, port)
	relayHTTP := httptest.NewServer(relay.Handler())
	defer relayHTTP.Close()

	codec, err := tbauth.NewAEADCodec("k1", []byte("secret"), 30*time.Second, 5*time.Second)
	if err != nil {
		t.Fatalf("codec: %v", err)
	}
	provider, err := endpoint.NewHealthAwareProvider([]endpoint.Endpoint{
		{
			Name:       "relay-a",
			URL:        relayHTTP.URL + "/telebridge/stream",
			HostHeader: "relay.local",
			Carrier:    "h2_post",
		},
	}, 50*time.Millisecond)
	if err != nil {
		t.Fatalf("provider: %v", err)
	}
	dialer, err := telebridge.NewClientDialer(telebridge.ClientOptions{
		Sessions: telebridge.NewSessionManager(telebridge.SessionLimits{
			MaxConcurrent: 32,
			MaxLifetime:   5 * time.Minute,
		}),
		Carrier:   carrier.NewH2PostCarrier(5 * time.Second),
		Auth:      codec,
		Endpoints: provider,
		Policy:    telebridge.NewClientPolicyWithRules([]int{port}, false, false, false, true),
	})
	if err != nil {
		t.Fatalf("new dialer: %v", err)
	}

	stream, err := dialer.DialStream(context.Background(), transport.Target{Host: host, Port: port})
	if err != nil {
		t.Fatalf("dial stream: %v", err)
	}
	defer stream.Close()
	if _, err := stream.Write([]byte("telegram-opaque")); err != nil {
		t.Fatalf("write: %v", err)
	}
	if hc, ok := stream.(transport.HalfCloser); ok {
		_ = hc.CloseWrite()
	}
	reply, err := io.ReadAll(stream)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if string(reply) != "telegram-opaque" {
		t.Fatalf("expected echo, got %q", reply)
	}
}
