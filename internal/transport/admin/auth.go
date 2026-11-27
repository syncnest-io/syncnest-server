package admin

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"github.com/syncnest-io/syncnest-server/internal/module/user"
	usermodel "github.com/syncnest-io/syncnest-server/internal/module/user/model"
	syncnestv1 "github.com/syncnest-io/syncnest-server/pkg/proto/v1"
)

const sessionCookieName = "syncnest_session"

func (s *Service) Login(ctx context.Context, request *syncnestv1.LoginRequest) (*syncnestv1.LoginResponse, error) {
	currentUser, session, err := s.users.Login(ctx, request.GetUsername(), request.GetPassword())
	if errors.Is(err, user.ErrInvalidCredentials) {
		return nil, connect.NewError(connect.CodeUnauthenticated, "invalid credentials")
	}
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "login failed")
	}

	addResponseCookie(ctx, &http.Cookie{
		Name:     sessionCookieName,
		Value:    session.Token,
		Path:     "/",
		Expires:  session.ExpiresAt,
		MaxAge:   maxAge(session.ExpiresAt),
		HttpOnly: true,
		Secure:   requestUsesTLS(ctx),
		SameSite: http.SameSiteLaxMode,
	})
	return &syncnestv1.LoginResponse{User: userToProto(currentUser)}, nil
}

func (s *Service) GetCurrentUser(ctx context.Context, _ *syncnestv1.GetCurrentUserRequest) (*syncnestv1.GetCurrentUserResponse, error) {
	currentUser, err := s.users.Current(ctx, sessionToken(ctx))
	if errors.Is(err, user.ErrInvalidSession) {
		clearSessionCookie(ctx)
		return nil, connect.NewError(connect.CodeUnauthenticated, "authentication required")
	}
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "user lookup failed")
	}
	return &syncnestv1.GetCurrentUserResponse{User: userToProto(currentUser)}, nil
}

func (s *Service) Logout(ctx context.Context, _ *syncnestv1.LogoutRequest) (*syncnestv1.LogoutResponse, error) {
	if token := sessionToken(ctx); token != "" {
		if err := s.users.Logout(ctx, token); err != nil {
			return nil, connect.NewError(connect.CodeInternal, "logout failed")
		}
	}
	clearSessionCookie(ctx)
	return &syncnestv1.LogoutResponse{}, nil
}

func userToProto(currentUser usermodel.User) *syncnestv1.User {
	return &syncnestv1.User{
		Id:          strconv.FormatInt(currentUser.ID, 10),
		Username:    currentUser.Username,
		DisplayName: currentUser.DisplayName,
		Role:        string(currentUser.Role),
	}
}

func sessionToken(ctx context.Context) string {
	callInfo, ok := connect.CallInfoForServerContext(ctx)
	if !ok {
		return ""
	}
	request := http.Request{Header: make(http.Header)}
	for _, value := range callInfo.RequestHeader().Values("Cookie") {
		request.Header.Add("Cookie", value)
	}
	cookie, err := request.Cookie(sessionCookieName)
	if err != nil {
		return ""
	}
	return cookie.Value
}

func addResponseCookie(ctx context.Context, cookie *http.Cookie) {
	if callInfo, ok := connect.CallInfoForServerContext(ctx); ok {
		callInfo.ResponseHeader().Add("Set-Cookie", cookie.String())
	}
}

func clearSessionCookie(ctx context.Context) {
	addResponseCookie(ctx, &http.Cookie{
		Name:     sessionCookieName,
		Path:     "/",
		MaxAge:   -1,
		Expires:  time.Unix(1, 0),
		HttpOnly: true,
		Secure:   requestUsesTLS(ctx),
		SameSite: http.SameSiteLaxMode,
	})
}

func requestUsesTLS(ctx context.Context) bool {
	serverInfo, ok := connecthttp.ServerInfoForContext(ctx)
	return ok && serverInfo.TLS() != nil
}

func maxAge(expiresAt time.Time) int {
	seconds := int(time.Until(expiresAt).Seconds())
	if seconds < 1 {
		return 1
	}
	return seconds
}
