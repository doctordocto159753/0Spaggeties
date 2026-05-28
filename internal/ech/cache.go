package ech

import (
	"sync"
	"time"
)

type Cache struct {
	mu      sync.Mutex
	entries map[string]cacheEntry
}

type cacheEntry struct {
	value     []byte
	expiresAt time.Time
	reason    string
}

func NewCache() *Cache {
	return &Cache{entries: make(map[string]cacheEntry)}
}

func (c *Cache) Get(domain string, now time.Time) ([]byte, string, bool) {
	if c == nil {
		return nil, "", false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.entries[domain]
	if !ok || now.After(entry.expiresAt) {
		return nil, "", false
	}
	out := append([]byte(nil), entry.value...)
	return out, entry.reason, true
}

func (c *Cache) Put(domain string, value []byte, reason string, ttl time.Duration, now time.Time) {
	if c == nil || ttl <= 0 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.entries[domain] = cacheEntry{
		value:     append([]byte(nil), value...),
		reason:    reason,
		expiresAt: now.Add(ttl),
	}
}
