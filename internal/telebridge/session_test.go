package telebridge_test

import (
	"context"
	"testing"
	"time"

	"falafel/internal/telebridge"
	"falafel/internal/transport"
)

func TestSessionManagerOpenCloseAndLimits(t *testing.T) {
	mgr := telebridge.NewSessionManager(telebridge.SessionLimits{
		MaxConcurrent: 1,
		MaxLifetime:   100 * time.Millisecond,
	})
	s1, _, err := mgr.Open(context.Background(), telebridge.StreamRequest{
		Target: transport.Target{Host: "example.com", Port: 443},
	})
	if err != nil {
		t.Fatalf("open s1: %v", err)
	}
	if _, _, err := mgr.Open(context.Background(), telebridge.StreamRequest{
		Target: transport.Target{Host: "example.org", Port: 443},
	}); err == nil {
		t.Fatal("expected session limit error")
	}
	mgr.SetState(s1.ID, telebridge.SessionActive)
	mgr.AddBytes(s1.ID, 10, 20)
	mgr.Close(s1.ID, telebridge.SessionClosed, nil)
	if got := mgr.ActiveCount(); got != 0 {
		t.Fatalf("expected no active session, got %d", got)
	}
}

func TestSessionManagerCleanupTTL(t *testing.T) {
	mgr := telebridge.NewSessionManager(telebridge.SessionLimits{
		MaxConcurrent: 2,
		MaxLifetime:   50 * time.Millisecond,
	})
	s, _, err := mgr.Open(context.Background(), telebridge.StreamRequest{
		Target: transport.Target{Host: "example.com", Port: 443},
	})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	time.Sleep(70 * time.Millisecond)
	removed := mgr.CleanupExpired(time.Now())
	if removed == 0 {
		t.Fatal("expected at least one expired session to be removed")
	}
	mgr.Close(s.ID, telebridge.SessionClosed, nil)
}
