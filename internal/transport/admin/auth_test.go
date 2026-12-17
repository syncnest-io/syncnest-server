package admin_test

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connectinprocess"
	"github.com/golang/mock/gomock"
	"github.com/samber/do/v2"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"

	"github.com/syncnest-io/syncnest-server/internal/config"
	"github.com/syncnest-io/syncnest-server/internal/module/drive"
	"github.com/syncnest-io/syncnest-server/internal/module/user"
	"github.com/syncnest-io/syncnest-server/internal/module/user/model"
	userservice "github.com/syncnest-io/syncnest-server/internal/module/user/service"
	"github.com/syncnest-io/syncnest-server/internal/server"
	"github.com/syncnest-io/syncnest-server/internal/transport/admin"
	"github.com/syncnest-io/syncnest-server/pkg/cache"
	"github.com/syncnest-io/syncnest-server/pkg/db"
	adminv1 "github.com/syncnest-io/syncnest-server/pkg/proto/syncnest/admin/v1"
)

func TestAuthenticationRPCs(t *testing.T) {
	injector := do.New()
	do.ProvideValue(injector, config.Config{Auth: config.Auth{JWTSecret: "test-jwt-secret-at-least-32-bytes"}})
	do.ProvideValue[cache.Cache](injector, cache.NewMemory())
	do.ProvideValue(injector, &gorm.DB{})
	userservice.Init(injector)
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
	users.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(stored, nil).AnyTimes()
	do.OverrideValue[user.UserDAO](injector, users)
	do.ProvideValue[drive.Service](injector, drive.NewMockService(gomock.NewController(t)))
	admin.Init(injector, server.Profile{Version: "test", StartedAt: time.Unix(1, 0)})
	adminService, err := do.Invoke[adminv1.AdminServiceHandler](injector)
	if err != nil {
		t.Fatal(err)
	}
	connectServer := connect.NewServer()
	adminv1.RegisterAdminServiceHandler(connectServer, adminService)
	rpcClient := adminv1.NewAdminServiceClient(connect.NewClient(connectinprocess.New(connectServer)))

	if _, err := rpcClient.GetCurrentUser(context.Background(), &adminv1.GetCurrentUserRequest{}); connect.CodeOf(err) != connect.CodeUnauthenticated {
		t.Fatalf("GetCurrentUser() error = %v, want unauthenticated", err)
	}
	if _, err := rpcClient.Login(context.Background(), &adminv1.LoginRequest{Username: "admin", Password: "wrong"}); connect.CodeOf(err) != connect.CodeUnauthenticated {
		t.Fatalf("Login() error = %v, want unauthenticated", err)
	}

	loginContext, loginCall := connect.NewClientContext(context.Background())
	loginResponse, err := rpcClient.Login(loginContext, &adminv1.LoginRequest{Username: "admin", Password: "secret"})
	if err != nil {
		t.Fatalf("Login() error = %v", err)
	}
	if loginResponse.GetUser().GetUsername() != "admin" {
		t.Fatalf("Login() user = %#v", loginResponse.GetUser())
	}
	if loginResponse.GetAccessToken() != "" || loginResponse.GetRefreshToken() != "" {
		t.Fatalf("Login() must not return tokens in the response")
	}
	cookies := loginCall.ResponseHeader().Values("Set-Cookie")
	if len(cookies) != 2 {
		t.Fatalf("Login() Set-Cookie count = %d, want 2", len(cookies))
	}
	loginCookieHeader := cookieHeader(t, cookies)

	currentContext, currentCall := connect.NewClientContext(context.Background())
	currentCall.RequestHeader().Set("Cookie", loginCookieHeader)
	currentResponse, err := rpcClient.GetCurrentUser(currentContext, &adminv1.GetCurrentUserRequest{})
	if err != nil {
		t.Fatalf("GetCurrentUser() error = %v", err)
	}
	if currentResponse.GetUser().GetDisplayName() != "Administrator" {
		t.Fatalf("GetCurrentUser() user = %#v", currentResponse.GetUser())
	}

	refreshContext, refreshCall := connect.NewClientContext(context.Background())
	refreshCall.RequestHeader().Set("Cookie", loginCookieHeader)
	refreshResponse, err := rpcClient.RefreshToken(refreshContext, &adminv1.RefreshTokenRequest{})
	if err != nil || refreshResponse.GetAccessToken() != "" || refreshResponse.GetRefreshToken() != "" {
		t.Fatalf("RefreshToken() = %#v, %v", refreshResponse, err)
	}
	rotatedCookies := refreshCall.ResponseHeader().Values("Set-Cookie")
	if len(rotatedCookies) != 2 {
		t.Fatalf("RefreshToken() Set-Cookie count = %d, want 2", len(rotatedCookies))
	}
	rotatedCookieHeader := cookieHeader(t, rotatedCookies)
	if _, err := rpcClient.RefreshToken(context.Background(), &adminv1.RefreshTokenRequest{RefreshToken: ""}); connect.CodeOf(err) != connect.CodeUnauthenticated {
		t.Fatalf("RefreshToken(old token) error = %v, want unauthenticated", err)
	}

	logoutContext, logoutCall := connect.NewClientContext(context.Background())
	logoutCall.RequestHeader().Set("Cookie", rotatedCookieHeader)
	if _, err := rpcClient.Logout(logoutContext, &adminv1.LogoutRequest{}); err != nil {
		t.Fatalf("Logout() error = %v", err)
	}

	staleContext, staleCall := connect.NewClientContext(context.Background())
	staleCall.RequestHeader().Set("Cookie", rotatedCookieHeader)
	if _, err := rpcClient.GetCurrentUser(staleContext, &adminv1.GetCurrentUserRequest{}); connect.CodeOf(err) != connect.CodeUnauthenticated {
		t.Fatalf("GetCurrentUser() after logout error = %v, want unauthenticated", err)
	}
}

func cookieHeader(t *testing.T, values []string) string {
	t.Helper()
	parts := make([]string, 0, len(values))
	for _, value := range values {
		cookie, err := http.ParseSetCookie(value)
		if err != nil {
			t.Fatalf("ParseSetCookie(%q): %v", value, err)
		}
		if !cookie.HttpOnly || !cookie.Secure || cookie.SameSite != http.SameSiteStrictMode {
			t.Fatalf("cookie %q missing security attributes: %#v", cookie.Name, cookie)
		}
		parts = append(parts, cookie.Name+"="+cookie.Value)
	}
	return strings.Join(parts, "; ")
}
