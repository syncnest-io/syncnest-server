package config

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/samber/do/v2"

	"github.com/syncnest-io/syncnest-server/pkg/cache"
)

type CacheClient struct {
	Redis *redis.Client
}

func NewCacheClient(i do.Injector) (*CacheClient, error) {
	cfg := do.MustInvoke[Config](i)
	client := redis.NewClient(&redis.Options{
		Addr:     cfg.Redis.Addr,
		Username: cfg.Redis.Username,
		Password: cfg.Redis.Password,
		DB:       cfg.Redis.DB,
	})

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := client.Ping(ctx).Err(); err != nil {
		_ = client.Close()
		return nil, fmt.Errorf("connect to redis: %w", err)
	}
	return &CacheClient{Redis: client}, nil
}

func (c *CacheClient) Shutdown() error {
	return c.Redis.Close()
}

func NewRedisClient(i do.Injector) (*redis.Client, error) {
	client, err := do.Invoke[*CacheClient](i)
	if err != nil {
		return nil, err
	}
	return client.Redis, nil
}

func NewCache(i do.Injector) (cache.Cache, error) {
	client, err := do.Invoke[*redis.Client](i)
	if err != nil {
		return nil, err
	}
	return cache.NewRedis(client), nil
}

func checkRedisReady(ctx context.Context, i do.Injector) error {
	redisClient, err := do.Invoke[*redis.Client](i)
	if err != nil {
		return fmt.Errorf("initialize redis: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	if err := redisClient.Ping(ctx).Err(); err != nil {
		return fmt.Errorf("check redis readiness: %w", err)
	}
	return nil
}
