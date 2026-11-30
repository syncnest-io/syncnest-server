package service

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/samber/do/v2"
	"golang.org/x/crypto/bcrypt"

	"github.com/syncnest-io/syncnest-server/internal/config"
	"github.com/syncnest-io/syncnest-server/internal/module/user"
	userdao "github.com/syncnest-io/syncnest-server/internal/module/user/dao"
	"github.com/syncnest-io/syncnest-server/internal/module/user/model"
)

const (
	jwtIssuer        = "syncnest"
	jwtAudience      = "syncnest-admin"
	accessTokenType  = "access"
	refreshTokenType = "refresh"
	accessTokenTTL   = 15 * time.Minute
	refreshTokenTTL  = 7 * 24 * time.Hour
)

type SeedUser struct {
	ID          int64
	Username    string
	DisplayName string
	Role        string
}

type Service struct {
	sessions    user.SessionCacheDAO
	users       map[string]storedUser
	jwtSecret   []byte
	currentTime func() time.Time
}

var _ user.Service = (*Service)(nil)

type storedUser struct {
	user         model.User
	passwordHash []byte
}

type tokenClaims struct {
	TokenType string `json:"token_type"`
	SessionID string `json:"sid"`
	jwt.RegisteredClaims
}

func Init(i do.Injector) {
	userdao.Init(i)
	do.Provide(i, New)
}

func New(i do.Injector) (user.Service, error) {
	cfg, err := do.Invoke[config.Config](i)
	if err != nil {
		return nil, err
	}
	sessions, err := do.Invoke[user.SessionCacheDAO](i)
	if err != nil {
		return nil, err
	}
	return NewWithDependencies(
		sessions,
		SeedUser{
			ID:          1,
			Username:    cfg.Auth.Username,
			DisplayName: cfg.Auth.DisplayName,
			Role:        "admin",
		},
		cfg.Auth.Password,
		cfg.Auth.JWTSecret,
	)
}

func NewWithDependencies(sessions user.SessionCacheDAO, seed SeedUser, password, jwtSecret string) (*Service, error) {
	initialUser := model.User{
		ID:          seed.ID,
		Username:    seed.Username,
		DisplayName: seed.DisplayName,
		Role:        model.Role(seed.Role),
	}
	username := normalizeUsername(initialUser.Username)
	if sessions == nil {
		return nil, errors.New("session cache DAO is required")
	}
	if username == "" || password == "" || len(jwtSecret) < 32 {
		return nil, errors.New("username, password, and a JWT secret of at least 32 bytes are required")
	}

	passwordHash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}
	initialUser.Username = username
	return &Service{
		sessions: sessions,
		users: map[string]storedUser{
			username: {user: initialUser, passwordHash: passwordHash},
		},
		jwtSecret:   []byte(jwtSecret),
		currentTime: time.Now,
	}, nil
}

func (s *Service) Login(ctx context.Context, username, password string) (model.User, user.TokenPair, error) {
	if err := ctx.Err(); err != nil {
		return model.User{}, user.TokenPair{}, err
	}

	stored, ok := s.users[normalizeUsername(username)]
	if !ok || bcrypt.CompareHashAndPassword(stored.passwordHash, []byte(password)) != nil {
		return model.User{}, user.TokenPair{}, user.ErrInvalidCredentials
	}

	sessionID, err := newTokenID()
	if err != nil {
		return model.User{}, user.TokenPair{}, err
	}
	tokens, refreshTokenID, err := s.issueTokenPair(stored.user.Username, sessionID)
	if err != nil {
		return model.User{}, user.TokenPair{}, err
	}
	state := model.SessionCache{Username: stored.user.Username, RefreshTokenID: refreshTokenID}
	if err := s.sessions.Create(ctx, sessionID, state, refreshTokenTTL); err != nil {
		return model.User{}, user.TokenPair{}, fmt.Errorf("store session: %w", err)
	}
	return stored.user, tokens, nil
}

func (s *Service) Refresh(ctx context.Context, refreshToken string) (user.TokenPair, error) {
	if err := ctx.Err(); err != nil {
		return user.TokenPair{}, err
	}
	claims, err := s.parseToken(refreshToken, refreshTokenType)
	if err != nil {
		return user.TokenPair{}, user.ErrInvalidSession
	}
	state, err := s.loadSession(ctx, claims)
	if err != nil {
		return user.TokenPair{}, err
	}
	if state.RefreshTokenID != claims.ID {
		return user.TokenPair{}, user.ErrInvalidSession
	}
	tokens, refreshTokenID, err := s.issueTokenPair(claims.Subject, claims.SessionID)
	if err != nil {
		return user.TokenPair{}, err
	}
	nextState := model.SessionCache{Username: state.Username, RefreshTokenID: refreshTokenID}
	rotated, err := s.sessions.Rotate(ctx, claims.SessionID, state, nextState, refreshTokenTTL)
	if err != nil {
		return user.TokenPair{}, fmt.Errorf("rotate session: %w", err)
	}
	if !rotated {
		return user.TokenPair{}, user.ErrInvalidSession
	}
	return tokens, nil
}

func (s *Service) Current(ctx context.Context, accessToken string) (model.User, error) {
	if err := ctx.Err(); err != nil {
		return model.User{}, err
	}
	claims, err := s.parseToken(accessToken, accessTokenType)
	if err != nil {
		return model.User{}, user.ErrInvalidSession
	}
	return s.loadSessionUser(ctx, claims)
}

func (s *Service) loadSessionUser(ctx context.Context, claims *tokenClaims) (model.User, error) {
	state, err := s.loadSession(ctx, claims)
	if err != nil {
		return model.User{}, err
	}
	stored, ok := s.users[normalizeUsername(state.Username)]
	if !ok {
		_ = s.sessions.Delete(ctx, claims.SessionID)
		return model.User{}, user.ErrInvalidSession
	}
	return stored.user, nil
}

func (s *Service) loadSession(ctx context.Context, claims *tokenClaims) (model.SessionCache, error) {
	state, err := s.sessions.Get(ctx, claims.SessionID)
	if err != nil {
		return model.SessionCache{}, err
	}
	if state.Username != claims.Subject {
		return model.SessionCache{}, user.ErrInvalidSession
	}
	return state, nil
}

func (s *Service) Logout(ctx context.Context, refreshToken string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	claims, err := s.parseToken(refreshToken, refreshTokenType)
	if err != nil {
		return user.ErrInvalidSession
	}
	state, err := s.loadSession(ctx, claims)
	if err != nil || state.RefreshTokenID != claims.ID {
		return user.ErrInvalidSession
	}
	revoked, err := s.sessions.Revoke(ctx, claims.SessionID, state)
	if err != nil {
		return fmt.Errorf("revoke session: %w", err)
	}
	if !revoked {
		return user.ErrInvalidSession
	}
	return nil
}

func normalizeUsername(username string) string {
	return strings.ToLower(strings.TrimSpace(username))
}

func (s *Service) issueTokenPair(username, sessionID string) (user.TokenPair, string, error) {
	access, err := s.issueAccessToken(username, sessionID)
	if err != nil {
		return user.TokenPair{}, "", err
	}
	now := s.currentTime()
	refreshExpiresAt := now.Add(refreshTokenTTL)
	refreshTokenID, err := newTokenID()
	if err != nil {
		return user.TokenPair{}, "", err
	}
	refresh, err := s.signToken(username, sessionID, refreshTokenType, refreshTokenID, now, refreshExpiresAt)
	if err != nil {
		return user.TokenPair{}, "", err
	}
	return user.TokenPair{
		AccessToken:           access.Token,
		RefreshToken:          refresh,
		AccessTokenExpiresAt:  access.ExpiresAt,
		RefreshTokenExpiresAt: refreshExpiresAt,
	}, refreshTokenID, nil
}

func (s *Service) issueAccessToken(username, sessionID string) (user.AccessToken, error) {
	now := s.currentTime()
	expiresAt := now.Add(accessTokenTTL)
	tokenID, err := newTokenID()
	if err != nil {
		return user.AccessToken{}, err
	}
	token, err := s.signToken(username, sessionID, accessTokenType, tokenID, now, expiresAt)
	return user.AccessToken{Token: token, ExpiresAt: expiresAt}, err
}

func (s *Service) signToken(username, sessionID, tokenType, tokenID string, issuedAt, expiresAt time.Time) (string, error) {
	claims := tokenClaims{
		TokenType: tokenType,
		SessionID: sessionID,
		Issuer:    jwtIssuer,
		Subject:   username,
		Audience:  jwt.ClaimStrings{jwtAudience},
		ExpiresAt: jwt.NewNumericDate(expiresAt),
		IssuedAt:  jwt.NewNumericDate(issuedAt),
		NotBefore: jwt.NewNumericDate(issuedAt),
		ID:        tokenID,
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(s.jwtSecret)
}

func (s *Service) parseToken(rawToken, expectedType string) (*tokenClaims, error) {
	if rawToken == "" {
		return nil, user.ErrInvalidSession
	}
	claims := &tokenClaims{}
	token, err := jwt.ParseWithClaims(rawToken, claims, func(*jwt.Token) (any, error) {
		return s.jwtSecret, nil
	},
		jwt.WithAudience(jwtAudience),
		jwt.WithExpirationRequired(),
		jwt.WithIssuedAt(),
		jwt.WithIssuer(jwtIssuer),
		jwt.WithTimeFunc(s.currentTime),
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
	)
	if err != nil || !token.Valid || claims.TokenType != expectedType || claims.SessionID == "" || claims.Subject == "" {
		return nil, user.ErrInvalidSession
	}
	return claims, nil
}

func newTokenID() (string, error) {
	random := make([]byte, 32)
	if _, err := rand.Read(random); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(random), nil
}
