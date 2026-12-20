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
	currentUser, tokens, err := s.users.LoginWithDevice(ctx, request.GetUsername(), request.GetPassword(), usermodel.SessionDevice{
		Name:                request.GetDeviceName(),
		Platform:            request.GetPlatform(),
		AppVersion:          request.GetAppVersion(),
		EncryptionPublicKey: request.GetDeviceEncryptionPublicKey(),
		SigningPublicKey:    request.GetDeviceSigningPublicKey(),
	})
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

func (s *AuthService) ChangePassword(ctx context.Context, request *desktopv1.DesktopAuthServiceChangePasswordRequest) (*desktopv1.DesktopAuthServiceChangePasswordResponse, error) {
	currentUser, tokens, err := s.users.ChangePassword(ctx, bearerToken(ctx), request.GetCurrentPassword(), request.GetNewPassword())
	if errors.Is(err, user.ErrInvalidSession) || errors.Is(err, user.ErrInvalidCredentials) {
		return nil, connect.NewError(connect.CodeUnauthenticated, "current password is incorrect or authentication expired")
	}
	if errors.Is(err, user.ErrInvalidUser) {
		return nil, connect.NewError(connect.CodeInvalidArgument, "current and new passwords must be different and non-empty")
	}
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "password change failed")
	}
	return &desktopv1.DesktopAuthServiceChangePasswordResponse{
		User:                  desktopUserToProto(currentUser),
		AccessToken:           tokens.AccessToken,
		RefreshToken:          tokens.RefreshToken,
		AccessTokenExpiresAt:  timestamppb.New(tokens.AccessTokenExpiresAt),
		RefreshTokenExpiresAt: timestamppb.New(tokens.RefreshTokenExpiresAt),
	}, nil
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

func (s *AuthService) BeginDevicePairing(ctx context.Context, request *desktopv1.BeginDevicePairingRequest) (*desktopv1.BeginDevicePairingResponse, error) {
	pairing, err := s.users.BeginDevicePairing(ctx, bearerToken(ctx), request.GetDeviceEncryptionPublicKey(), request.GetDeviceSigningPublicKey(), request.GetDeviceName())
	if errors.Is(err, user.ErrInvalidSession) {
		return nil, connect.NewError(connect.CodeUnauthenticated, "authentication required")
	}
	if err != nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, "invalid device pairing request")
	}
	return &desktopv1.BeginDevicePairingResponse{PairingId: pairing.ID, ExpiresAt: timestamppb.New(pairing.ExpiresAt)}, nil
}

func (s *AuthService) GetDevicePairing(ctx context.Context, request *desktopv1.GetDevicePairingRequest) (*desktopv1.GetDevicePairingResponse, error) {
	target, err := s.users.GetDevicePairing(ctx, bearerToken(ctx), request.GetPairingId())
	if errors.Is(err, user.ErrInvalidSession) {
		return nil, connect.NewError(connect.CodeUnauthenticated, "authentication required")
	}
	if err != nil {
		return nil, connect.NewError(connect.CodeNotFound, "device pairing not found")
	}
	return &desktopv1.GetDevicePairingResponse{
		TargetEncryptionPublicKey: target.EncryptionPublicKey,
		TargetDeviceName:          target.DeviceName,
		ExpiresAt:                 timestamppb.New(target.ExpiresAt),
	}, nil
}

func (s *AuthService) ApproveDevicePairing(ctx context.Context, request *desktopv1.ApproveDevicePairingRequest) (*desktopv1.ApproveDevicePairingResponse, error) {
	err := s.users.ApproveDevicePairing(ctx, bearerToken(ctx), request.GetPairingId(), request.GetEncryptedBundle(), request.GetSourceSignature(), request.GetSourceEncryptionPublicKey(), request.GetSourceSigningPublicKey())
	if errors.Is(err, user.ErrInvalidSession) {
		return nil, connect.NewError(connect.CodeUnauthenticated, "authentication required")
	}
	if err != nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, "invalid device pairing")
	}
	return &desktopv1.ApproveDevicePairingResponse{}, nil
}

func (s *AuthService) CompleteDevicePairing(ctx context.Context, request *desktopv1.CompleteDevicePairingRequest) (*desktopv1.CompleteDevicePairingResponse, error) {
	bundle, err := s.users.CompleteDevicePairing(ctx, bearerToken(ctx), request.GetPairingId())
	if errors.Is(err, user.ErrInvalidSession) {
		return nil, connect.NewError(connect.CodeUnauthenticated, "authentication required")
	}
	if err != nil {
		return nil, connect.NewError(connect.CodeNotFound, "device pairing is not ready")
	}
	return &desktopv1.CompleteDevicePairingResponse{
		EncryptedBundle:        bundle.EncryptedBundle,
		SourceSigningPublicKey: bundle.SourceSigningPublicKey,
		SourceSignature:        bundle.SourceSignature,
		SourceDeviceName:       bundle.SourceDeviceName,
		ExpiresAt:              timestamppb.New(bundle.ExpiresAt),
	}, nil
}

func (s *AuthService) ListSessions(ctx context.Context, _ *desktopv1.DesktopAuthServiceListSessionsRequest) (*desktopv1.DesktopAuthServiceListSessionsResponse, error) {
	sessions, err := s.users.ListSessions(ctx, bearerToken(ctx))
	if errors.Is(err, user.ErrInvalidSession) {
		return nil, connect.NewError(connect.CodeUnauthenticated, "authentication required")
	}
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "session list failed")
	}
	items := make([]*desktopv1.DesktopSession, 0, len(sessions))
	for _, session := range sessions {
		items = append(items, desktopSessionToProto(session))
	}
	return &desktopv1.DesktopAuthServiceListSessionsResponse{Sessions: items}, nil
}

func (s *AuthService) RevokeSession(ctx context.Context, request *desktopv1.DesktopAuthServiceRevokeSessionRequest) (*desktopv1.DesktopAuthServiceRevokeSessionResponse, error) {
	if request.GetSessionId() == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, "session id is required")
	}
	err := s.users.RevokeSession(ctx, bearerToken(ctx), request.GetSessionId())
	if errors.Is(err, user.ErrInvalidSession) {
		return nil, connect.NewError(connect.CodeUnauthenticated, "session not found or authentication expired")
	}
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "session revoke failed")
	}
	return &desktopv1.DesktopAuthServiceRevokeSessionResponse{}, nil
}

func (s *AuthService) RevokeOtherSessions(ctx context.Context, _ *desktopv1.DesktopAuthServiceRevokeOtherSessionsRequest) (*desktopv1.DesktopAuthServiceRevokeOtherSessionsResponse, error) {
	tokens, err := s.users.RevokeOtherSessions(ctx, bearerToken(ctx))
	if errors.Is(err, user.ErrInvalidSession) {
		return nil, connect.NewError(connect.CodeUnauthenticated, "authentication required")
	}
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "revoke other sessions failed")
	}
	return &desktopv1.DesktopAuthServiceRevokeOtherSessionsResponse{
		AccessToken:           tokens.AccessToken,
		RefreshToken:          tokens.RefreshToken,
		AccessTokenExpiresAt:  timestamppb.New(tokens.AccessTokenExpiresAt),
		RefreshTokenExpiresAt: timestamppb.New(tokens.RefreshTokenExpiresAt),
	}, nil
}

func desktopSessionToProto(session usermodel.SessionInfo) *desktopv1.DesktopSession {
	return &desktopv1.DesktopSession{
		Id:         session.ID,
		DeviceName: session.DeviceName,
		Platform:   session.Platform,
		AppVersion: session.AppVersion,
		CreatedAt:  timestamppb.New(session.CreatedAt),
		LastSeenAt: timestamppb.New(session.LastSeenAt),
		ExpiresAt:  timestamppb.New(session.ExpiresAt),
		Current:    session.Current,
	}
}

func desktopUserToProto(currentUser usermodel.User) *desktopv1.DesktopUser {
	return &desktopv1.DesktopUser{
		Id:          strconv.FormatInt(currentUser.ID, 10),
		Username:    currentUser.Username,
		DisplayName: currentUser.DisplayName,
		Role:        string(currentUser.Role),
	}
}
