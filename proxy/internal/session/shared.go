package session

import (
	"context"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"
)

// SharedCache uses Redis when reachable and a bounded local LRU during an
// outage. Dirty markers share the LRU's capacity; there is no unbounded queue.
type SharedCache struct {
	remote      *RedisCache
	local       *MemoryCache
	timeout     time.Duration
	healthy     atomic.Bool
	lastSuccess atomic.Int64
	failures    atomic.Uint64
	cancel      context.CancelFunc
	wg          sync.WaitGroup
}

func NewSharedCache(ctx context.Context, remote *RedisCache, capacity int, ttl, timeout, retry time.Duration) *SharedCache {
	if timeout <= 0 {
		timeout = DefaultCacheTimeout
	}
	if retry <= 0 {
		retry = 5 * time.Second
	}
	ctx, cancel := context.WithCancel(ctx)
	c := &SharedCache{remote: remote, local: NewMemoryCache(capacity, ttl), timeout: timeout, cancel: cancel}
	c.healthy.Store(true)
	c.wg.Add(1)
	go func() {
		defer c.wg.Done()
		ticker := time.NewTicker(retry)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				c.recover(ctx)
			}
		}
	}()
	return c
}

func (c *SharedCache) Close() error {
	c.cancel()
	c.wg.Wait()
	return c.remote.Close()
}

func (c *SharedCache) failed(ctx context.Context) {
	if ctx.Err() != nil {
		return
	}
	c.failures.Add(1)
	if c.healthy.Swap(false) {
		c.local.markDirty()
		slog.Warn("Redis session cache unavailable; using local LRU")
	}
}

func (c *SharedCache) Lookup(ctx context.Context, aliases []string) (Match, error) {
	if c.healthy.Load() {
		// Recovery is batched. Publish pending candidates before reading so a
		// newer local prefix or a known conflict cannot be hidden by an older
		// Redis match while the rest of the backlog is still draining.
		snapshots := c.local.pending(len(aliases), aliases)
		if len(snapshots) > 0 {
			if !c.flush(ctx, snapshots) {
				return c.local.Lookup(ctx, aliases)
			}
			c.local.acknowledge(snapshots)
		}
		callCtx, cancel := context.WithTimeout(ctx, c.timeout)
		match, err := c.remote.Lookup(callCtx, aliases)
		cancel()
		if err == nil {
			c.lastSuccess.Store(time.Now().Unix())
			return c.local.mirror(match), nil
		}
		c.failed(ctx)
	}
	return c.local.Lookup(ctx, aliases)
}

func (c *SharedCache) Remember(ctx context.Context, aliases []string, root string) error {
	if err := c.local.Remember(ctx, aliases, root); err != nil {
		return err
	}
	if c.healthy.Load() {
		snapshots := c.local.pending(len(aliases), aliases)
		if c.flush(ctx, snapshots) {
			c.local.acknowledge(snapshots)
		}
	}
	return nil
}

func (c *SharedCache) flush(ctx context.Context, snapshots []cacheSnapshot) bool {
	callCtx, cancel := context.WithTimeout(ctx, c.timeout)
	err := c.remote.importSnapshots(callCtx, snapshots)
	cancel()
	if err != nil {
		c.failed(ctx)
		return false
	}
	c.lastSuccess.Store(time.Now().Unix())
	return true
}

func (c *SharedCache) recover(ctx context.Context) {
	callCtx, cancel := context.WithTimeout(ctx, c.timeout)
	err := c.remote.Ping(callCtx)
	cancel()
	if err != nil {
		c.failed(ctx)
		return
	}
	// Bound work per tick, preserving original idle deadlines during replay.
	for range 8 {
		snapshots := c.local.pending(128, nil)
		if len(snapshots) == 0 {
			break
		}
		if !c.flush(ctx, snapshots) {
			return
		}
		c.local.acknowledge(snapshots)
	}
	c.lastSuccess.Store(time.Now().Unix())
	if !c.healthy.Swap(true) {
		slog.Info("Redis session cache reconnected; shared lookup restored")
	}
}
