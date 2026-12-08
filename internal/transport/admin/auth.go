package admin

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"connectrpc.com/connect/v2"
	"github.com/syncnest-io/syncnest-server/internal/module/user"
	usermodel "github.com/syncnest-io/syncnest-server/internal/module/user/model"
	adminv1 "github.com/syncnest-io/syncnest-server/pkg/proto/syncnest/admin/v1"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func (s *Service) Login(ctx context.Context, request *adminv1.LoginRequest) (*adminv1.LoginResponse, error) {
	currentUser, tokens, err := s.users.Login(ctx, request.GetUsername(), request.GetPassword())
	if errors.Is(err, user.ErrInvalidCredentials) {
		return nil, connect.NewError(connect.CodeUnauthenticated, "invalid credentials")
	}
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "login failed")
	}

	return &adminv1.LoginResponse{
		User:                  userToProto(currentUser),
		AccessToken:           tokens.AccessToken,
		RefreshToken:          tokens.RefreshToken,
		AccessTokenExpiresAt:  timestamppb.New(tokens.AccessTokenExpiresAt),
		RefreshTokenExpiresAt: timestamppb.New(tokens.RefreshTokenExpiresAt),
	}, nil
}

func (s *Service) RefreshToken(ctx context.Context, request *adminv1.RefreshTokenRequest) (*adminv1.RefreshTokenResponse, error) {
	tokens, err := s.users.Refresh(ctx, request.GetRefreshToken())
	if errors.Is(err, user.ErrInvalidSession) {
		return nil, connect.NewError(connect.CodeUnauthenticated, "invalid refresh token")
	}
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "token refresh failed")
	}
	return &adminv1.RefreshTokenResponse{
		AccessToken:           tokens.AccessToken,
		RefreshToken:          tokens.RefreshToken,
		AccessTokenExpiresAt:  timestamppb.New(tokens.AccessTokenExpiresAt),
		RefreshTokenExpiresAt: timestamppb.New(tokens.RefreshTokenExpiresAt),
	}, nil
}

func (s *Service) GetCurrentUser(ctx context.Context, _ *adminv1.GetCurrentUserRequest) (*adminv1.GetCurrentUserResponse, error) {
	currentUser, err := s.users.Current(ctx, bearerToken(ctx))
	if errors.Is(err, user.ErrInvalidSession) {
		return nil, connect.NewError(connect.CodeUnauthenticated, "authentication required")
	}
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "user lookup failed")
	}
	return &adminv1.GetCurrentUserResponse{User: userToProto(currentUser)}, nil
}

func (s *Service) Logout(ctx context.Context, request *adminv1.LogoutRequest) (*adminv1.LogoutResponse, error) {
	if request.GetRefreshToken() == "" {
		return &adminv1.LogoutResponse{}, nil
	}
	if err := s.users.Logout(ctx, request.GetRefreshToken()); err != nil && !errors.Is(err, user.ErrInvalidSession) {
		return nil, connect.NewError(connect.CodeInternal, "logout failed")
	}
	return &adminv1.LogoutResponse{}, nil
}

func userToProto(currentUser usermodel.User) *adminv1.User {
	status := currentUser.Status
	if status == "" {
		status = usermodel.StatusEnabled
	}
	return &adminv1.User{
		Id:          strconv.FormatInt(currentUser.ID, 10),
		Username:    currentUser.Username,
		DisplayName: currentUser.DisplayName,
		Role:        string(currentUser.Role),
		Status:      string(status),
	}
}

func bearerToken(ctx context.Context) string {
	callInfo, ok := connect.CallInfoForServerContext(ctx)
	if !ok {
		return ""
	}
	authorization := strings.TrimSpace(callInfo.RequestHeader().Get("Authorization"))
	scheme, token, ok := strings.Cut(authorization, " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") {
		return ""
	}
	return strings.TrimSpace(token)
}
