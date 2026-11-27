package user

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"
)

var (
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrInvalidSession     = errors.New("invalid session")
)

type User struct {
	ID          string `json:"id"`
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
	Role        string `json:"role"`
}

type Session struct {
	Token     string
	ExpiresAt time.Time
}

type Service interface {
	Login(ctx context.Context, username, password string) (User, Session, error)
	Current(ctx context.Context, token string) (User, error)
	Logout(ctx context.Context, token string) error
}

type MemoryService struct {
	mu          sync.RWMutex
	users       map[string]storedUser
	sessions    map[string]storedSession
	sessionTTL  time.Duration
	currentTime func() time.Time
}

type storedUser struct {
	user         User
	passwordHash []byte
}

type storedSession struct {
	username  string
	expiresAt time.Time
}

func NewMemoryService(initialUser User, password string, sessionTTL time.Duration) (*MemoryService, error) {
	username := normalizeUsername(initialUser.Username)
	if username == "" || password == "" || sessionTTL <= 0 {
		return nil, errors.New("username, password, and positive session TTL are required")
	}

	passwordHash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}
	initialUser.Username = username
	return &MemoryService{
		users: map[string]storedUser{
			username: {user: initialUser, passwordHash: passwordHash},
		},
		sessions:    make(map[string]storedSession),
		sessionTTL:  sessionTTL,
		currentTime: time.Now,
	}, nil
}

func (s *MemoryService) Login(ctx context.Context, username, password string) (User, Session, error) {
	if err := ctx.Err(); err != nil {
		return User{}, Session{}, err
	}

	s.mu.RLock()
	stored, ok := s.users[normalizeUsername(username)]
	s.mu.RUnlock()
	if !ok || bcrypt.CompareHashAndPassword(stored.passwordHash, []byte(password)) != nil {
		return User{}, Session{}, ErrInvalidCredentials
	}

	token, err := newSessionToken()
	if err != nil {
		return User{}, Session{}, err
	}
	expiresAt := s.currentTime().Add(s.sessionTTL)
	s.mu.Lock()
	s.deleteExpiredSessionsLocked()
	s.sessions[token] = storedSession{username: stored.user.Username, expiresAt: expiresAt}
	s.mu.Unlock()

	return stored.user, Session{Token: token, ExpiresAt: expiresAt}, nil
}

func (s *MemoryService) Current(ctx context.Context, token string) (User, error) {
	if err := ctx.Err(); err != nil {
		return User{}, err
	}
	if token == "" {
		return User{}, ErrInvalidSession
	}

	s.mu.RLock()
	session, ok := s.sessions[token]
	stored, userExists := s.users[session.username]
	s.mu.RUnlock()
	if !ok || !userExists || !session.expiresAt.After(s.currentTime()) {
		if ok {
			s.mu.Lock()
			delete(s.sessions, token)
			s.mu.Unlock()
		}
		return User{}, ErrInvalidSession
	}
	return stored.user, nil
}

func (s *MemoryService) Logout(ctx context.Context, token string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	delete(s.sessions, token)
	s.mu.Unlock()
	return nil
}

func (s *MemoryService) deleteExpiredSessionsLocked() {
	now := s.currentTime()
	for token, session := range s.sessions {
		if !session.expiresAt.After(now) {
			delete(s.sessions, token)
		}
	}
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
