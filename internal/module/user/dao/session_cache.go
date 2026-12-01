package dao

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/samber/do/v2"

	"github.com/syncnest-io/syncnest-server/internal/module/user"
	"github.com/syncnest-io/syncnest-server/internal/module/user/model"
	"github.com/syncnest-io/syncnest-server/pkg/cache"
)

const sessionCacheKeyPrefix = "syncnest:user:session:"

type SessionCacheDao struct {
	cache cache.Cache
}

var _ user.SessionCacheDAO = (*SessionCacheDao)(nil)

func NewSessionCacheDao(i do.Injector) (user.SessionCacheDAO, error) {
	cacheStore := do.MustInvoke[cache.Cache](i)
	return &SessionCacheDao{cache: cacheStore}, nil
}

func (d *SessionCacheDao) Create(ctx context.Context, sessionID string, session model.SessionCache, ttl time.Duration) error {
	value, err := encodeSessionCache(session)
	if err != nil {
		return err
	}
	if err := d.cache.Set(ctx, sessionCacheKey(sessionID), value, ttl); err != nil {
		return fmt.Errorf("store session cache: %w", err)
	}
	return nil
}

func (d *SessionCacheDao) Get(ctx context.Context, sessionID string) (model.SessionCache, error) {
	value, err := d.cache.Get(ctx, sessionCacheKey(sessionID))
	if errors.Is(err, cache.ErrNotFound) {
		return model.SessionCache{}, user.ErrInvalidSession
	}
	if err != nil {
		return model.SessionCache{}, fmt.Errorf("load session cache: %w", err)
	}

	var session model.SessionCache
	if err := json.Unmarshal(value, &session); err != nil {
		return model.SessionCache{}, fmt.Errorf("decode session cache: %w", err)
	}
	if session.Username == "" || session.RefreshTokenID == "" {
		return model.SessionCache{}, user.ErrInvalidSession
	}
	return session, nil
}

func (d *SessionCacheDao) Rotate(
	ctx context.Context,
	sessionID string,
	current model.SessionCache,
	next model.SessionCache,
	ttl time.Duration,
) (bool, error) {
	currentValue, err := encodeSessionCache(current)
	if err != nil {
		return false, err
	}
	nextValue, err := encodeSessionCache(next)
	if err != nil {
		return false, err
	}
	rotated, err := d.cache.CompareAndSwap(ctx, sessionCacheKey(sessionID), currentValue, nextValue, ttl)
	if err != nil {
		return false, fmt.Errorf("rotate session cache: %w", err)
	}
	return rotated, nil
}

func (d *SessionCacheDao) Delete(ctx context.Context, sessionID string) error {
	if err := d.cache.Delete(ctx, sessionCacheKey(sessionID)); err != nil {
		return fmt.Errorf("delete session cache: %w", err)
	}
	return nil
}

func (d *SessionCacheDao) Revoke(ctx context.Context, sessionID string, session model.SessionCache) (bool, error) {
	value, err := encodeSessionCache(session)
	if err != nil {
		return false, err
	}
	revoked, err := d.cache.CompareAndDelete(ctx, sessionCacheKey(sessionID), value)
	if err != nil {
		return false, fmt.Errorf("revoke session cache: %w", err)
	}
	return revoked, nil
}

func encodeSessionCache(session model.SessionCache) ([]byte, error) {
	value, err := json.Marshal(session)
	if err != nil {
		return nil, fmt.Errorf("encode session cache: %w", err)
	}
	return value, nil
}

func sessionCacheKey(sessionID string) string {
	hash := sha256.Sum256([]byte(sessionID))
	return sessionCacheKeyPrefix + hex.EncodeToString(hash[:])
}
