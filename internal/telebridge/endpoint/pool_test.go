package endpoint_test

import (
	"context"
	"errors"
	"testing"
	"time"

	coreendpoint "falafel/internal/endpoint"
	"falafel/internal/telebridge/endpoint"
)

func TestHealthAwareProviderPickAndCooldown(t *testing.T) {
	p, err := endpoint.NewHealthAwareProvider([]endpoint.Endpoint{
		{Name: "a", URL: "https://a.example/telebridge/stream"},
		{Name: "b", URL: "https://b.example/telebridge/stream"},
	}, 80*time.Millisecond)
	if err != nil {
		t.Fatalf("new provider: %v", err)
	}
	a, err := p.Pick(context.Background(), "stream")
	if err != nil {
		t.Fatalf("pick a: %v", err)
	}
	p.Report(context.Background(), a, endpoint.DialResult{Err: errors.New("boom")})
	next, err := p.Pick(context.Background(), "stream")
	if err != nil {
		t.Fatalf("pick next: %v", err)
	}
	if next.Name == a.Name {
		t.Fatalf("expected cooldown skip for %q", a.Name)
	}
	time.Sleep(100 * time.Millisecond)
	if _, err := p.Pick(context.Background(), "stream"); err != nil {
		t.Fatalf("pick after cooldown: %v", err)
	}
}

func TestHealthAwareProviderClassifiesFailures(t *testing.T) {
	p, err := endpoint.NewHealthAwareProvider([]endpoint.Endpoint{{Name: "a", URL: "https://a.example"}}, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	ep, _ := p.Pick(context.Background(), "stream")
	p.Report(context.Background(), ep, endpoint.DialResult{Err: authFailure{}})
	if got := p.State("a"); got != coreendpoint.StateUnknown {
		t.Fatalf("auth failure must not cooldown endpoint, got %s", got)
	}
	p.Report(context.Background(), ep, endpoint.DialResult{Err: errors.New("x509: certificate signed by unknown authority")})
	if got := p.State("a"); got != coreendpoint.StateUnhealthy {
		t.Fatalf("TLS failure should hard-degrade endpoint, got %s", got)
	}
}

func TestHealthAwareProviderNetworkTimeoutCooldown(t *testing.T) {
	p, err := endpoint.NewHealthAwareProvider([]endpoint.Endpoint{{Name: "a", URL: "https://a.example"}}, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	ep, _ := p.Pick(context.Background(), "stream")
	p.Report(context.Background(), ep, endpoint.DialResult{Err: timeoutErr{}})
	if got := p.State("a"); got != coreendpoint.StateCooldown {
		t.Fatalf("network timeout should cooldown endpoint, got %s", got)
	}
}

type authFailure struct{}

func (authFailure) Error() string             { return "status 403" }
func (authFailure) AuthOrPolicyFailure() bool { return true }

type timeoutErr struct{}

func (timeoutErr) Error() string   { return "timeout" }
func (timeoutErr) Timeout() bool   { return true }
func (timeoutErr) Temporary() bool { return true }
