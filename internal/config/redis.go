package config

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/samber/do/v2"
)

type RedisClient struct {
	Client *redis.Client
}

func Init(i do.Injector) {
	do.Provide(i, NewRedisClient)
}

func NewRedisClient(i do.Injector) (*RedisClient, error) {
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
	return &RedisClient{Client: client}, nil
}

func (c *RedisClient) Shutdown() error {
	return c.Client.Close()
}
