package replay

import (
	"context"
	"sync"
	"time"
)

type MemoryBackend struct {
	mu      sync.Mutex
	ttl     time.Duration
	entries map[string]time.Time
}

func NewMemoryBackend(cfg Config) *MemoryBackend {
	cfg.ApplyDefaults()
	return &MemoryBackend{ttl: cfg.TTL, entries: make(map[string]time.Time)}
}

func (m *MemoryBackend) SeenOrStore(_ context.Context, namespace, nonceID string, expiresAt time.Time) (bool, error) {
	key := SafeReplayKey(namespace, nonceID)
	now := time.Now()
	if expiresAt.IsZero() || expiresAt.Before(now) {
		expiresAt = now.Add(m.ttl)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for k, exp := range m.entries {
		if now.After(exp) {
			delete(m.entries, k)
		}
	}
	if _, ok := m.entries[key]; ok {
		return true, nil
	}
	m.entries[key] = expiresAt
	return false, nil
}

func (m *MemoryBackend) Len() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.entries)
}
