package auth

import (
	"context"
	"sync"
	"time"
)

type ReplayCache interface {
	SeenOrStore(ctx context.Context, namespace string, nonceID string, expiresAt time.Time) (bool, error)
}

type MemoryReplayCache struct {
	mu         sync.Mutex
	maxEntries int
	entries    map[string]time.Time
}

func NewMemoryReplayCache(maxEntries int) *MemoryReplayCache {
	if maxEntries <= 0 {
		maxEntries = 10000
	}
	return &MemoryReplayCache{
		maxEntries: maxEntries,
		entries:    make(map[string]time.Time, maxEntries),
	}
}

func (c *MemoryReplayCache) SeenOrStore(_ context.Context, namespace string, nonceID string, expiresAt time.Time) (bool, error) {
	key := namespace + "|" + nonceID
	now := time.Now()
	c.mu.Lock()
	defer c.mu.Unlock()
	for cachedKey, exp := range c.entries {
		if now.After(exp) {
			delete(c.entries, cachedKey)
		}
	}
	if _, ok := c.entries[key]; ok {
		return true, nil
	}
	if len(c.entries) >= c.maxEntries {
		for cachedKey := range c.entries {
			delete(c.entries, cachedKey)
			break
		}
	}
	c.entries[key] = expiresAt
	return false, nil
}
