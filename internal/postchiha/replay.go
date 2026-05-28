package postchiha

import (
	"container/list"
	"sync"
	"time"
)

// ReplayCache is a bounded in-memory replay store. It is intentionally
// simple — it does not coordinate across processes or isolates. For
// distributed deployments, callers should wrap or replace this struct
// with a distributed implementation. That limitation is documented in
// the postchiha README.
type ReplayCache struct {
	mu     sync.Mutex
	size   int
	now    func() time.Time
	values map[string]*list.Element
	order  *list.List
}

type replayEntry struct {
	key    string
	expiry time.Time
}

// NewReplayCache returns a cache that holds at most size entries. The
// cache evicts the oldest expired entry first; if everything is fresh
// it evicts the least recently added entry. size must be > 0.
func NewReplayCache(size int) *ReplayCache {
	if size <= 0 {
		size = 1024
	}
	return &ReplayCache{
		size:   size,
		now:    time.Now,
		values: make(map[string]*list.Element, size),
		order:  list.New(),
	}
}

// SetClock overrides the clock for tests.
func (c *ReplayCache) SetClock(now func() time.Time) { c.now = now }

// Add inserts a tracking ID with the given expiry. It returns true when
// the entry was new (request is fresh) and false when the entry already
// exists (a replay).
func (c *ReplayCache) Add(key string, expiry time.Time) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.now()
	c.purgeExpiredLocked(now)
	if elem, ok := c.values[key]; ok {
		entry := elem.Value.(*replayEntry)
		if entry.expiry.After(now) {
			return false
		}
		c.order.Remove(elem)
		delete(c.values, key)
	}
	if len(c.values) >= c.size {
		oldest := c.order.Front()
		if oldest != nil {
			old := oldest.Value.(*replayEntry)
			c.order.Remove(oldest)
			delete(c.values, old.key)
		}
	}
	entry := &replayEntry{key: key, expiry: expiry}
	elem := c.order.PushBack(entry)
	c.values[key] = elem
	return true
}

// Contains returns whether a key is currently held (and unexpired).
func (c *ReplayCache) Contains(key string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.purgeExpiredLocked(c.now())
	_, ok := c.values[key]
	return ok
}

// Len returns the number of unexpired entries.
func (c *ReplayCache) Len() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.purgeExpiredLocked(c.now())
	return len(c.values)
}

func (c *ReplayCache) purgeExpiredLocked(now time.Time) {
	for {
		front := c.order.Front()
		if front == nil {
			return
		}
		entry := front.Value.(*replayEntry)
		if entry.expiry.After(now) {
			return
		}
		c.order.Remove(front)
		delete(c.values, entry.key)
	}
}
