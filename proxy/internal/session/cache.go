package session

import (
	"container/list"
	"context"
	"sync"
	"time"
)

const (
	DefaultCacheEntries = 32768
	DefaultCacheTTL     = 24 * time.Hour
	DefaultCacheTimeout = 200 * time.Millisecond
	ambiguousRoot       = "!"
)

// Cache stores only keyed transcript digests and opaque conversation roots.
// Candidates are ordered longest first. An ambiguous match must stop lookup,
// rather than falling back to a shorter prefix belonging to another session.
type Cache interface {
	Lookup(context.Context, []string) (Match, error)
	Remember(context.Context, []string, string) error
}

type Match struct{ Alias, Root string }

type cacheSnapshot struct {
	Alias, Root string
	Used        time.Time
	Revision    uint64
}

type cacheEntry struct {
	alias, root string
	used        time.Time
	dirty       bool
	revision    uint64
}

// MemoryCache bounds both mapping count and idle lifetime. No timers or
// per-session goroutines are needed; expiration is lazy and capacity is hard.
type MemoryCache struct {
	mu       sync.Mutex
	entries  map[string]*list.Element
	lru      *list.List
	capacity int
	ttl      time.Duration
	now      func() time.Time
	revision uint64
}

func NewMemoryCache(capacity int, ttl time.Duration) *MemoryCache {
	if capacity <= 0 {
		capacity = DefaultCacheEntries
	}
	if ttl <= 0 {
		ttl = DefaultCacheTTL
	}
	return &MemoryCache{entries: make(map[string]*list.Element), lru: list.New(), capacity: capacity, ttl: ttl, now: time.Now}
}

func (c *MemoryCache) remove(e *list.Element) {
	delete(c.entries, e.Value.(*cacheEntry).alias)
	c.lru.Remove(e)
}

func (c *MemoryCache) Lookup(ctx context.Context, aliases []string) (Match, error) {
	if err := ctx.Err(); err != nil {
		return Match{}, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.now()
	for _, alias := range aliases {
		e := c.entries[alias]
		if e == nil {
			continue
		}
		v := e.Value.(*cacheEntry)
		if now.Sub(v.used) >= c.ttl {
			c.remove(e)
			continue
		}
		v.used = now
		c.revision++
		v.revision, v.dirty = c.revision, true
		c.lru.MoveToBack(e)
		return Match{Alias: alias, Root: v.root}, nil
	}
	return Match{}, nil
}

func (c *MemoryCache) Remember(ctx context.Context, aliases []string, root string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.now()
	for e := c.lru.Front(); e != nil && now.Sub(e.Value.(*cacheEntry).used) >= c.ttl; e = c.lru.Front() {
		c.remove(e)
	}
	for _, alias := range aliases {
		c.revision++
		if e := c.entries[alias]; e != nil {
			v := e.Value.(*cacheEntry)
			if v.root != root {
				v.root = ambiguousRoot
			}
			v.used = now
			v.dirty, v.revision = true, c.revision
			c.lru.MoveToBack(e)
			continue
		}
		for len(c.entries) >= c.capacity {
			c.remove(c.lru.Front())
		}
		c.entries[alias] = c.lru.PushBack(&cacheEntry{alias: alias, root: root, used: now, dirty: true, revision: c.revision})
	}
	return nil
}

func (c *MemoryCache) mirror(m Match) Match {
	if m.Alias == "" {
		return m
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.now()
	if e := c.entries[m.Alias]; e != nil {
		v := e.Value.(*cacheEntry)
		if now.Sub(v.used) >= c.ttl {
			c.remove(e)
		} else {
			// Keep an unsynchronized local conflict until Redis has seen it.
			if v.dirty && v.root != m.Root {
				v.root = ambiguousRoot
			} else {
				v.root = m.Root
			}
			v.used = now
			c.revision++
			v.revision = c.revision
			c.lru.MoveToBack(e)
			return Match{Alias: m.Alias, Root: v.root}
		}
	}
	for len(c.entries) >= c.capacity {
		c.remove(c.lru.Front())
	}
	c.revision++
	c.entries[m.Alias] = c.lru.PushBack(&cacheEntry{alias: m.Alias, root: m.Root, used: now, revision: c.revision})
	return m
}

func (c *MemoryCache) pending(limit int, aliases []string) []cacheSnapshot {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.now()
	var out []cacheSnapshot
	add := func(e *list.Element) {
		if e == nil {
			return
		}
		v := e.Value.(*cacheEntry)
		if now.Sub(v.used) >= c.ttl {
			c.remove(e)
			return
		}
		if v.dirty {
			out = append(out, cacheSnapshot{Alias: v.alias, Root: v.root, Used: v.used, Revision: v.revision})
		}
	}
	if aliases != nil {
		for _, alias := range aliases {
			add(c.entries[alias])
		}
		return out
	}
	for e := c.lru.Front(); e != nil && len(out) < limit; {
		next := e.Next()
		add(e)
		e = next
	}
	return out
}

func (c *MemoryCache) acknowledge(snapshots []cacheSnapshot) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, snapshot := range snapshots {
		if e := c.entries[snapshot.Alias]; e != nil {
			v := e.Value.(*cacheEntry)
			if v.revision == snapshot.Revision {
				v.dirty = false
			}
		}
	}
}

// An outage may include a Redis restart. Replay cached mirrors as well as
// new writes, without extending their original idle deadlines.
func (c *MemoryCache) markDirty() {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, e := range c.entries {
		v := e.Value.(*cacheEntry)
		c.revision++
		v.dirty, v.revision = true, c.revision
	}
}
