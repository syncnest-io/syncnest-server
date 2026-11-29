package service

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/samber/do/v2"
	"gorm.io/gorm"

	"github.com/syncnest-io/syncnest-server/internal/config"
	"github.com/syncnest-io/syncnest-server/internal/module/user"
)

func TestServiceLoginLifecycle(t *testing.T) {
	service, redisServer := newTestService(t, time.Hour)

	loggedInUser, session, err := service.Login(context.Background(), " admin ", "secret")
	if err != nil {
		t.Fatalf("Login() error = %v", err)
	}
	if loggedInUser.Username != "admin" || session.Token == "" {
		t.Fatalf("Login() = %#v, %#v", loggedInUser, session)
	}
	keys := redisServer.Keys()
	if len(keys) != 1 || strings.Contains(keys[0], session.Token) {
		t.Fatalf("Redis keys = %#v, want one hashed session key", keys)
	}
	if ttl := redisServer.TTL(keys[0]); ttl != time.Hour {
		t.Fatalf("session TTL = %s, want %s", ttl, time.Hour)
	}

	currentUser, err := service.Current(context.Background(), session.Token)
	if err != nil || !reflect.DeepEqual(currentUser, loggedInUser) {
		t.Fatalf("Current() = %#v, %v", currentUser, err)
	}
	if err := service.Logout(context.Background(), session.Token); err != nil {
		t.Fatalf("Logout() error = %v", err)
	}
	if _, err := service.Current(context.Background(), session.Token); !errors.Is(err, user.ErrInvalidSession) {
		t.Fatalf("Current() error = %v, want ErrInvalidSession", err)
	}
}

func TestServiceSessionExpires(t *testing.T) {
	service, redisServer := newTestService(t, time.Hour)
	_, session, err := service.Login(context.Background(), "admin", "secret")
	if err != nil {
		t.Fatal(err)
	}

	redisServer.FastForward(time.Hour)
	if _, err := service.Current(context.Background(), session.Token); !errors.Is(err, user.ErrInvalidSession) {
		t.Fatalf("Current() error = %v, want ErrInvalidSession", err)
	}
}

func TestServiceRejectsInvalidPassword(t *testing.T) {
	service, _ := newTestService(t, time.Hour)
	if _, _, err := service.Login(context.Background(), "admin", "wrong"); !errors.Is(err, user.ErrInvalidCredentials) {
		t.Fatalf("Login() error = %v, want ErrInvalidCredentials", err)
	}
}

func TestInitProvidesService(t *testing.T) {
	redisServer := miniredis.RunT(t)
	redisClient := redis.NewClient(&redis.Options{Addr: redisServer.Addr()})
	t.Cleanup(func() { _ = redisClient.Close() })

	injector := do.New()
	do.ProvideValue(injector, config.Config{
		Auth: config.Auth{
			Username:       "admin",
			Password:       "secret",
			SessionTimeout: time.Hour,
		},
	})
	do.ProvideValue(injector, &config.RedisClient{Client: redisClient})
	do.ProvideValue(injector, &gorm.DB{})
	Init(injector)

	provided, err := do.Invoke[user.Service](injector)
	if err != nil {
		t.Fatalf("Invoke() error = %v", err)
	}
	if _, ok := provided.(*Service); !ok {
		t.Fatalf("Invoke() = %T, want *Service", provided)
	}
}

func newTestService(t *testing.T, sessionTTL time.Duration) (*Service, *miniredis.Miniredis) {
	t.Helper()
	redisServer := miniredis.RunT(t)
	redisClient := redis.NewClient(&redis.Options{Addr: redisServer.Addr()})
	t.Cleanup(func() { _ = redisClient.Close() })

	service, err := NewWithDependencies(redisClient, SeedUser{
		ID:          1,
		Username:    "Admin",
		DisplayName: "Administrator",
		Role:        "admin",
	}, "secret", sessionTTL)
	if err != nil {
		t.Fatal(err)
	}
	return service, redisServer
}
