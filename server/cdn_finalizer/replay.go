package cdnfinalizer

import (
	"sync"
	"time"
)

type ReplayCache interface {
	SeenOrStore(nonce string, expiresAt time.Time) bool
}

type MemoryReplayCache struct {
	mu         sync.Mutex
	entries    map[string]time.Time
	maxEntries int
}

func NewMemoryReplayCache(maxEntries int) *MemoryReplayCache {
	if maxEntries <= 0 {
		maxEntries = 10000
	}
	return &MemoryReplayCache{
		entries:    make(map[string]time.Time, maxEntries),
		maxEntries: maxEntries,
	}
}

func (c *MemoryReplayCache) SeenOrStore(nonce string, expiresAt time.Time) bool {
	now := time.Now()
	c.mu.Lock()
	defer c.mu.Unlock()
	for key, exp := range c.entries {
		if now.After(exp) {
			delete(c.entries, key)
		}
	}
	if _, ok := c.entries[nonce]; ok {
		return true
	}
	if len(c.entries) >= c.maxEntries {
		c.purgeOneExpired(now)
	}
	if len(c.entries) >= c.maxEntries {
		for key := range c.entries {
			delete(c.entries, key)
			break
		}
	}
	c.entries[nonce] = expiresAt
	return false
}

func (c *MemoryReplayCache) purgeOneExpired(now time.Time) {
	for key, exp := range c.entries {
		if now.After(exp) {
			delete(c.entries, key)
			return
		}
	}
}
