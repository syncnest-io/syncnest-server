package config

import (
	"context"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/samber/do/v2"
)

func TestRedisClientLifecycle(t *testing.T) {
	redisServer := miniredis.RunT(t)
	injector := do.New()
	do.ProvideValue(injector, Config{Redis: Redis{Addr: redisServer.Addr()}})
	Init(injector)

	client, err := do.Invoke[*RedisClient](injector)
	if err != nil {
		t.Fatalf("Invoke() error = %v", err)
	}
	if err := client.Client.Ping(context.Background()).Err(); err != nil {
		t.Fatalf("Ping() error = %v", err)
	}

	report := injector.Shutdown()
	if len(report.Errors) != 0 {
		t.Fatalf("Shutdown() errors = %v", report.Errors)
	}
	if err := client.Client.Ping(context.Background()).Err(); err == nil {
		t.Fatal("Ping() after shutdown error = nil, want closed client error")
	}
}
