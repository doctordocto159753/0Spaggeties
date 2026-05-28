package replay

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestMemoryDuplicateRejects(t *testing.T) {
	backend, err := NewBackend(DefaultConfig(), true)
	if err != nil {
		t.Fatal(err)
	}
	exp := time.Now().Add(time.Minute)
	seen, err := backend.SeenOrStore(context.Background(), "ns", "token-raw", exp)
	if err != nil || seen {
		t.Fatalf("first store = %v %v", seen, err)
	}
	seen, err = backend.SeenOrStore(context.Background(), "ns", "token-raw", exp)
	if err != nil || !seen {
		t.Fatalf("second store = %v %v", seen, err)
	}
}

func TestNamespaceSeparation(t *testing.T) {
	b := NewMemoryBackend(DefaultConfig())
	exp := time.Now().Add(time.Minute)
	if seen, _ := b.SeenOrStore(context.Background(), Namespace(NamespaceParts{Root: "0s", Profile: "telebridge", Purpose: "stream", Audience: "a", KeyID: "k1"}), "same", exp); seen {
		t.Fatal("first namespace should not be seen")
	}
	if seen, _ := b.SeenOrStore(context.Background(), Namespace(NamespaceParts{Root: "0s", Profile: "cdn_finalizer", Purpose: "stream", Audience: "a", KeyID: "k1"}), "same", exp); seen {
		t.Fatal("different namespace must not collide")
	}
}

func TestRedisFailClosed(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Backend = "redis"
	cfg.Redis.Addr = "127.0.0.1:6379"
	cfg.FailClosed = true
	b, err := NewBackend(cfg, true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.SeenOrStore(context.Background(), "ns", "id", time.Now().Add(time.Minute)); !errors.Is(err, ErrBackendUnavailable) {
		t.Fatalf("expected fail closed redis error, got %v", err)
	}
}

func TestNoopDevOnlyRejectedInProduction(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Backend = "noop_dev_only"
	if _, err := NewBackend(cfg, true); err == nil {
		t.Fatal("noop_dev_only must be rejected in production")
	}
	cfg.DevMode = true
	if _, err := NewBackend(cfg, true); err != nil {
		t.Fatalf("dev acknowledgement should allow noop backend: %v", err)
	}
}

func TestSafeIDDoesNotContainRawToken(t *testing.T) {
	raw := "token-secret"
	safe := SafeID(raw)
	if strings.Contains(safe, raw) || !strings.HasPrefix(safe, "sha256:") {
		t.Fatalf("unsafe replay id %q", safe)
	}
}
