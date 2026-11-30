package admin_test

import (
	"context"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connectinprocess"
	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/samber/do/v2"
	"github.com/syncnest-io/syncnest-server/internal/module/user"
	userservice "github.com/syncnest-io/syncnest-server/internal/module/user/service"
	"github.com/syncnest-io/syncnest-server/internal/server"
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
	}, "secret", "test-jwt-secret-at-least-32-bytes")
	if err != nil {
		t.Fatal(err)
	}
	injector := do.New()
	do.ProvideValue[user.Service](injector, users)
	admin.Init(injector, server.Profile{Version: "test", StartedAt: time.Unix(1, 0)})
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

	loginResponse, err := rpcClient.Login(context.Background(), &syncnestv1.LoginRequest{Username: "admin", Password: "secret"})
	if err != nil {
		t.Fatalf("Login() error = %v", err)
	}
	if loginResponse.GetUser().GetUsername() != "admin" {
		t.Fatalf("Login() user = %#v", loginResponse.GetUser())
	}
	if loginResponse.GetAccessToken() == "" || loginResponse.GetRefreshToken() == "" {
		t.Fatalf("Login() tokens = %q, %q", loginResponse.GetAccessToken(), loginResponse.GetRefreshToken())
	}

	currentContext, currentCall := connect.NewClientContext(context.Background())
	currentCall.RequestHeader().Set("Authorization", "Bearer "+loginResponse.GetAccessToken())
	currentResponse, err := rpcClient.GetCurrentUser(currentContext, &syncnestv1.GetCurrentUserRequest{})
	if err != nil {
		t.Fatalf("GetCurrentUser() error = %v", err)
	}
	if currentResponse.GetUser().GetDisplayName() != "Administrator" {
		t.Fatalf("GetCurrentUser() user = %#v", currentResponse.GetUser())
	}

	refreshResponse, err := rpcClient.RefreshToken(context.Background(), &syncnestv1.RefreshTokenRequest{RefreshToken: loginResponse.GetRefreshToken()})
	if err != nil || refreshResponse.GetAccessToken() == "" || refreshResponse.GetRefreshToken() == "" {
		t.Fatalf("RefreshToken() = %#v, %v", refreshResponse, err)
	}
	if _, err := rpcClient.RefreshToken(context.Background(), &syncnestv1.RefreshTokenRequest{RefreshToken: loginResponse.GetRefreshToken()}); connect.CodeOf(err) != connect.CodeUnauthenticated {
		t.Fatalf("RefreshToken(old token) error = %v, want unauthenticated", err)
	}

	if _, err := rpcClient.Logout(context.Background(), &syncnestv1.LogoutRequest{RefreshToken: refreshResponse.GetRefreshToken()}); err != nil {
		t.Fatalf("Logout() error = %v", err)
	}

	staleContext, staleCall := connect.NewClientContext(context.Background())
	staleCall.RequestHeader().Set("Authorization", "Bearer "+refreshResponse.GetAccessToken())
	if _, err := rpcClient.GetCurrentUser(staleContext, &syncnestv1.GetCurrentUserRequest{}); connect.CodeOf(err) != connect.CodeUnauthenticated {
		t.Fatalf("GetCurrentUser() after logout error = %v, want unauthenticated", err)
	}
}
