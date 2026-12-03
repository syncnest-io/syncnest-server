package desktop

import (
	"context"
	"errors"
	"strconv"

	"connectrpc.com/connect/v2"
	"github.com/samber/do/v2"

	"github.com/syncnest-io/syncnest-server/internal/module/user"
	usermodel "github.com/syncnest-io/syncnest-server/internal/module/user/model"
	desktopv1 "github.com/syncnest-io/syncnest-server/pkg/proto/syncnest/desktop/v1"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type AuthService struct {
	users user.Service
}

func NewAuth(i do.Injector) (desktopv1.DesktopAuthServiceHandler, error) {
	users, err := do.Invoke[user.Service](i)
	if err != nil {
		return nil, err
	}
	return &AuthService{users: users}, nil
}

func (s *AuthService) Login(ctx context.Context, request *desktopv1.DesktopAuthServiceLoginRequest) (*desktopv1.DesktopAuthServiceLoginResponse, error) {
	currentUser, tokens, err := s.users.Login(ctx, request.GetUsername(), request.GetPassword())
	if errors.Is(err, user.ErrInvalidCredentials) {
		return nil, connect.NewError(connect.CodeUnauthenticated, "invalid credentials")
	}
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "login failed")
	}
	return &desktopv1.DesktopAuthServiceLoginResponse{
		User:                  desktopUserToProto(currentUser),
		AccessToken:           tokens.AccessToken,
		RefreshToken:          tokens.RefreshToken,
		AccessTokenExpiresAt:  timestamppb.New(tokens.AccessTokenExpiresAt),
		RefreshTokenExpiresAt: timestamppb.New(tokens.RefreshTokenExpiresAt),
	}, nil
}

func (s *AuthService) RefreshToken(ctx context.Context, request *desktopv1.DesktopAuthServiceRefreshTokenRequest) (*desktopv1.DesktopAuthServiceRefreshTokenResponse, error) {
	tokens, err := s.users.Refresh(ctx, request.GetRefreshToken())
	if errors.Is(err, user.ErrInvalidSession) {
		return nil, connect.NewError(connect.CodeUnauthenticated, "invalid refresh token")
	}
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "token refresh failed")
	}
	return &desktopv1.DesktopAuthServiceRefreshTokenResponse{
		AccessToken:           tokens.AccessToken,
		RefreshToken:          tokens.RefreshToken,
		AccessTokenExpiresAt:  timestamppb.New(tokens.AccessTokenExpiresAt),
		RefreshTokenExpiresAt: timestamppb.New(tokens.RefreshTokenExpiresAt),
	}, nil
}

func (s *AuthService) GetCurrentUser(ctx context.Context, _ *desktopv1.DesktopAuthServiceGetCurrentUserRequest) (*desktopv1.DesktopAuthServiceGetCurrentUserResponse, error) {
	currentUser, err := s.users.Current(ctx, bearerToken(ctx))
	if errors.Is(err, user.ErrInvalidSession) {
		return nil, connect.NewError(connect.CodeUnauthenticated, "authentication required")
	}
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "user lookup failed")
	}
	return &desktopv1.DesktopAuthServiceGetCurrentUserResponse{User: desktopUserToProto(currentUser)}, nil
}

func (s *AuthService) Logout(ctx context.Context, request *desktopv1.DesktopAuthServiceLogoutRequest) (*desktopv1.DesktopAuthServiceLogoutResponse, error) {
	if request.GetRefreshToken() == "" {
		return &desktopv1.DesktopAuthServiceLogoutResponse{}, nil
	}
	if err := s.users.Logout(ctx, request.GetRefreshToken()); err != nil && !errors.Is(err, user.ErrInvalidSession) {
		return nil, connect.NewError(connect.CodeInternal, "logout failed")
	}
	return &desktopv1.DesktopAuthServiceLogoutResponse{}, nil
}

func desktopUserToProto(currentUser usermodel.User) *desktopv1.DesktopUser {
	return &desktopv1.DesktopUser{
		Id:          strconv.FormatInt(currentUser.ID, 10),
		Username:    currentUser.Username,
		DisplayName: currentUser.DisplayName,
		Role:        string(currentUser.Role),
	}
}
