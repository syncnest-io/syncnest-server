package cache

import (
	"context"
	"errors"
	"time"
)

var ErrNotFound = errors.New("cache key not found")

type Cache interface {
	Set(ctx context.Context, key string, value []byte, ttl time.Duration) error
	// Increment atomically increments a counter. A positive ttl is applied
	// when the counter is created, so subsequent increments share the same
	// fixed window.
	Increment(ctx context.Context, key string, ttl time.Duration) (int64, error)
	Get(ctx context.Context, key string) ([]byte, error)
	Delete(ctx context.Context, key string) error
	CompareAndSwap(ctx context.Context, key string, oldValue, newValue []byte, ttl time.Duration) (bool, error)
	CompareAndDelete(ctx context.Context, key string, value []byte) (bool, error)
}
