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
	users.EXPECT().LoginWithDevice(gomock.Any(), "desktop-user", "secret", usermodel.SessionDevice{
		Name: "Studio Mac", Platform: "darwin", AppVersion: "1.2.3",
	}).Return(currentUser, loginTokens, nil)
	users.EXPECT().Current(gomock.Any(), "access-token").Return(currentUser, nil)
	users.EXPECT().Refresh(gomock.Any(), "refresh-token").Return(refreshedTokens, nil)
	users.EXPECT().ChangePassword(gomock.Any(), "access-token", "secret", "new-secret").Return(currentUser, refreshedTokens, nil)
	users.EXPECT().Logout(gomock.Any(), "next-refresh-token").Return(nil)

	client := newDesktopAuthClient(&AuthService{users: users})
	loginResponse, err := client.Login(context.Background(), &desktopv1.DesktopAuthServiceLoginRequest{
		Username:   "desktop-user",
		Password:   "secret",
		DeviceName: "Studio Mac",
		Platform:   "darwin",
		AppVersion: "1.2.3",
	})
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
	users.EXPECT().LoginWithDevice(gomock.Any(), "desktop-user", "wrong", gomock.Any()).Return(usermodel.User{}, usermodel.TokenPair{}, user.ErrInvalidCredentials)
	client := newDesktopAuthClient(&AuthService{users: users})
	_, err := client.Login(context.Background(), &desktopv1.DesktopAuthServiceLoginRequest{Username: "desktop-user", Password: "wrong"})
	if connect.CodeOf(err) != connect.CodeUnauthenticated {
		t.Fatalf("Login() error = %v", err)
	}
}

func TestDesktopSessionManagementRPCs(t *testing.T) {
	controller := gomock.NewController(t)
	users := user.NewMockService(controller)
	now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	sessions := []usermodel.SessionInfo{
		{
			ID: "7", DeviceName: "Studio Mac", Platform: "darwin", AppVersion: "1.2.3",
			CreatedAt: now, LastSeenAt: now.Add(time.Minute), ExpiresAt: now.Add(24 * time.Hour), Current: true,
		},
		{
			ID: "9", DeviceName: "Office PC", Platform: "windows", AppVersion: "1.2.0",
			CreatedAt: now.Add(-time.Hour), LastSeenAt: now.Add(-2 * time.Minute), ExpiresAt: now.Add(23 * time.Hour),
		},
	}
	rotatedTokens := usermodel.TokenPair{
		AccessToken:           "rotated-access-token",
		RefreshToken:          "rotated-refresh-token",
		AccessTokenExpiresAt:  now.Add(time.Hour),
		RefreshTokenExpiresAt: now.Add(24 * time.Hour),
	}
	users.EXPECT().ListSessions(gomock.Any(), "access-token").Return(sessions, nil)
	users.EXPECT().RevokeSession(gomock.Any(), "access-token", "9").Return(nil)
	users.EXPECT().RevokeOtherSessions(gomock.Any(), "access-token").Return(rotatedTokens, nil)

	client := newDesktopAuthClient(&AuthService{users: users})

	authContext, authCall := connect.NewClientContext(context.Background())
	authCall.RequestHeader().Set("Authorization", "Bearer access-token")
	listResponse, err := client.ListSessions(authContext, &desktopv1.DesktopAuthServiceListSessionsRequest{})
	if err != nil {
		t.Fatalf("ListSessions() error = %v", err)
	}
	if len(listResponse.GetSessions()) != 2 {
		t.Fatalf("ListSessions() sessions = %#v", listResponse.GetSessions())
	}
	first := listResponse.GetSessions()[0]
	if first.GetId() != "7" || !first.GetCurrent() || first.GetDeviceName() != "Studio Mac" || first.GetPlatform() != "darwin" || first.GetAppVersion() != "1.2.3" {
		t.Fatalf("ListSessions() current session = %#v", first)
	}
	if first.GetCreatedAt().AsTime() != now || first.GetExpiresAt().AsTime() != now.Add(24*time.Hour) {
		t.Fatalf("ListSessions() timestamps = %#v", first)
	}
	if _, err := client.RevokeSession(authContext, &desktopv1.DesktopAuthServiceRevokeSessionRequest{SessionId: "9"}); err != nil {
		t.Fatalf("RevokeSession() error = %v", err)
	}
	revokeOtherResponse, err := client.RevokeOtherSessions(authContext, &desktopv1.DesktopAuthServiceRevokeOtherSessionsRequest{})
	if err != nil {
		t.Fatalf("RevokeOtherSessions() error = %v", err)
	}
	if revokeOtherResponse.GetAccessToken() != "rotated-access-token" || revokeOtherResponse.GetRefreshToken() != "rotated-refresh-token" {
		t.Fatalf("RevokeOtherSessions() = %#v", revokeOtherResponse)
	}
}

func TestDesktopRevokeSessionRequiresSessionID(t *testing.T) {
	controller := gomock.NewController(t)
	users := user.NewMockService(controller)
	client := newDesktopAuthClient(&AuthService{users: users})
	authContext, authCall := connect.NewClientContext(context.Background())
	authCall.RequestHeader().Set("Authorization", "Bearer access-token")
	_, err := client.RevokeSession(authContext, &desktopv1.DesktopAuthServiceRevokeSessionRequest{})
	if connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("RevokeSession() error = %v", err)
	}
}

func TestDesktopListSessionsRejectsExpiredToken(t *testing.T) {
	controller := gomock.NewController(t)
	users := user.NewMockService(controller)
	users.EXPECT().ListSessions(gomock.Any(), "expired-token").Return(nil, user.ErrInvalidSession)
	client := newDesktopAuthClient(&AuthService{users: users})
	authContext, authCall := connect.NewClientContext(context.Background())
	authCall.RequestHeader().Set("Authorization", "Bearer expired-token")
	_, err := client.ListSessions(authContext, &desktopv1.DesktopAuthServiceListSessionsRequest{})
	if connect.CodeOf(err) != connect.CodeUnauthenticated {
		t.Fatalf("ListSessions() error = %v", err)
	}
}

func newDesktopAuthClient(service desktopv1.DesktopAuthServiceHandler) desktopv1.DesktopAuthServiceClient {
	server := connect.NewServer()
	desktopv1.RegisterDesktopAuthServiceHandler(server, service)
	return desktopv1.NewDesktopAuthServiceClient(connect.NewClient(connectinprocess.New(server)))
}
