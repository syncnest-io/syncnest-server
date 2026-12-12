package service

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/golang/mock/gomock"
	"github.com/samber/do/v2"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"

	"github.com/syncnest-io/syncnest-server/internal/config"
	"github.com/syncnest-io/syncnest-server/internal/module/user"
	userdao "github.com/syncnest-io/syncnest-server/internal/module/user/dao"
	"github.com/syncnest-io/syncnest-server/internal/module/user/model"
	"github.com/syncnest-io/syncnest-server/pkg/cache"
	"github.com/syncnest-io/syncnest-server/pkg/db"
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

func TestServiceTracksDeviceMetadataForSessions(t *testing.T) {
	service := newTestService(t)
	now := time.Unix(1_700_000_000, 0)
	service.currentTime = func() time.Time { return now }

	_, tokens, err := service.LoginWithDevice(context.Background(), "admin", "secret", model.SessionDevice{
		Name: "Studio Mac", Platform: "darwin", AppVersion: "1.2.3",
	})
	if err != nil {
		t.Fatalf("LoginWithDevice() error = %v", err)
	}
	sessions, err := service.ListSessions(context.Background(), tokens.AccessToken)
	if err != nil {
		t.Fatalf("ListSessions() error = %v", err)
	}
	if len(sessions) != 1 || !sessions[0].Current || sessions[0].DeviceName != "Studio Mac" ||
		sessions[0].Platform != "darwin" || sessions[0].AppVersion != "1.2.3" {
		t.Fatalf("ListSessions() = %#v", sessions)
	}

	refreshed, err := service.Refresh(context.Background(), tokens.RefreshToken)
	if err != nil {
		t.Fatalf("Refresh() error = %v", err)
	}
	sessions, err = service.ListSessions(context.Background(), refreshed.AccessToken)
	if err != nil {
		t.Fatalf("ListSessions(refreshed) error = %v", err)
	}
	if len(sessions) != 1 || sessions[0].DeviceName != "Studio Mac" || sessions[0].Platform != "darwin" ||
		sessions[0].AppVersion != "1.2.3" {
		t.Fatalf("ListSessions(refreshed) = %#v", sessions)
	}
}

func TestServiceRevokeOtherSessionsRotatesCurrentSession(t *testing.T) {
	service := newTestService(t)
	now := time.Unix(1_700_000_000, 0)
	service.currentTime = func() time.Time { return now }

	_, tokens, err := service.LoginWithDevice(context.Background(), "admin", "secret", model.SessionDevice{
		Name: "Studio Mac", Platform: "darwin", AppVersion: "1.2.3",
	})
	if err != nil {
		t.Fatal(err)
	}
	rotated, err := service.RevokeOtherSessions(context.Background(), tokens.AccessToken)
	if err != nil {
		t.Fatalf("RevokeOtherSessions() error = %v", err)
	}
	if rotated.AccessToken == "" || rotated.RefreshToken == "" {
		t.Fatalf("RevokeOtherSessions() tokens = %#v", rotated)
	}
	if _, err := service.Current(context.Background(), tokens.AccessToken); !errors.Is(err, user.ErrInvalidSession) {
		t.Fatalf("Current(old access token) error = %v, want ErrInvalidSession", err)
	}
	if _, err := service.Current(context.Background(), rotated.AccessToken); err != nil {
		t.Fatalf("Current(rotated access token) error = %v", err)
	}
	sessions, err := service.ListSessions(context.Background(), rotated.AccessToken)
	if err != nil {
		t.Fatalf("ListSessions() error = %v", err)
	}
	if len(sessions) != 1 || sessions[0].DeviceName != "Studio Mac" {
		t.Fatalf("ListSessions() = %#v", sessions)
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

func TestServiceChangesPasswordAndReplacesSession(t *testing.T) {
	service := newTestService(t)
	_, tokens, err := service.Login(context.Background(), "admin", "secret")
	if err != nil {
		t.Fatal(err)
	}

	changed, replacement, err := service.ChangePassword(context.Background(), tokens.AccessToken, "secret", "new-secret")
	if err != nil {
		t.Fatalf("ChangePassword() error = %v", err)
	}
	if changed.SessionVersion != 2 || replacement.AccessToken == "" || replacement.RefreshToken == "" {
		t.Fatalf("ChangePassword() = %#v, %#v", changed, replacement)
	}
	if _, err := service.Current(context.Background(), tokens.AccessToken); !errors.Is(err, user.ErrInvalidSession) {
		t.Fatalf("Current(old token) error = %v, want ErrInvalidSession", err)
	}
	if _, err := service.Current(context.Background(), replacement.AccessToken); err != nil {
		t.Fatalf("Current(replacement token) error = %v", err)
	}
	if _, _, err := service.Login(context.Background(), "admin", "secret"); !errors.Is(err, user.ErrInvalidCredentials) {
		t.Fatalf("Login(old password) error = %v, want ErrInvalidCredentials", err)
	}
	if _, _, err := service.Login(context.Background(), "admin", "new-secret"); err != nil {
		t.Fatalf("Login(new password) error = %v", err)
	}
}

func TestServiceRejectsIncorrectCurrentPassword(t *testing.T) {
	service := newTestService(t)
	_, tokens, err := service.Login(context.Background(), "admin", "secret")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := service.ChangePassword(context.Background(), tokens.AccessToken, "wrong", "new-secret"); !errors.Is(err, user.ErrInvalidCredentials) {
		t.Fatalf("ChangePassword() error = %v, want ErrInvalidCredentials", err)
	}
}

func TestInitProvidesService(t *testing.T) {
	injector := do.New()
	do.ProvideValue(injector, config.Config{
		Auth: config.Auth{JWTSecret: testJWTSecret},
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
	userdao.Init(injector)
	sessions, err := do.Invoke[user.SessionCacheDAO](injector)
	if err != nil {
		t.Fatal(err)
	}

	passwordHash, err := bcrypt.GenerateFromPassword([]byte("secret"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	stored := &model.User{
		Model:        db.Model{ID: 1},
		Username:     "admin",
		PasswordHash: passwordHash,
		DisplayName:  "Administrator",
		Role:         model.RoleAdmin,
	}
	users := user.NewMockUserDAO(gomock.NewController(t))
	users.EXPECT().FindOne(gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, filter *model.UserFilter, _ ...db.Option) (*model.User, error) {
			if len(filter.Username.Args) != 1 || filter.Username.Args[0] != "admin" {
				return nil, gorm.ErrRecordNotFound
			}
			return stored, nil
		},
	).AnyTimes()
	users.EXPECT().UpdateOne(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, _ *model.User, update map[string]any) error {
			if passwordHash, ok := update["password_hash"].([]byte); ok {
				stored.PasswordHash = passwordHash
			}
			if sessionVersion, ok := update["session_version"].(uint64); ok {
				stored.SessionVersion = sessionVersion
			}
			return nil
		},
	).AnyTimes()

	service, err := NewWithDependencies(users, sessions, testJWTSecret)
	if err != nil {
		t.Fatal(err)
	}
	return service
}
