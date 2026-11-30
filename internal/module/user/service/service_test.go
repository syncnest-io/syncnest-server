package service

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/samber/do/v2"
	"gorm.io/gorm"

	"github.com/syncnest-io/syncnest-server/internal/config"
	"github.com/syncnest-io/syncnest-server/internal/module/user"
	userdao "github.com/syncnest-io/syncnest-server/internal/module/user/dao"
	"github.com/syncnest-io/syncnest-server/pkg/cache"
)

func TestServiceLoginLifecycle(t *testing.T) {
	service := newTestService(t)
	now := time.Unix(1_700_000_000, 0)
	service.currentTime = func() time.Time { return now }

	loggedInUser, tokens, err := service.Login(context.Background(), " admin ", "secret")
	if err != nil {
		t.Fatalf("Login() error = %v", err)
	}
	if loggedInUser.Username != "admin" || tokens.AccessToken == "" || tokens.RefreshToken == "" {
		t.Fatalf("Login() = %#v, %#v", loggedInUser, tokens)
	}
	if tokens.AccessTokenExpiresAt.Sub(now) != accessTokenTTL || tokens.RefreshTokenExpiresAt.Sub(now) != refreshTokenTTL {
		t.Fatalf("Login() expirations = %#v", tokens)
	}
	currentUser, err := service.Current(context.Background(), tokens.AccessToken)
	if err != nil || !reflect.DeepEqual(currentUser, loggedInUser) {
		t.Fatalf("Current() = %#v, %v", currentUser, err)
	}
	refreshed, err := service.Refresh(context.Background(), tokens.RefreshToken)
	if err != nil || refreshed.AccessToken == "" || refreshed.RefreshToken == "" ||
		refreshed.AccessToken == tokens.AccessToken || refreshed.RefreshToken == tokens.RefreshToken {
		t.Fatalf("Refresh() = %#v, %v", refreshed, err)
	}
	if _, err := service.Refresh(context.Background(), tokens.RefreshToken); !errors.Is(err, user.ErrInvalidSession) {
		t.Fatalf("Refresh(old token) error = %v, want ErrInvalidSession", err)
	}
	if err := service.Logout(context.Background(), refreshed.RefreshToken); err != nil {
		t.Fatalf("Logout() error = %v", err)
	}
	if _, err := service.Current(context.Background(), refreshed.AccessToken); !errors.Is(err, user.ErrInvalidSession) {
		t.Fatalf("Current() error = %v, want ErrInvalidSession", err)
	}
}

func TestServiceRefreshesExpiredAccessToken(t *testing.T) {
	service := newTestService(t)
	now := time.Unix(1_700_000_000, 0)
	service.currentTime = func() time.Time { return now }
	_, tokens, err := service.Login(context.Background(), "admin", "secret")
	if err != nil {
		t.Fatal(err)
	}

	now = now.Add(accessTokenTTL + time.Second)
	if _, err := service.Current(context.Background(), tokens.AccessToken); !errors.Is(err, user.ErrInvalidSession) {
		t.Fatalf("Current() error = %v, want ErrInvalidSession", err)
	}
	refreshed, err := service.Refresh(context.Background(), tokens.RefreshToken)
	if err != nil {
		t.Fatalf("Refresh() error = %v", err)
	}
	if _, err := service.Current(context.Background(), refreshed.AccessToken); err != nil {
		t.Fatalf("Current(refreshed) error = %v", err)
	}
}

func TestServiceRejectsExpiredRefreshToken(t *testing.T) {
	service := newTestService(t)
	now := time.Unix(1_700_000_000, 0)
	service.currentTime = func() time.Time { return now }
	_, tokens, err := service.Login(context.Background(), "admin", "secret")
	if err != nil {
		t.Fatal(err)
	}

	now = now.Add(refreshTokenTTL + time.Second)
	if _, err := service.Refresh(context.Background(), tokens.RefreshToken); !errors.Is(err, user.ErrInvalidSession) {
		t.Fatalf("Refresh() error = %v, want ErrInvalidSession", err)
	}
}

func TestServiceRejectsWrongTokenType(t *testing.T) {
	service := newTestService(t)
	_, tokens, err := service.Login(context.Background(), "admin", "secret")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Current(context.Background(), tokens.RefreshToken); !errors.Is(err, user.ErrInvalidSession) {
		t.Fatalf("Current(refresh token) error = %v, want ErrInvalidSession", err)
	}
	if _, err := service.Refresh(context.Background(), tokens.AccessToken); !errors.Is(err, user.ErrInvalidSession) {
		t.Fatalf("Refresh(access token) error = %v, want ErrInvalidSession", err)
	}
}

func TestServiceRejectsInvalidPassword(t *testing.T) {
	service := newTestService(t)
	if _, _, err := service.Login(context.Background(), "admin", "wrong"); !errors.Is(err, user.ErrInvalidCredentials) {
		t.Fatalf("Login() error = %v, want ErrInvalidCredentials", err)
	}
}

func TestInitProvidesService(t *testing.T) {
	injector := do.New()
	do.ProvideValue(injector, config.Config{
		Auth: config.Auth{
			Username:  "admin",
			Password:  "secret",
			JWTSecret: testJWTSecret,
		},
	})
	do.ProvideValue[cache.Cache](injector, cache.NewMemory())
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

const testJWTSecret = "test-jwt-secret-at-least-32-bytes"

func newTestService(t *testing.T) *Service {
	t.Helper()

	injector := do.New()
	do.ProvideValue[cache.Cache](injector, cache.NewMemory())
	do.ProvideValue(injector, &gorm.DB{})
	userdao.Init(injector)
	sessions, err := do.Invoke[user.SessionCacheDAO](injector)
	if err != nil {
		t.Fatal(err)
	}

	service, err := NewWithDependencies(sessions, SeedUser{
		ID:          1,
		Username:    "Admin",
		DisplayName: "Administrator",
		Role:        "admin",
	}, "secret", testJWTSecret)
	if err != nil {
		t.Fatal(err)
	}
	return service
}
