package admin_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connectinprocess"
	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/samber/do/v2"
	"github.com/syncnest-io/syncnest-server/internal/module/user"
	userservice "github.com/syncnest-io/syncnest-server/internal/module/user/service"
	"github.com/syncnest-io/syncnest-server/internal/transport/admin"
	syncnestv1 "github.com/syncnest-io/syncnest-server/pkg/proto/v1"
)

func TestAuthenticationRPCs(t *testing.T) {
	redisServer := miniredis.RunT(t)
	redisClient := redis.NewClient(&redis.Options{Addr: redisServer.Addr()})
	t.Cleanup(func() { _ = redisClient.Close() })
	users, err := userservice.NewWithDependencies(redisClient, userservice.SeedUser{
		ID:          1,
		Username:    "admin",
		DisplayName: "Administrator",
		Role:        "admin",
	}, "secret", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	injector := do.New()
	do.ProvideValue[user.Service](injector, users)
	do.ProvideValue(injector, admin.Dependencies{Version: "test", StartedAt: time.Unix(1, 0)})
	admin.Init(injector)
	adminService, err := do.Invoke[syncnestv1.AdminServiceHandler](injector)
	if err != nil {
		t.Fatal(err)
	}
	connectServer := connect.NewServer()
	syncnestv1.RegisterAdminServiceHandler(connectServer, adminService)
	rpcClient := syncnestv1.NewAdminServiceClient(connect.NewClient(connectinprocess.New(connectServer)))

	if _, err := rpcClient.GetCurrentUser(context.Background(), &syncnestv1.GetCurrentUserRequest{}); connect.CodeOf(err) != connect.CodeUnauthenticated {
		t.Fatalf("GetCurrentUser() error = %v, want unauthenticated", err)
	}
	if _, err := rpcClient.Login(context.Background(), &syncnestv1.LoginRequest{Username: "admin", Password: "wrong"}); connect.CodeOf(err) != connect.CodeUnauthenticated {
		t.Fatalf("Login() error = %v, want unauthenticated", err)
	}

	loginContext, loginCall := connect.NewClientContext(context.Background())
	loginResponse, err := rpcClient.Login(loginContext, &syncnestv1.LoginRequest{Username: "admin", Password: "secret"})
	if err != nil {
		t.Fatalf("Login() error = %v", err)
	}
	if loginResponse.GetUser().GetUsername() != "admin" {
		t.Fatalf("Login() user = %#v", loginResponse.GetUser())
	}
	sessionCookie := responseCookie(t, loginCall.ResponseHeader().Values("Set-Cookie"))

	currentContext, currentCall := connect.NewClientContext(context.Background())
	currentCall.RequestHeader().Set("Cookie", sessionCookie.Name+"="+sessionCookie.Value)
	currentResponse, err := rpcClient.GetCurrentUser(currentContext, &syncnestv1.GetCurrentUserRequest{})
	if err != nil {
		t.Fatalf("GetCurrentUser() error = %v", err)
	}
	if currentResponse.GetUser().GetDisplayName() != "Administrator" {
		t.Fatalf("GetCurrentUser() user = %#v", currentResponse.GetUser())
	}

	logoutContext, logoutCall := connect.NewClientContext(context.Background())
	logoutCall.RequestHeader().Set("Cookie", sessionCookie.Name+"="+sessionCookie.Value)
	if _, err := rpcClient.Logout(logoutContext, &syncnestv1.LogoutRequest{}); err != nil {
		t.Fatalf("Logout() error = %v", err)
	}
	clearedCookie := responseCookie(t, logoutCall.ResponseHeader().Values("Set-Cookie"))
	if clearedCookie.MaxAge != -1 {
		t.Fatalf("Logout() cookie MaxAge = %d, want -1", clearedCookie.MaxAge)
	}

	staleContext, staleCall := connect.NewClientContext(context.Background())
	staleCall.RequestHeader().Set("Cookie", sessionCookie.Name+"="+sessionCookie.Value)
	if _, err := rpcClient.GetCurrentUser(staleContext, &syncnestv1.GetCurrentUserRequest{}); connect.CodeOf(err) != connect.CodeUnauthenticated {
		t.Fatalf("GetCurrentUser() after logout error = %v, want unauthenticated", err)
	}
}

func responseCookie(t *testing.T, values []string) *http.Cookie {
	t.Helper()
	response := http.Response{Header: http.Header{"Set-Cookie": values}}
	cookies := response.Cookies()
	if len(cookies) != 1 {
		t.Fatalf("Set-Cookie values = %#v", values)
	}
	return cookies[0]
}
