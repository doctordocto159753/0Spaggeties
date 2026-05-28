package auth_test

import (
	"context"
	"encoding/base64"
	"errors"
	"strings"
	"testing"
	"time"

	"falafel/internal/auth"
)

func testCodec(t *testing.T) auth.RouteCodec {
	t.Helper()
	keyring, err := auth.NewSingleKeyring("k1", []byte("shared-secret"))
	if err != nil {
		t.Fatalf("new keyring: %v", err)
	}
	codec, err := auth.NewRouteCodec(keyring, auth.CodecConfig{
		Profile:     "telebridge",
		Purpose:     "telebridge_stream",
		Audience:    "relay-001",
		TokenTTL:    30 * time.Second,
		MaxTokenTTL: 30 * time.Second,
		ClockSkew:   10 * time.Second,
	})
	if err != nil {
		t.Fatalf("new codec: %v", err)
	}
	return codec
}

func goodMeta() auth.RouteMeta {
	now := time.Now()
	return auth.RouteMeta{
		Version:    1,
		SessionID:  "s1",
		ClientID:   "c1",
		TargetHost: "149.154.167.50",
		TargetPort: 443,
		IssuedAt:   now.Unix(),
		ExpiresAt:  now.Add(10 * time.Second).Unix(),
		NonceID:    "nonce-1",
	}
}

func TestCodecSealOpen(t *testing.T) {
	codec := testCodec(t)
	token, err := codec.SealRoute(goodMeta())
	if err != nil {
		t.Fatalf("seal: %v", err)
	}
	meta, err := codec.OpenRoute(token)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if meta.TargetHost != "149.154.167.50" || meta.TargetPort != 443 {
		t.Fatalf("unexpected target: %+v", meta)
	}
}

func TestCodecTamperedRejected(t *testing.T) {
	codec := testCodec(t)
	token, _ := codec.SealRoute(goodMeta())
	bad := mutateToken(t, token, func(b []byte) {
		b[len(b)-1] ^= 0x01
	})
	if _, err := codec.OpenRoute(bad); err == nil {
		t.Fatal("expected tampered token rejection")
	}
}

func TestCodecUnknownKeyRejected(t *testing.T) {
	k1, _ := auth.NewSingleKeyring("k1", []byte("shared-secret"))
	codecA, _ := auth.NewRouteCodec(k1, auth.CodecConfig{
		Profile:     "telebridge",
		Purpose:     "telebridge_stream",
		Audience:    "relay-001",
		TokenTTL:    30 * time.Second,
		MaxTokenTTL: 30 * time.Second,
		ClockSkew:   10 * time.Second,
	})
	k2, _ := auth.NewSingleKeyring("k2", []byte("shared-secret"))
	codecB, _ := auth.NewRouteCodec(k2, auth.CodecConfig{
		Profile:     "telebridge",
		Purpose:     "telebridge_stream",
		Audience:    "relay-001",
		TokenTTL:    30 * time.Second,
		MaxTokenTTL: 30 * time.Second,
		ClockSkew:   10 * time.Second,
	})
	token, _ := codecA.SealRoute(goodMeta())
	if _, err := codecB.OpenRoute(token); err == nil || !errors.Is(err, auth.ErrUnknownKey) {
		t.Fatalf("expected unknown key, got %v", err)
	}
}

func TestCodecWrongPurposeRejected(t *testing.T) {
	keyring, _ := auth.NewSingleKeyring("k1", []byte("shared-secret"))
	codecA, _ := auth.NewRouteCodec(keyring, auth.CodecConfig{
		Profile:     "telebridge",
		Purpose:     "telebridge_stream",
		Audience:    "relay-001",
		TokenTTL:    30 * time.Second,
		MaxTokenTTL: 30 * time.Second,
		ClockSkew:   10 * time.Second,
	})
	codecB, _ := auth.NewRouteCodec(keyring, auth.CodecConfig{
		Profile:     "telebridge",
		Purpose:     "cdn_finalizer_stream",
		Audience:    "relay-001",
		TokenTTL:    30 * time.Second,
		MaxTokenTTL: 30 * time.Second,
		ClockSkew:   10 * time.Second,
	})
	token, _ := codecA.SealRoute(goodMeta())
	if _, err := codecB.OpenRoute(token); err == nil {
		t.Fatal("expected wrong purpose rejection")
	}
}

func TestCodecWrongAudienceRejected(t *testing.T) {
	keyring, _ := auth.NewSingleKeyring("k1", []byte("shared-secret"))
	codecA, _ := auth.NewRouteCodec(keyring, auth.CodecConfig{
		Profile:     "telebridge",
		Purpose:     "telebridge_stream",
		Audience:    "relay-001",
		TokenTTL:    30 * time.Second,
		MaxTokenTTL: 30 * time.Second,
		ClockSkew:   10 * time.Second,
	})
	codecB, _ := auth.NewRouteCodec(keyring, auth.CodecConfig{
		Profile:     "telebridge",
		Purpose:     "telebridge_stream",
		Audience:    "relay-002",
		TokenTTL:    30 * time.Second,
		MaxTokenTTL: 30 * time.Second,
		ClockSkew:   10 * time.Second,
	})
	token, _ := codecA.SealRoute(goodMeta())
	if _, err := codecB.OpenRoute(token); err == nil {
		t.Fatal("expected wrong audience rejection")
	}
}

func TestCodecExpiredRejected(t *testing.T) {
	codec := testCodec(t)
	now := time.Now()
	meta := goodMeta()
	meta.IssuedAt = now.Add(-20 * time.Second).Unix()
	meta.ExpiresAt = now.Add(-10 * time.Second).Unix()
	if _, err := codec.SealRoute(meta); err == nil || !errors.Is(err, auth.ErrTokenExpired) {
		t.Fatalf("expected expired token rejection at seal, got %v", err)
	}
}

func TestCodecFutureRejected(t *testing.T) {
	codec := testCodec(t)
	now := time.Now()
	meta := goodMeta()
	meta.IssuedAt = now.Add(20 * time.Second).Unix()
	meta.ExpiresAt = now.Add(25 * time.Second).Unix()
	if _, err := codec.SealRoute(meta); err == nil || !errors.Is(err, auth.ErrTokenNotYetValid) {
		t.Fatalf("expected future token rejection at seal, got %v", err)
	}
}

func TestCodecExcessiveTTLRejected(t *testing.T) {
	codec := testCodec(t)
	now := time.Now()
	meta := goodMeta()
	meta.IssuedAt = now.Unix()
	meta.ExpiresAt = now.Add(10 * time.Minute).Unix()
	if _, err := codec.SealRoute(meta); err == nil || !errors.Is(err, auth.ErrTokenTTLExceeded) {
		t.Fatalf("expected ttl exceeded, got %v", err)
	}
}

func TestCodecOversizedRejected(t *testing.T) {
	codec := testCodec(t)
	meta := goodMeta()
	meta.ClientID = strings.Repeat("x", 10000)
	if _, err := codec.SealRoute(meta); err == nil || !errors.Is(err, auth.ErrTokenTooLarge) {
		t.Fatalf("expected token too large, got %v", err)
	}
}

func TestCodecUnsupportedVersionRejected(t *testing.T) {
	codec := testCodec(t)
	token, _ := codec.SealRoute(goodMeta())
	mut := mutateToken(t, token, func(b []byte) {
		b[2] = 9
	})
	if _, err := codec.OpenRoute(mut); err == nil || !errors.Is(err, auth.ErrTokenUnsupported) {
		t.Fatalf("expected unsupported version, got %v", err)
	}
}

func TestCodecUnsupportedAlgorithmRejected(t *testing.T) {
	codec := testCodec(t)
	token, _ := codec.SealRoute(goodMeta())
	mut := mutateToken(t, token, func(b []byte) {
		b[3] = 9
	})
	if _, err := codec.OpenRoute(mut); err == nil || !errors.Is(err, auth.ErrTokenUnsupported) {
		t.Fatalf("expected unsupported alg, got %v", err)
	}
}

func TestReplayNamespaceSeparation(t *testing.T) {
	keyring, _ := auth.NewSingleKeyring("k1", []byte("shared-secret"))
	replay := auth.NewMemoryReplayCache(100)
	cfg := auth.CodecConfig{
		Profile:     "telebridge",
		Purpose:     "telebridge_stream",
		Audience:    "relay-001",
		TokenTTL:    30 * time.Second,
		MaxTokenTTL: 30 * time.Second,
		ClockSkew:   10 * time.Second,
		Replay:      replay,
	}
	codecA, _ := auth.NewRouteCodec(keyring, cfg)
	token, _ := codecA.SealRoute(goodMeta())
	if _, err := codecA.OpenRouteWithReplay(context.Background(), token); err != nil {
		t.Fatalf("first open with replay: %v", err)
	}
	if _, err := codecA.OpenRouteWithReplay(context.Background(), token); err == nil || !errors.Is(err, auth.ErrTokenReplay) {
		t.Fatalf("expected replay reject, got %v", err)
	}
	other, _ := auth.NewRouteCodec(keyring, auth.CodecConfig{
		Profile:     "telebridge",
		Purpose:     "telebridge_stream",
		Audience:    "relay-OTHER",
		TokenTTL:    30 * time.Second,
		MaxTokenTTL: 30 * time.Second,
		ClockSkew:   10 * time.Second,
		Replay:      replay,
	})
	otherToken, _ := other.SealRoute(goodMeta())
	if _, err := other.OpenRouteWithReplay(context.Background(), otherToken); err != nil {
		t.Fatalf("other namespace should pass first use: %v", err)
	}
}

func TestKeyRotationOldOpensNewSeals(t *testing.T) {
	now := time.Now()
	keyring, err := auth.NewKeyring("k2", []auth.Key{
		{
			ID:        "k1",
			Material:  []byte("old-secret"),
			NotBefore: now.Add(-1 * time.Hour),
			NotAfter:  now.Add(1 * time.Hour),
			Usage:     []string{auth.KeyUsageOpen},
		},
		{
			ID:        "k2",
			Material:  []byte("new-secret"),
			NotBefore: now.Add(-1 * time.Hour),
			NotAfter:  now.Add(1 * time.Hour),
			Usage:     []string{auth.KeyUsageSeal, auth.KeyUsageOpen},
		},
	})
	if err != nil {
		t.Fatalf("new keyring: %v", err)
	}
	codecNew, _ := auth.NewRouteCodec(keyring, auth.CodecConfig{
		Profile:     "cdn_finalizer",
		Purpose:     "cdn_finalizer_stream",
		Audience:    "finalizer-1",
		TokenTTL:    30 * time.Second,
		MaxTokenTTL: 30 * time.Second,
		ClockSkew:   10 * time.Second,
	})
	newToken, err := codecNew.SealRoute(goodMeta())
	if err != nil {
		t.Fatalf("seal new: %v", err)
	}
	if _, err := codecNew.OpenRoute(newToken); err != nil {
		t.Fatalf("open new: %v", err)
	}
	oldRing, _ := auth.NewSingleKeyring("k1", []byte("old-secret"))
	oldCodec, _ := auth.NewRouteCodec(oldRing, auth.CodecConfig{
		Profile:     "cdn_finalizer",
		Purpose:     "cdn_finalizer_stream",
		Audience:    "finalizer-1",
		TokenTTL:    30 * time.Second,
		MaxTokenTTL: 30 * time.Second,
		ClockSkew:   10 * time.Second,
	})
	oldToken, _ := oldCodec.SealRoute(goodMeta())
	if _, err := codecNew.OpenRoute(oldToken); err != nil {
		t.Fatalf("expected old key open support, got %v", err)
	}
}

func mutateToken(t *testing.T, token string, mutate func([]byte)) string {
	t.Helper()
	const prefix = "fl1."
	raw, err := base64.RawURLEncoding.DecodeString(token[len(prefix):])
	if err != nil {
		t.Fatalf("decode token: %v", err)
	}
	mutate(raw)
	return prefix + base64.RawURLEncoding.EncodeToString(raw)
}
