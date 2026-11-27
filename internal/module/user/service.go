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

type Session struct {
	Token     string
	ExpiresAt time.Time
}

type Service interface {
	Login(ctx context.Context, username, password string) (model.User, Session, error)
	Current(ctx context.Context, token string) (model.User, error)
	Logout(ctx context.Context, token string) error
}
