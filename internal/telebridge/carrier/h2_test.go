package carrier_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"falafel/internal/telebridge/carrier"
	"falafel/internal/telebridge/endpoint"
	"falafel/internal/transport"
)

func TestH2CarrierOpenStream(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "bad method", http.StatusMethodNotAllowed)
			return
		}
		if r.Header.Get("X-TeleBridge-Route") == "" {
			http.Error(w, "missing route", http.StatusUnauthorized)
			return
		}
		if err := http.NewResponseController(w).EnableFullDuplex(); err != nil {
			http.Error(w, "duplex", http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusOK)
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		_, _ = io.Copy(w, r.Body)
	}))
	defer srv.Close()
	c := carrier.NewH2PostCarrier(5 * time.Second)
	stream, err := c.Open(context.Background(), endpoint.Endpoint{
		Name:       "relay",
		URL:        srv.URL,
		HostHeader: "relay.example",
	}, carrier.StreamSpec{
		SessionID:  "s1",
		TargetHost: "149.154.167.50",
		TargetPort: 443,
		RouteToken: "token",
		KeyID:      "k1",
	})
	if err != nil {
		t.Fatalf("open stream: %v", err)
	}
	defer stream.Close()
	if _, err := stream.Write([]byte("ping")); err != nil {
		t.Fatalf("write: %v", err)
	}
	if hc, ok := stream.(transport.HalfCloser); ok {
		_ = hc.CloseWrite()
	}
	reply, err := io.ReadAll(stream)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if string(reply) != "ping" {
		t.Fatalf("expected ping echo, got %q", reply)
	}
}
