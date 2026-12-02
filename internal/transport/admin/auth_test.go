package admin_test

import (
	"context"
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
	syncnestv1 "github.com/syncnest-io/syncnest-server/pkg/proto/v1"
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
