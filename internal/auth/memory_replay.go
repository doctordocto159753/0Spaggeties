package auth

import (
	"context"
	"sync"
	"time"
)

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
	for entryKey, exp := range c.entries {
		if now.After(exp) {
			delete(c.entries, entryKey)
		}
	}
	if _, ok := c.entries[key]; ok {
		return true, nil
	}
	if len(c.entries) >= c.maxEntries {
		for entryKey := range c.entries {
			delete(c.entries, entryKey)
			break
		}
	}
	c.entries[key] = expiresAt
	return false, nil
}
