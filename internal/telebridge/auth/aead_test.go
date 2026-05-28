package auth_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"falafel/internal/telebridge/auth"
)

func TestAEADCodecRoundTrip(t *testing.T) {
	codec, err := auth.NewAEADCodec("k1", []byte("secret"), 30*time.Second, 5*time.Second)
	if err != nil {
		t.Fatalf("new codec: %v", err)
	}
	token, err := codec.SealRoute(auth.RouteMeta{
		Version:    1,
		SessionID:  "s1",
		TargetHost: "149.154.167.50",
		TargetPort: 443,
		ClientID:   "c1",
		IssuedAt:   time.Now().Unix(),
		ExpiresAt:  time.Now().Add(10 * time.Second).Unix(),
		NonceID:    "n1",
		KeyID:      "k1",
	})
	if err != nil {
		t.Fatalf("seal: %v", err)
	}
	meta, err := codec.OpenRoute(token)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if meta.TargetHost != "149.154.167.50" || meta.TargetPort != 443 {
		t.Fatalf("unexpected meta: %+v", meta)
	}
}

func TestAEADCodecExpiredRejected(t *testing.T) {
	codec, _ := auth.NewAEADCodec("k1", []byte("secret"), 30*time.Second, 1*time.Second)
	_, err := codec.SealRoute(auth.RouteMeta{
		Version:    1,
		SessionID:  "s1",
		TargetHost: "149.154.167.50",
		TargetPort: 443,
		ClientID:   "c1",
		IssuedAt:   time.Now().Add(-20 * time.Second).Unix(),
		ExpiresAt:  time.Now().Add(-10 * time.Second).Unix(),
		NonceID:    "n1",
		KeyID:      "k1",
	})
	if err == nil || !errors.Is(err, auth.ErrExpired) {
		t.Fatalf("expected expired token rejection, got %v", err)
	}
}

func TestAEADCodecWrongKeyRejected(t *testing.T) {
	a, _ := auth.NewAEADCodec("k1", []byte("secret"), 30*time.Second, 1*time.Second)
	b, _ := auth.NewAEADCodec("k2", []byte("secret"), 30*time.Second, 1*time.Second)
	token, _ := a.SealRoute(auth.RouteMeta{
		Version:    1,
		SessionID:  "s1",
		TargetHost: "149.154.167.50",
		TargetPort: 443,
		ClientID:   "c1",
		IssuedAt:   time.Now().Unix(),
		ExpiresAt:  time.Now().Add(10 * time.Second).Unix(),
		NonceID:    "n1",
		KeyID:      "k1",
	})
	_, err := b.OpenRoute(token)
	if err == nil || !errors.Is(err, auth.ErrUnknownKey) {
		t.Fatalf("expected key rejection, got %v", err)
	}
}

func TestReplayCacheRejectsDuplicate(t *testing.T) {
	cache := auth.NewMemoryReplayCache(100)
	exp := time.Now().Add(30 * time.Second)
	seen, err := cache.SeenOrStore(context.Background(), "telebridge/telebridge_stream/relay-001/k1", "nonce-1", exp)
	if err != nil {
		t.Fatalf("first store: %v", err)
	}
	if seen {
		t.Fatal("first nonce insert must not be seen")
	}
	seen, err = cache.SeenOrStore(context.Background(), "telebridge/telebridge_stream/relay-001/k1", "nonce-1", exp)
	if err != nil {
		t.Fatalf("second store: %v", err)
	}
	if !seen {
		t.Fatal("second nonce insert must be seen")
	}
}
