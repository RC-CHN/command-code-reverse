package session

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
)

func redisForTest(t *testing.T, server *miniredis.Miniredis, prefix string, capacity int) *RedisCache {
	t.Helper()
	c, err := NewRedisCache("redis://"+server.Addr(), prefix, capacity, DefaultCacheTTL, 100*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c
}

func TestRedisSharedAtomicExpiryAndCapacity(t *testing.T) {
	m := miniredis.RunT(t)
	a := redisForTest(t, m, "test", 8)
	b := redisForTest(t, m, "test", 8)
	ctx := context.Background()
	if err := a.Remember(ctx, []string{"prefix"}, "root"); err != nil {
		t.Fatal(err)
	}
	match, err := b.Lookup(ctx, []string{"prefix"})
	if err != nil || match.Root != "root" {
		t.Fatalf("shared lookup: %+v %v", match, err)
	}
	other := redisForTest(t, m, "isolated", 8)
	match, err = other.Lookup(ctx, []string{"prefix"})
	if err != nil || match.Root != "" {
		t.Fatal("namespace crossed")
	}
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if err := b.Remember(ctx, []string{"prefix"}, fmt.Sprint(i)); err != nil {
				t.Error(err)
			}
		}(i)
	}
	wg.Wait()
	match, err = a.Lookup(ctx, []string{"prefix"})
	if err != nil || match.Root != ambiguousRoot {
		t.Fatal("cross-Pod collision overwritten")
	}
	for i := 0; i < 20; i++ {
		if err := a.Remember(ctx, []string{fmt.Sprint(i)}, "r"); err != nil {
			t.Fatal(err)
		}
	}
	if n := a.client.HLen(ctx, a.keys[0]).Val(); n > 8 {
		t.Fatalf("unbounded Redis hash: %d", n)
	}
	if n := a.client.ZCard(ctx, a.keys[1]).Val(); n > 8 {
		t.Fatalf("unbounded Redis index: %d", n)
	}
	m.FastForward(24 * time.Hour)
	match, err = a.Lookup(ctx, []string{"19"})
	if err != nil || match.Root != "" {
		t.Fatal("Redis idle expiry not applied")
	}
}

func TestRedisPerMappingIdleExpiry(t *testing.T) {
	m := miniredis.RunT(t)
	c := redisForTest(t, m, "idle", 8)
	ctx := context.Background()
	start := time.Now()
	m.SetTime(start)
	if err := c.Remember(ctx, []string{"active", "idle"}, "root"); err != nil {
		t.Fatal(err)
	}
	m.SetTime(start.Add(23 * time.Hour))
	if match, err := c.Lookup(ctx, []string{"active"}); err != nil || match.Root != "root" {
		t.Fatal("active mapping missing before renewal")
	}
	m.SetTime(start.Add(25 * time.Hour))
	if match, err := c.Lookup(ctx, []string{"idle"}); err != nil || match.Root != "" {
		t.Fatal("idle mapping outlived its own deadline")
	}
	if match, err := c.Lookup(ctx, []string{"active"}); err != nil || match.Root != "root" {
		t.Fatal("idle expiry was absolute instead of sliding")
	}
}

func TestRedisOutageFallsBackAndRecovers(t *testing.T) {
	m := miniredis.RunT(t)
	remote := redisForTest(t, m, "recovery", 16)
	shared := NewSharedCache(context.Background(), remote, 16, DefaultCacheTTL, 100*time.Millisecond, time.Hour)
	t.Cleanup(func() { _ = shared.Close() })
	ctx := context.Background()
	if err := shared.Remember(ctx, []string{"before"}, "root-before"); err != nil {
		t.Fatal(err)
	}
	if err := shared.Remember(ctx, []string{"unused"}, "root-unused"); err != nil {
		t.Fatal(err)
	}
	m.Close()
	start := time.Now()
	match, err := shared.Lookup(ctx, []string{"before"})
	if err != nil || match.Root != "root-before" {
		t.Fatalf("local fallback: %+v %v", match, err)
	}
	if time.Since(start) > time.Second || shared.healthy.Load() {
		t.Fatal("outage was not bounded/detected")
	}
	if err := shared.Remember(ctx, []string{"during"}, "root-during"); err != nil {
		t.Fatal(err)
	}
	if err := m.Restart(); err != nil {
		t.Fatal(err)
	}
	m.FlushAll()
	shared.recover(ctx)
	if !shared.healthy.Load() {
		t.Fatal("Redis did not reconnect")
	}
	other := redisForTest(t, m, "recovery", 16)
	for _, alias := range []string{"before", "during", "unused"} {
		match, err := other.Lookup(ctx, []string{alias})
		if err != nil || match.Root != "root-"+alias {
			t.Fatalf("backfill %s: %+v %v", alias, match, err)
		}
	}
}

func TestRedisLookupPublishesRemainingRecoveryBacklog(t *testing.T) {
	m := miniredis.RunT(t)
	remote := redisForTest(t, m, "backlog", 2048)
	shared := NewSharedCache(context.Background(), remote, 2048, DefaultCacheTTL, time.Second, time.Hour)
	t.Cleanup(func() { _ = shared.Close() })
	shared.healthy.Store(false)
	ctx := context.Background()
	for i := 0; i < 1100; i++ {
		if err := shared.Remember(ctx, []string{fmt.Sprint(i)}, "root"); err != nil {
			t.Fatal(err)
		}
	}
	shared.recover(ctx)
	if !shared.healthy.Load() || len(shared.local.pending(128, nil)) == 0 {
		t.Fatal("expected bounded partial recovery")
	}
	// A more specific local candidate must be published before a remote
	// shorter prefix can win, even while the recovery backlog remains.
	if err := remote.Remember(ctx, []string{"short"}, "older-root"); err != nil {
		t.Fatal(err)
	}
	match, err := shared.Lookup(ctx, []string{"1099", "short"})
	if err != nil || match.Root != "root" {
		t.Fatalf("pending local match skipped: %+v %v", match, err)
	}
	if err := shared.local.Remember(ctx, []string{"short"}, "conflicting-root"); err != nil {
		t.Fatal(err)
	}
	match, err = shared.Lookup(ctx, []string{"short"})
	if err != nil || match.Root != ambiguousRoot {
		t.Fatalf("known conflict skipped: %+v %v", match, err)
	}
}

func TestRedisRecoveryPreservesDeadlineAndConcurrentDirtyWrite(t *testing.T) {
	m := miniredis.RunT(t)
	remote := redisForTest(t, m, "deadline", 8)
	ctx := context.Background()
	old := cacheSnapshot{Alias: "old", Root: "r", Used: time.Now().Add(-25 * time.Hour)}
	fresh := cacheSnapshot{Alias: "fresh", Root: "r", Used: time.Now().Add(-23 * time.Hour)}
	if err := remote.importSnapshots(ctx, []cacheSnapshot{old, fresh}); err != nil {
		t.Fatal(err)
	}
	if remote.client.HExists(ctx, remote.keys[0], "old").Val() {
		t.Fatal("expired local alias was resurrected")
	}
	expires := remote.client.ZScore(ctx, remote.keys[1], "fresh").Val()
	if remaining := time.Until(time.UnixMilli(int64(expires))); remaining > time.Hour+time.Second {
		t.Fatal("backfill extended idle deadline")
	}
	c := NewMemoryCache(8, DefaultCacheTTL)
	if err := c.Remember(ctx, []string{"a"}, "one"); err != nil {
		t.Fatal(err)
	}
	snapshot := c.pending(8, nil)
	if err := c.Remember(ctx, []string{"a"}, "two"); err != nil {
		t.Fatal(err)
	}
	c.acknowledge(snapshot)
	pending := c.pending(8, nil)
	if len(pending) != 1 || pending[0].Root != ambiguousRoot {
		t.Fatal("concurrent dirty write lost during acknowledgement")
	}
}

func TestRedisConfigurationDoesNotLeakCredentials(t *testing.T) {
	_, err := NewRedisCache("https://user:PRIVATE_PASSWORD@host", "test", 8, time.Hour, time.Second)
	if err == nil || strings.Contains(err.Error(), "PRIVATE_PASSWORD") {
		t.Fatal("invalid Redis URL accepted or credentials leaked")
	}
}

func TestRedisAutomaticReconnectAndIndexRepair(t *testing.T) {
	m := miniredis.RunT(t)
	remote := redisForTest(t, m, "automatic", 8)
	shared := NewSharedCache(context.Background(), remote, 8, DefaultCacheTTL, 50*time.Millisecond, 20*time.Millisecond)
	t.Cleanup(func() { _ = shared.Close() })
	ctx := context.Background()
	m.Close()
	if err := shared.Remember(ctx, []string{"offline"}, "r"); err != nil {
		t.Fatal(err)
	}
	if err := m.Restart(); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if shared.healthy.Load() && remote.client.HGet(ctx, remote.keys[0], "offline").Val() == "r" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !shared.healthy.Load() || remote.client.HGet(ctx, remote.keys[0], "offline").Val() != "r" {
		t.Fatal("background reconnect/backfill did not run")
	}
	if err := remote.client.Del(ctx, remote.keys[1]).Err(); err != nil {
		t.Fatal(err)
	}
	if err := remote.Remember(ctx, []string{"new"}, "new-root"); err != nil {
		t.Fatal(err)
	}
	if n := remote.client.HLen(ctx, remote.keys[0]).Val(); n != 1 {
		t.Fatalf("orphaned hash was retained: %d", n)
	}
}
