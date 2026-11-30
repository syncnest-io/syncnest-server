package config

import (
	"context"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/samber/do/v2"

	"github.com/syncnest-io/syncnest-server/pkg/cache"
)

func TestRedisClientLifecycle(t *testing.T) {
	redisServer := miniredis.RunT(t)
	injector := do.New()
	Config{Redis: Redis{Addr: redisServer.Addr()}}.Init(injector)

	client, err := do.Invoke[*redis.Client](injector)
	if err != nil {
		t.Fatalf("Invoke() error = %v", err)
	}
	if err := client.Ping(context.Background()).Err(); err != nil {
		t.Fatalf("Ping() error = %v", err)
	}
	cacheStore, err := do.Invoke[cache.Cache](injector)
	if err != nil {
		t.Fatalf("Invoke cache error = %v", err)
	}
	if err := cacheStore.Set(context.Background(), "key", []byte("value"), 0); err != nil {
		t.Fatalf("cache Set() error = %v", err)
	}

	report := injector.Shutdown()
	if len(report.Errors) != 0 {
		t.Fatalf("Shutdown() errors = %v", report.Errors)
	}
	if err := client.Ping(context.Background()).Err(); err == nil {
		t.Fatal("Ping() after shutdown error = nil, want closed client error")
	}
}
