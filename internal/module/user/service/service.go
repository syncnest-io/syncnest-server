package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/samber/do/v2"
	"golang.org/x/crypto/bcrypt"

	"github.com/syncnest-io/syncnest-server/internal/config"
	"github.com/syncnest-io/syncnest-server/internal/module/user"
	userdao "github.com/syncnest-io/syncnest-server/internal/module/user/dao"
	"github.com/syncnest-io/syncnest-server/internal/module/user/model"
	"github.com/syncnest-io/syncnest-server/pkg/db"
)

const sessionKeyPrefix = "syncnest:user:session:"

type SeedUser struct {
	ID          int64
	Username    string
	DisplayName string
	Role        string
}

type Service struct {
	redis       redis.Cmdable
	users       map[string]storedUser
	sessionTTL  time.Duration
	currentTime func() time.Time
}

var _ user.Service = (*Service)(nil)

type storedUser struct {
	user         model.User
	passwordHash []byte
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
		cfg.Auth.SessionTimeout,
	)
}

func NewWithDependencies(redisClient redis.Cmdable, seed SeedUser, password string, sessionTTL time.Duration) (*Service, error) {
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
	if username == "" || password == "" || sessionTTL <= 0 {
		return nil, errors.New("username, password, and positive session TTL are required")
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
		sessionTTL:  sessionTTL,
		currentTime: time.Now,
	}, nil
}

func (s *Service) Login(ctx context.Context, username, password string) (model.User, user.Session, error) {
	if err := ctx.Err(); err != nil {
		return model.User{}, user.Session{}, err
	}

	stored, ok := s.users[normalizeUsername(username)]
	if !ok || bcrypt.CompareHashAndPassword(stored.passwordHash, []byte(password)) != nil {
		return model.User{}, user.Session{}, user.ErrInvalidCredentials
	}

	token, err := newSessionToken()
	if err != nil {
		return model.User{}, user.Session{}, err
	}
	expiresAt := s.currentTime().Add(s.sessionTTL)
	if err := s.redis.Set(ctx, sessionKey(token), stored.user.Username, s.sessionTTL).Err(); err != nil {
		return model.User{}, user.Session{}, fmt.Errorf("store session: %w", err)
	}

	return stored.user, user.Session{Token: token, ExpiresAt: expiresAt}, nil
}

func (s *Service) Current(ctx context.Context, token string) (model.User, error) {
	if err := ctx.Err(); err != nil {
		return model.User{}, err
	}
	if token == "" {
		return model.User{}, user.ErrInvalidSession
	}

	username, err := s.redis.Get(ctx, sessionKey(token)).Result()
	if errors.Is(err, redis.Nil) {
		return model.User{}, user.ErrInvalidSession
	}
	if err != nil {
		return model.User{}, fmt.Errorf("load session: %w", err)
	}
	stored, ok := s.users[username]
	if !ok {
		_ = s.redis.Del(ctx, sessionKey(token)).Err()
		return model.User{}, user.ErrInvalidSession
	}
	return stored.user, nil
}

func (s *Service) Logout(ctx context.Context, token string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := s.redis.Del(ctx, sessionKey(token)).Err(); err != nil {
		return fmt.Errorf("delete session: %w", err)
	}
	return nil
}

func normalizeUsername(username string) string {
	return strings.ToLower(strings.TrimSpace(username))
}

func newSessionToken() (string, error) {
	random := make([]byte, 32)
	if _, err := rand.Read(random); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(random), nil
}

func sessionKey(token string) string {
	hash := sha256.Sum256([]byte(token))
	return sessionKeyPrefix + hex.EncodeToString(hash[:])
}
