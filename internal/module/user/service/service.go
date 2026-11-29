package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/redis/go-redis/v9"
	"github.com/samber/do/v2"
	"golang.org/x/crypto/bcrypt"

	"github.com/syncnest-io/syncnest-server/internal/config"
	"github.com/syncnest-io/syncnest-server/internal/module/user"
	userdao "github.com/syncnest-io/syncnest-server/internal/module/user/dao"
	"github.com/syncnest-io/syncnest-server/internal/module/user/model"
	"github.com/syncnest-io/syncnest-server/pkg/db"
)

const (
	sessionKeyPrefix = "syncnest:user:session:"
	jwtIssuer        = "syncnest"
	jwtAudience      = "syncnest-admin"
	accessTokenType  = "access"
	refreshTokenType = "refresh"
	accessTokenTTL   = 15 * time.Minute
	refreshTokenTTL  = 7 * 24 * time.Hour
	rotateSessionLua = `
local current = redis.call("GET", KEYS[1])
if not current then return 0 end
if current ~= ARGV[1] then return -1 end
redis.call("SET", KEYS[1], ARGV[2], "PX", ARGV[3])
return 1`
	revokeSessionLua = `
local current = redis.call("GET", KEYS[1])
if not current or current ~= ARGV[1] then return 0 end
return redis.call("DEL", KEYS[1])`
)

type SeedUser struct {
	ID          int64
	Username    string
	DisplayName string
	Role        string
}

type Service struct {
	redis       redis.Cmdable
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

type sessionState struct {
	Username       string `json:"username"`
	RefreshTokenID string `json:"refresh_token_id"`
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
	redisClient, err := do.Invoke[*config.RedisClient](i)
	if err != nil {
		return nil, err
	}
	return NewWithDependencies(
		redisClient.Client,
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

func NewWithDependencies(redisClient redis.Cmdable, seed SeedUser, password, jwtSecret string) (*Service, error) {
	initialUser := model.User{
		Model:       db.Model{ID: seed.ID},
		Username:    seed.Username,
		DisplayName: seed.DisplayName,
		Role:        model.Role(seed.Role),
	}
	username := normalizeUsername(initialUser.Username)
	if redisClient == nil {
		return nil, errors.New("redis client is required")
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
		redis: redisClient,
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
	state, err := json.Marshal(sessionState{Username: stored.user.Username, RefreshTokenID: refreshTokenID})
	if err != nil {
		return model.User{}, user.TokenPair{}, fmt.Errorf("encode session: %w", err)
	}
	if err := s.redis.Set(ctx, sessionKey(sessionID), state, refreshTokenTTL).Err(); err != nil {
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
	currentState, state, err := s.loadSessionState(ctx, claims)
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
	nextState, err := json.Marshal(sessionState{Username: state.Username, RefreshTokenID: refreshTokenID})
	if err != nil {
		return user.TokenPair{}, fmt.Errorf("encode session: %w", err)
	}
	result, err := s.redis.Eval(ctx, rotateSessionLua, []string{sessionKey(claims.SessionID)}, currentState, nextState, refreshTokenTTL.Milliseconds()).Int()
	if err != nil {
		return user.TokenPair{}, fmt.Errorf("rotate session: %w", err)
	}
	if result != 1 {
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
	_, state, err := s.loadSessionState(ctx, claims)
	if err != nil {
		return model.User{}, err
	}
	stored, ok := s.users[normalizeUsername(state.Username)]
	if !ok {
		_ = s.redis.Del(ctx, sessionKey(claims.SessionID)).Err()
		return model.User{}, user.ErrInvalidSession
	}
	return stored.user, nil
}

func (s *Service) loadSessionState(ctx context.Context, claims *tokenClaims) (string, sessionState, error) {
	rawState, err := s.redis.Get(ctx, sessionKey(claims.SessionID)).Result()
	if errors.Is(err, redis.Nil) {
		return "", sessionState{}, user.ErrInvalidSession
	}
	if err != nil {
		return "", sessionState{}, fmt.Errorf("load session: %w", err)
	}
	var state sessionState
	if err := json.Unmarshal([]byte(rawState), &state); err != nil {
		return "", sessionState{}, fmt.Errorf("decode session: %w", err)
	}
	if state.Username != claims.Subject || state.RefreshTokenID == "" {
		return "", sessionState{}, user.ErrInvalidSession
	}
	return rawState, state, nil
}

func (s *Service) Logout(ctx context.Context, refreshToken string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	claims, err := s.parseToken(refreshToken, refreshTokenType)
	if err != nil {
		return user.ErrInvalidSession
	}
	currentState, state, err := s.loadSessionState(ctx, claims)
	if err != nil || state.RefreshTokenID != claims.ID {
		return user.ErrInvalidSession
	}
	if _, err := s.redis.Eval(ctx, revokeSessionLua, []string{sessionKey(claims.SessionID)}, currentState).Int(); err != nil {
		return fmt.Errorf("revoke session: %w", err)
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
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    jwtIssuer,
			Subject:   username,
			Audience:  jwt.ClaimStrings{jwtAudience},
			ExpiresAt: jwt.NewNumericDate(expiresAt),
			IssuedAt:  jwt.NewNumericDate(issuedAt),
			NotBefore: jwt.NewNumericDate(issuedAt),
			ID:        tokenID,
		},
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

func sessionKey(sessionID string) string {
	hash := sha256.Sum256([]byte(sessionID))
	return sessionKeyPrefix + hex.EncodeToString(hash[:])
}
