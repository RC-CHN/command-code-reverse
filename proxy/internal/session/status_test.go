package session

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
)

func TestCacheStatusIsLocalAndTracksRecovery(t *testing.T) {
	m := miniredis.RunT(t)
	shared := NewSharedCache(context.Background(), redisForTest(t, m, "status", 8), 8, time.Hour, 50*time.Millisecond, time.Hour)
	t.Cleanup(func() { _ = shared.Close() })
	resolver := NewResolver(NewStore("test"), shared)
	if resolver.Status().State != "checking" {
		t.Fatal("unverified Redis advertised connected")
	}
	if err := shared.Remember(context.Background(), []string{"private-digest"}, "private-root"); err != nil {
		t.Fatal(err)
	}
	if s := resolver.Status(); s.State != "connected" || s.LocalEntries != 1 || s.Capacity != 8 || s.TTLSeconds != 3600 || s.RedisLastSuccess == 0 {
		t.Fatalf("incorrect cache status: %+v", s)
	}
	m.Close()
	// Observing does not attempt Redis IO or change the last known health.
	for range 100 {
		if resolver.Status().State != "connected" {
			t.Fatal("status performed network IO")
		}
	}
	if _, err := shared.Lookup(context.Background(), []string{"private-digest"}); err != nil {
		t.Fatal(err)
	}
	if s := resolver.Status(); s.State != "fallback" || s.RedisFailures != 1 || s.LocalEntries != 1 {
		t.Fatalf("fallback not reflected: %+v", s)
	}
	if err := m.Restart(); err != nil {
		t.Fatal(err)
	}
	shared.recover(context.Background())
	if resolver.Status().State != "connected" {
		t.Fatal("recovery not reflected")
	}
	if NewResolver(NewStore("test"), nil).Status().Mode != "off" {
		t.Fatal("disabled cache incorrect")
	}
}
