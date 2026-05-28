package cdnfinalizer_test

import (
	"encoding/base64"
	"errors"
	"strings"
	"testing"
	"time"

	"falafel/internal/cdnfinalizer"
)

func TestAuthCodecSealOpen(t *testing.T) {
	codec, err := cdnfinalizer.NewAuthCodec("k1", []byte("secret"), 30*time.Second, 10*time.Second, "finalizer-prod-1")
	if err != nil {
		t.Fatalf("new codec: %v", err)
	}
	token, err := codec.Seal(cdnfinalizer.RouteMeta{
		Version:     1,
		SessionID:   "s1",
		TargetHost:  "example.com",
		TargetPort:  443,
		FinalizerID: "f1",
		IssuedAt:    time.Now().Unix(),
		ExpiresAt:   time.Now().Add(15 * time.Second).Unix(),
		NonceID:     "n1",
	})
	if err != nil {
		t.Fatalf("seal: %v", err)
	}
	meta, err := codec.Open(token)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if meta.TargetHost != "example.com" || meta.TargetPort != 443 {
		t.Fatalf("unexpected meta: %+v", meta)
	}
}

func TestAuthCodecRejectsExpired(t *testing.T) {
	codec, _ := cdnfinalizer.NewAuthCodec("k1", []byte("secret"), 30*time.Second, 1*time.Second, "finalizer-prod-1")
	_, err := codec.Seal(cdnfinalizer.RouteMeta{
		Version:    1,
		SessionID:  "s1",
		TargetHost: "example.com",
		TargetPort: 443,
		IssuedAt:   time.Now().Add(-40 * time.Second).Unix(),
		ExpiresAt:  time.Now().Add(-20 * time.Second).Unix(),
		NonceID:    "n1",
	})
	if err == nil || !errors.Is(err, cdnfinalizer.ErrTokenExpired) {
		t.Fatalf("expected expired token rejection, got %v", err)
	}
}

func TestAuthCodecRejectsTampered(t *testing.T) {
	codec, _ := cdnfinalizer.NewAuthCodec("k1", []byte("secret"), 30*time.Second, 1*time.Second, "finalizer-prod-1")
	token, err := codec.Seal(cdnfinalizer.RouteMeta{
		Version:    1,
		SessionID:  "s1",
		TargetHost: "example.com",
		TargetPort: 443,
		IssuedAt:   time.Now().Unix(),
		ExpiresAt:  time.Now().Add(10 * time.Second).Unix(),
		NonceID:    "n1",
	})
	if err != nil {
		t.Fatalf("seal: %v", err)
	}
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(token, "fl1."))
	if err != nil {
		t.Fatalf("decode token: %v", err)
	}
	raw[len(raw)-1] ^= 0x01
	bad := "fl1." + base64.RawURLEncoding.EncodeToString(raw)
	if _, err := codec.Open(bad); err == nil {
		t.Fatal("expected tampered token to be rejected")
	}
}

func TestAuthCodecRejectsWrongKeyID(t *testing.T) {
	codecA, _ := cdnfinalizer.NewAuthCodec("k1", []byte("secret"), 30*time.Second, 1*time.Second, "finalizer-prod-1")
	codecB, _ := cdnfinalizer.NewAuthCodec("k2", []byte("secret"), 30*time.Second, 1*time.Second, "finalizer-prod-1")
	token, err := codecA.Seal(cdnfinalizer.RouteMeta{
		Version:    1,
		SessionID:  "s1",
		TargetHost: "example.com",
		TargetPort: 443,
		IssuedAt:   time.Now().Unix(),
		ExpiresAt:  time.Now().Add(10 * time.Second).Unix(),
		NonceID:    "n1",
	})
	if err != nil {
		t.Fatalf("seal: %v", err)
	}
	_, err = codecB.Open(token)
	if err == nil || !errors.Is(err, cdnfinalizer.ErrKeyIDMismatch) {
		t.Fatalf("expected key id mismatch, got %v", err)
	}
}
