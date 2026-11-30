package cache

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	redisclient "github.com/redis/go-redis/v9"
)

func TestRedisLifecycleAndExpiration(t *testing.T) {
	ctx := context.Background()
	server, store := newTestRedis(t)

	if err := store.Set(ctx, "key", []byte("value"), time.Minute); err != nil {
		t.Fatalf("Set() error = %v", err)
	}
	got, err := store.Get(ctx, "key")
	if err != nil || string(got) != "value" {
		t.Fatalf("Get() = %q, %v", got, err)
	}
	server.FastForward(time.Minute)
	if _, err := store.Get(ctx, "key"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get() expired error = %v, want ErrNotFound", err)
	}

	if err := store.Set(ctx, "persistent", []byte("value"), 0); err != nil {
		t.Fatal(err)
	}
	server.FastForward(24 * time.Hour)
	if _, err := store.Get(ctx, "persistent"); err != nil {
		t.Fatalf("Get() persistent error = %v", err)
	}
	if err := store.Delete(ctx, "persistent"); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	if _, err := store.Get(ctx, "persistent"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get() deleted error = %v, want ErrNotFound", err)
	}
}

func TestRedisCompareOperations(t *testing.T) {
	ctx := context.Background()
	server, store := newTestRedis(t)
	if err := store.Set(ctx, "key", []byte("old"), 0); err != nil {
		t.Fatal(err)
	}

	swapped, err := store.CompareAndSwap(ctx, "key", []byte("wrong"), []byte("new"), time.Minute)
	if err != nil || swapped {
		t.Fatalf("CompareAndSwap() mismatch = %v, %v", swapped, err)
	}
	swapped, err = store.CompareAndSwap(ctx, "key", []byte("old"), []byte("new"), time.Minute)
	if err != nil || !swapped {
		t.Fatalf("CompareAndSwap() = %v, %v", swapped, err)
	}
	if ttl := server.TTL("key"); ttl != time.Minute {
		t.Fatalf("TTL after CompareAndSwap() = %s, want %s", ttl, time.Minute)
	}

	deleted, err := store.CompareAndDelete(ctx, "key", []byte("wrong"))
	if err != nil || deleted {
		t.Fatalf("CompareAndDelete() mismatch = %v, %v", deleted, err)
	}
	deleted, err = store.CompareAndDelete(ctx, "key", []byte("new"))
	if err != nil || !deleted {
		t.Fatalf("CompareAndDelete() = %v, %v", deleted, err)
	}
}

func TestRedisCompareAndSwapRoundsPositiveTTLUp(t *testing.T) {
	ctx := context.Background()
	server, store := newTestRedis(t)
	if err := store.Set(ctx, "key", []byte("old"), 0); err != nil {
		t.Fatal(err)
	}
	swapped, err := store.CompareAndSwap(ctx, "key", []byte("old"), []byte("new"), time.Nanosecond)
	if err != nil || !swapped {
		t.Fatalf("CompareAndSwap() = %v, %v", swapped, err)
	}
	if ttl := server.TTL("key"); ttl != time.Millisecond {
		t.Fatalf("TTL = %s, want %s", ttl, time.Millisecond)
	}
}

func newTestRedis(t *testing.T) (*miniredis.Miniredis, *Redis) {
	t.Helper()
	server := miniredis.RunT(t)
	client := redisclient.NewClient(&redisclient.Options{Addr: server.Addr()})
	t.Cleanup(func() { _ = client.Close() })
	return server, NewRedis(client)
}
