package telebridge

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"
)

func TestRunHybridCancelsClientWhenRelayFails(t *testing.T) {
	clientStarted := make(chan string, 1)
	relayErr := errors.New("relay failed")
	svc := &Service{
		runClientOverride: func(ctx context.Context) error {
			ln, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				return err
			}
			clientStarted <- ln.Addr().String()
			<-ctx.Done()
			_ = ln.Close()
			return ctx.Err()
		},
		runRelayOverride: func(ctx context.Context) error {
			addr := <-clientStarted
			waitForHybridOpen(t, addr, 2*time.Second)
			clientStarted <- addr
			return relayErr
		},
	}

	err := svc.runHybrid(context.Background())
	if !errors.Is(err, relayErr) {
		t.Fatalf("expected relay error, got %v", err)
	}
	waitForHybridClosed(t, <-clientStarted, 2*time.Second)
}

func TestRunHybridCancelsRelayWhenClientFails(t *testing.T) {
	relayStarted := make(chan string, 1)
	clientErr := errors.New("client failed")
	svc := &Service{
		runRelayOverride: func(ctx context.Context) error {
			ln, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				return err
			}
			relayStarted <- ln.Addr().String()
			<-ctx.Done()
			_ = ln.Close()
			return ctx.Err()
		},
		runClientOverride: func(ctx context.Context) error {
			addr := <-relayStarted
			waitForHybridOpen(t, addr, 2*time.Second)
			relayStarted <- addr
			return clientErr
		},
	}

	err := svc.runHybrid(context.Background())
	if !errors.Is(err, clientErr) {
		t.Fatalf("expected client error, got %v", err)
	}
	waitForHybridClosed(t, <-relayStarted, 2*time.Second)
}

func waitForHybridOpen(t *testing.T, addr string, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		conn, err := net.DialTimeout("tcp", addr, 50*time.Millisecond)
		if err == nil {
			_ = conn.Close()
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("listener did not open on %s", addr)
}

func waitForHybridClosed(t *testing.T, addr string, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		conn, err := net.DialTimeout("tcp", addr, 50*time.Millisecond)
		if err != nil {
			return
		}
		_ = conn.Close()
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("listener still reachable on %s", addr)
}
