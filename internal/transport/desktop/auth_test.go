package desktop

import (
	"context"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connectinprocess"
	"github.com/golang/mock/gomock"

	"github.com/syncnest-io/syncnest-server/internal/module/user"
	usermodel "github.com/syncnest-io/syncnest-server/internal/module/user/model"
	"github.com/syncnest-io/syncnest-server/pkg/db"
	desktopv1 "github.com/syncnest-io/syncnest-server/pkg/proto/syncnest/desktop/v1"
)

func TestDesktopAuthenticationRPCs(t *testing.T) {
	controller := gomock.NewController(t)
	users := user.NewMockService(controller)
	now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	currentUser := usermodel.User{
		Model:       db.Model{ID: 7},
		Username:    "desktop-user",
		DisplayName: "Desktop User",
		Role:        usermodel.RoleUser,
	}
	loginTokens := usermodel.TokenPair{
		AccessToken:           "access-token",
		RefreshToken:          "refresh-token",
		AccessTokenExpiresAt:  now.Add(time.Hour),
		RefreshTokenExpiresAt: now.Add(24 * time.Hour),
	}
	refreshedTokens := usermodel.TokenPair{
		AccessToken:           "next-access-token",
		RefreshToken:          "next-refresh-token",
		AccessTokenExpiresAt:  now.Add(2 * time.Hour),
		RefreshTokenExpiresAt: now.Add(48 * time.Hour),
	}
	users.EXPECT().Login(gomock.Any(), "desktop-user", "secret").Return(currentUser, loginTokens, nil)
	users.EXPECT().Current(gomock.Any(), "access-token").Return(currentUser, nil)
	users.EXPECT().Refresh(gomock.Any(), "refresh-token").Return(refreshedTokens, nil)
	users.EXPECT().ChangePassword(gomock.Any(), "access-token", "secret", "new-secret").Return(currentUser, refreshedTokens, nil)
	users.EXPECT().Logout(gomock.Any(), "next-refresh-token").Return(nil)

	client := newDesktopAuthClient(&AuthService{users: users})
	loginResponse, err := client.Login(context.Background(), &desktopv1.DesktopAuthServiceLoginRequest{Username: "desktop-user", Password: "secret"})
	if err != nil {
		t.Fatalf("Login() error = %v", err)
	}
	if loginResponse.GetUser().GetId() != "7" || loginResponse.GetAccessToken() != "access-token" || loginResponse.GetRefreshToken() != "refresh-token" {
		t.Fatalf("Login() response = %#v", loginResponse)
	}

	currentContext, call := connect.NewClientContext(context.Background())
	call.RequestHeader().Set("Authorization", "Bearer access-token")
	currentResponse, err := client.GetCurrentUser(currentContext, &desktopv1.DesktopAuthServiceGetCurrentUserRequest{})
	if err != nil || currentResponse.GetUser().GetUsername() != "desktop-user" {
		t.Fatalf("GetCurrentUser() = %#v, %v", currentResponse, err)
	}

	refreshResponse, err := client.RefreshToken(context.Background(), &desktopv1.DesktopAuthServiceRefreshTokenRequest{RefreshToken: "refresh-token"})
	if err != nil || refreshResponse.GetAccessToken() != "next-access-token" || refreshResponse.GetRefreshToken() != "next-refresh-token" {
		t.Fatalf("RefreshToken() = %#v, %v", refreshResponse, err)
	}
	if _, err := client.Logout(context.Background(), &desktopv1.DesktopAuthServiceLogoutRequest{RefreshToken: "next-refresh-token"}); err != nil {
		t.Fatalf("Logout() error = %v", err)
	}

	changeContext, changeCall := connect.NewClientContext(context.Background())
	changeCall.RequestHeader().Set("Authorization", "Bearer access-token")
	changeResponse, err := client.ChangePassword(changeContext, &desktopv1.DesktopAuthServiceChangePasswordRequest{
		CurrentPassword: "secret",
		NewPassword:     "new-secret",
	})
	if err != nil || changeResponse.GetAccessToken() != "next-access-token" || changeResponse.GetRefreshToken() != "next-refresh-token" {
		t.Fatalf("ChangePassword() = %#v, %v", changeResponse, err)
	}
}

func TestDesktopLoginRejectsInvalidCredentials(t *testing.T) {
	controller := gomock.NewController(t)
	users := user.NewMockService(controller)
	users.EXPECT().Login(gomock.Any(), "desktop-user", "wrong").Return(usermodel.User{}, usermodel.TokenPair{}, user.ErrInvalidCredentials)
	client := newDesktopAuthClient(&AuthService{users: users})
	_, err := client.Login(context.Background(), &desktopv1.DesktopAuthServiceLoginRequest{Username: "desktop-user", Password: "wrong"})
	if connect.CodeOf(err) != connect.CodeUnauthenticated {
		t.Fatalf("Login() error = %v", err)
	}
}

func newDesktopAuthClient(service desktopv1.DesktopAuthServiceHandler) desktopv1.DesktopAuthServiceClient {
	server := connect.NewServer()
	desktopv1.RegisterDesktopAuthServiceHandler(server, service)
	return desktopv1.NewDesktopAuthServiceClient(connect.NewClient(connectinprocess.New(server)))
}
