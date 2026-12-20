package dao

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/syncnest-io/syncnest-server/internal/module/user"
	"github.com/syncnest-io/syncnest-server/internal/module/user/model"
	"github.com/syncnest-io/syncnest-server/pkg/cache"
)

func TestSessionCacheDaoLifecycle(t *testing.T) {
	ctx := context.Background()
	store := cache.NewMemory()
	sessions := &SessionCacheDao{cache: store}
	current := model.SessionCache{Username: "admin", RefreshTokenID: "refresh-1"}

	if err := sessions.Create(ctx, "session-1", current, time.Hour); err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	got, err := sessions.Get(ctx, "session-1")
	if err != nil || !reflect.DeepEqual(got, current) {
		t.Fatalf("Get() = %#v, %v", got, err)
	}

	next := model.SessionCache{Username: "admin", RefreshTokenID: "refresh-2"}
	rotated, err := sessions.Rotate(ctx, "session-1", model.SessionCache{Username: "admin", RefreshTokenID: "wrong"}, next, time.Hour)
	if err != nil || rotated {
		t.Fatalf("Rotate() mismatch = %v, %v", rotated, err)
	}
	rotated, err = sessions.Rotate(ctx, "session-1", current, next, time.Hour)
	if err != nil || !rotated {
		t.Fatalf("Rotate() = %v, %v", rotated, err)
	}

	revoked, err := sessions.Revoke(ctx, "session-1", current)
	if err != nil || revoked {
		t.Fatalf("Revoke() mismatch = %v, %v", revoked, err)
	}
	revoked, err = sessions.Revoke(ctx, "session-1", next)
	if err != nil || !revoked {
		t.Fatalf("Revoke() = %v, %v", revoked, err)
	}
	if _, err := sessions.Get(ctx, "session-1"); !errors.Is(err, user.ErrInvalidSession) {
		t.Fatalf("Get() after revoke error = %v, want ErrInvalidSession", err)
	}
}

func TestSessionCacheDaoDelete(t *testing.T) {
	ctx := context.Background()
	sessions := &SessionCacheDao{cache: cache.NewMemory()}
	if err := sessions.Create(ctx, "session-1", model.SessionCache{Username: "admin", RefreshTokenID: "refresh-1"}, 0); err != nil {
		t.Fatal(err)
	}
	if err := sessions.Delete(ctx, "session-1"); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	if _, err := sessions.Get(ctx, "session-1"); !errors.Is(err, user.ErrInvalidSession) {
		t.Fatalf("Get() after delete error = %v, want ErrInvalidSession", err)
	}
}

func TestSessionCacheDaoUsesHashedKeyAndStableEncoding(t *testing.T) {
	ctx := context.Background()
	store := cache.NewMemory()
	sessions := &SessionCacheDao{cache: store}
	if err := sessions.Create(ctx, "raw-session-id", model.SessionCache{Username: "admin", RefreshTokenID: "refresh-1"}, 0); err != nil {
		t.Fatal(err)
	}

	key := sessionCacheKey("raw-session-id")
	if strings.Contains(key, "raw-session-id") {
		t.Fatalf("session cache key %q contains raw session ID", key)
	}
	value, err := store.Get(ctx, key)
	if err != nil {
		t.Fatalf("cache Get() error = %v", err)
	}
	if got, want := string(value), `{"username":"admin","refresh_token_id":"refresh-1","session_version":0}`; got != want {
		t.Fatalf("cached value = %s, want %s", got, want)
	}
}

func TestSessionCacheDaoRejectsInvalidValue(t *testing.T) {
	ctx := context.Background()
	store := cache.NewMemory()
	sessions := &SessionCacheDao{cache: store}
	if err := store.Set(ctx, sessionCacheKey("session-1"), []byte(`{"username":"admin"}`), 0); err != nil {
		t.Fatal(err)
	}
	if _, err := sessions.Get(ctx, "session-1"); !errors.Is(err, user.ErrInvalidSession) {
		t.Fatalf("Get() error = %v, want ErrInvalidSession", err)
	}
}
