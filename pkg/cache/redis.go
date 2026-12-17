package cache

import (
	"context"
	"errors"
	"time"

	redisclient "github.com/redis/go-redis/v9"
)

const (
	compareAndSwapLua = `
local current = redis.call("GET", KEYS[1])
if not current or current ~= ARGV[1] then return 0 end
local ttl = tonumber(ARGV[3])
if ttl > 0 then
  redis.call("SET", KEYS[1], ARGV[2], "PX", ttl)
else
  redis.call("SET", KEYS[1], ARGV[2])
end
return 1`
	compareAndDeleteLua = `
local current = redis.call("GET", KEYS[1])
if not current or current ~= ARGV[1] then return 0 end
return redis.call("DEL", KEYS[1])`
	incrementLua = `
local value = redis.call("INCR", KEYS[1])
if value == 1 then
  local ttl = tonumber(ARGV[1])
  if ttl > 0 then redis.call("PEXPIRE", KEYS[1], ttl) end
end
return value`
)

type Redis struct {
	client redisclient.Cmdable
}

var _ Cache = (*Redis)(nil)

func NewRedis(client redisclient.Cmdable) *Redis {
	return &Redis{client: client}
}

func (r *Redis) Set(ctx context.Context, key string, value []byte, ttl time.Duration) error {
	return r.client.Set(ctx, key, value, ttl).Err()
}

func (r *Redis) Increment(ctx context.Context, key string, ttl time.Duration) (int64, error) {
	return r.client.Eval(ctx, incrementLua, []string{key}, ttlMilliseconds(ttl)).Int64()
}

func (r *Redis) Get(ctx context.Context, key string) ([]byte, error) {
	value, err := r.client.Get(ctx, key).Bytes()
	if errors.Is(err, redisclient.Nil) {
		return nil, ErrNotFound
	}
	return value, err
}

func (r *Redis) Delete(ctx context.Context, key string) error {
	return r.client.Del(ctx, key).Err()
}

func (r *Redis) CompareAndSwap(ctx context.Context, key string, oldValue, newValue []byte, ttl time.Duration) (bool, error) {
	result, err := r.client.Eval(ctx, compareAndSwapLua, []string{key}, oldValue, newValue, ttlMilliseconds(ttl)).Int()
	return result == 1, err
}

func (r *Redis) CompareAndDelete(ctx context.Context, key string, value []byte) (bool, error) {
	result, err := r.client.Eval(ctx, compareAndDeleteLua, []string{key}, value).Int()
	return result == 1, err
}

func ttlMilliseconds(ttl time.Duration) int64 {
	if ttl <= 0 {
		return 0
	}
	milliseconds := ttl.Milliseconds()
	if milliseconds == 0 {
		return 1
	}
	return milliseconds
}
