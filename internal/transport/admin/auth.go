package admin

import (
	"context"
	"errors"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"github.com/syncnest-io/syncnest-server/internal/module/user"
	usermodel "github.com/syncnest-io/syncnest-server/internal/module/user/model"
	adminv1 "github.com/syncnest-io/syncnest-server/pkg/proto/syncnest/admin/v1"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func (s *Service) Login(ctx context.Context, request *adminv1.LoginRequest) (*adminv1.LoginResponse, error) {
	if s.login != nil {
		allowed, retryAfter, err := s.login.allow(ctx, request.GetUsername())
		if err != nil {
			return nil, connect.NewError(connect.CodeUnavailable, "login protection unavailable")
		}
		if !allowed {
			return nil, rateLimitedError(ctx, retryAfter)
		}
	}
	currentUser, tokens, err := s.users.Login(ctx, request.GetUsername(), request.GetPassword())
	if errors.Is(err, user.ErrInvalidCredentials) {
		if s.login != nil {
			locked, count, protectionErr := s.login.recordFailure(ctx, request.GetUsername())
			if protectionErr != nil {
				return nil, connect.NewError(connect.CodeUnavailable, "login protection unavailable")
			}
			s.login.logFailure(ctx, request.GetUsername(), count)
			if locked {
				return nil, rateLimitedError(ctx, loginFailureWindow)
			}
		}
		return nil, connect.NewError(connect.CodeUnauthenticated, "invalid credentials")
	}
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "login failed")
	}
	if s.login != nil {
		s.login.clearFailure(ctx, request.GetUsername())
	}
	setAuthCookies(ctx, tokens)

	return &adminv1.LoginResponse{
		User:                  userToProto(currentUser),
		AccessTokenExpiresAt:  timestamppb.New(tokens.AccessTokenExpiresAt),
		RefreshTokenExpiresAt: timestamppb.New(tokens.RefreshTokenExpiresAt),
	}, nil
}

func (s *Service) RefreshToken(ctx context.Context, request *adminv1.RefreshTokenRequest) (*adminv1.RefreshTokenResponse, error) {
	refreshToken := requestCookie(ctx, refreshCookieName)
	if refreshToken == "" {
		refreshToken = request.GetRefreshToken()
	}
	tokens, err := s.users.Refresh(ctx, refreshToken)
	if errors.Is(err, user.ErrInvalidSession) {
		clearAuthCookies(ctx)
		return nil, connect.NewError(connect.CodeUnauthenticated, "invalid refresh token")
	}
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "token refresh failed")
	}
	setAuthCookies(ctx, tokens)
	return &adminv1.RefreshTokenResponse{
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

func (s *Service) ChangePassword(ctx context.Context, request *adminv1.ChangePasswordRequest) (*adminv1.ChangePasswordResponse, error) {
	currentUser, tokens, err := s.users.ChangePassword(ctx, bearerToken(ctx), request.GetCurrentPassword(), request.GetNewPassword())
	if errors.Is(err, user.ErrInvalidSession) {
		return nil, connect.NewError(connect.CodeUnauthenticated, "authentication required")
	}
	if errors.Is(err, user.ErrInvalidCredentials) {
		return nil, connect.NewError(connect.CodeInvalidArgument, "current password is incorrect")
	}
	if errors.Is(err, user.ErrInvalidUser) {
		return nil, connect.NewError(connect.CodeInvalidArgument, "new password is invalid")
	}
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "change password failed")
	}
	setAuthCookies(ctx, tokens)
	return &adminv1.ChangePasswordResponse{
		User:                 userToProto(currentUser),
		AccessTokenExpiresAt: timestamppb.New(tokens.AccessTokenExpiresAt), RefreshTokenExpiresAt: timestamppb.New(tokens.RefreshTokenExpiresAt),
	}, nil
}

func (s *Service) ListSessions(ctx context.Context, _ *adminv1.ListSessionsRequest) (*adminv1.ListSessionsResponse, error) {
	sessions, err := s.users.ListSessions(ctx, bearerToken(ctx))
	if errors.Is(err, user.ErrInvalidSession) {
		return nil, connect.NewError(connect.CodeUnauthenticated, "authentication required")
	}
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "list sessions failed")
	}
	response := &adminv1.ListSessionsResponse{Sessions: make([]*adminv1.Session, 0, len(sessions))}
	for _, session := range sessions {
		response.Sessions = append(response.Sessions, &adminv1.Session{
			Id: session.ID, Label: session.Label, CreatedAt: timestamppb.New(session.CreatedAt),
			ExpiresAt: timestamppb.New(session.ExpiresAt), LastSeenAt: timestamppb.New(session.LastSeenAt), Current: session.Current,
		})
	}
	return response, nil
}

func (s *Service) RevokeSession(ctx context.Context, request *adminv1.RevokeSessionRequest) (*adminv1.RevokeSessionResponse, error) {
	if request.GetSessionId() == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, "session id is required")
	}
	if err := s.users.RevokeSession(ctx, bearerToken(ctx), request.GetSessionId()); errors.Is(err, user.ErrInvalidSession) {
		return nil, connect.NewError(connect.CodeUnauthenticated, "invalid session")
	} else if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "revoke session failed")
	}
	return &adminv1.RevokeSessionResponse{}, nil
}

func (s *Service) RevokeOtherSessions(ctx context.Context, _ *adminv1.RevokeOtherSessionsRequest) (*adminv1.RevokeOtherSessionsResponse, error) {
	tokens, err := s.users.RevokeOtherSessions(ctx, bearerToken(ctx))
	if errors.Is(err, user.ErrInvalidSession) {
		return nil, connect.NewError(connect.CodeUnauthenticated, "authentication required")
	}
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "revoke other sessions failed")
	}
	setAuthCookies(ctx, tokens)
	return &adminv1.RevokeOtherSessionsResponse{
		AccessTokenExpiresAt: timestamppb.New(tokens.AccessTokenExpiresAt), RefreshTokenExpiresAt: timestamppb.New(tokens.RefreshTokenExpiresAt),
	}, nil
}

func (s *Service) Logout(ctx context.Context, request *adminv1.LogoutRequest) (*adminv1.LogoutResponse, error) {
	refreshToken := requestCookie(ctx, refreshCookieName)
	if refreshToken == "" {
		refreshToken = request.GetRefreshToken()
	}
	if err := s.users.Logout(ctx, refreshToken); err != nil && !errors.Is(err, user.ErrInvalidSession) {
		return nil, connect.NewError(connect.CodeInternal, "logout failed")
	}
	clearAuthCookies(ctx)
	return &adminv1.LogoutResponse{}, nil
}

const (
	accessCookieName  = "syncnest_admin_access"
	refreshCookieName = "syncnest_admin_refresh"
)

func setAuthCookies(ctx context.Context, tokens usermodel.TokenPair) {
	callInfo, ok := connect.CallInfoForServerContext(ctx)
	if !ok {
		return
	}
	secure := secureAuthCookie(ctx)
	callInfo.ResponseHeader().Set("Cache-Control", "no-store")
	callInfo.ResponseHeader().Add("Set-Cookie", (&http.Cookie{
		Name:     accessCookieName,
		Value:    tokens.AccessToken,
		Path:     "/",
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteStrictMode,
		Expires:  tokens.AccessTokenExpiresAt,
		MaxAge:   cookieMaxAge(tokens.AccessTokenExpiresAt),
	}).String())
	callInfo.ResponseHeader().Add("Set-Cookie", (&http.Cookie{
		Name:     refreshCookieName,
		Value:    tokens.RefreshToken,
		Path:     "/",
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteStrictMode,
		Expires:  tokens.RefreshTokenExpiresAt,
		MaxAge:   cookieMaxAge(tokens.RefreshTokenExpiresAt),
	}).String())
}

func clearAuthCookies(ctx context.Context) {
	callInfo, ok := connect.CallInfoForServerContext(ctx)
	if !ok {
		return
	}
	secure := secureAuthCookie(ctx)
	callInfo.ResponseHeader().Set("Cache-Control", "no-store")
	for _, name := range []string{accessCookieName, refreshCookieName} {
		callInfo.ResponseHeader().Add("Set-Cookie", (&http.Cookie{
			Name: name, Value: "", Path: "/", HttpOnly: true, Secure: secure,
			SameSite: http.SameSiteStrictMode, MaxAge: -1, Expires: time.Unix(1, 0),
		}).String())
	}
}

// Local HTTP deployments are useful for development and private LANs where no
// TLS terminator is configured. Keep Secure on for every other HTTP host and
// for requests that arrived through HTTPS, including reverse proxies.
func secureAuthCookie(ctx context.Context) bool {
	serverInfo, ok := connecthttp.ServerInfoForContext(ctx)
	if !ok || serverInfo.TLS() != nil {
		return true
	}
	callInfo, ok := connect.CallInfoForServerContext(ctx)
	if !ok {
		return true
	}
	forwardedProto := strings.TrimSpace(strings.Split(callInfo.RequestHeader().Get("X-Forwarded-Proto"), ",")[0])
	if strings.EqualFold(forwardedProto, "https") {
		return true
	}
	return !isLocalHTTPHost(callInfo.RequestHeader().Get("Host"))
}

func isLocalHTTPHost(host string) bool {
	host = strings.TrimSpace(host)
	if host == "" {
		return false
	}
	if parsedHost, _, err := net.SplitHostPort(host); err == nil {
		host = parsedHost
	} else {
		host = strings.Trim(host, "[]")
	}
	if strings.EqualFold(host, "localhost") || strings.HasSuffix(strings.ToLower(host), ".localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && (ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsUnspecified())
}

func cookieMaxAge(expiresAt time.Time) int {
	seconds := int(time.Until(expiresAt).Seconds())
	if seconds < 1 {
		return 1
	}
	return seconds
}

func requestCookie(ctx context.Context, name string) string {
	callInfo, ok := connect.CallInfoForServerContext(ctx)
	if !ok {
		return ""
	}
	request := &http.Request{Header: http.Header{"Cookie": callInfo.RequestHeader().Values("Cookie")}}
	cookie, err := request.Cookie(name)
	if err != nil {
		return ""
	}
	return cookie.Value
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
		return requestCookie(ctx, accessCookieName)
	}
	authorization := strings.TrimSpace(callInfo.RequestHeader().Get("Authorization"))
	scheme, token, ok := strings.Cut(authorization, " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") {
		return requestCookie(ctx, accessCookieName)
	}
	if token = strings.TrimSpace(token); token == "" {
		return requestCookie(ctx, accessCookieName)
	}
	return token
}
