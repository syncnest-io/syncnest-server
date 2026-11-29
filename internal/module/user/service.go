//go:generate mockgen -source $GOFILE -destination ./service_mock.go -package $GOPACKAGE
package user

import (
	"context"
	"errors"
	"time"

	"github.com/syncnest-io/syncnest-server/internal/module/user/model"
)

var (
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrInvalidSession     = errors.New("invalid session")
)

type TokenPair struct {
	AccessToken           string
	RefreshToken          string
	AccessTokenExpiresAt  time.Time
	RefreshTokenExpiresAt time.Time
}

type AccessToken struct {
	Token     string
	ExpiresAt time.Time
}

type Service interface {
	Login(ctx context.Context, username, password string) (model.User, TokenPair, error)
	Refresh(ctx context.Context, refreshToken string) (TokenPair, error)
	Current(ctx context.Context, accessToken string) (model.User, error)
	Logout(ctx context.Context, refreshToken string) error
}
