//go:generate mockgen -source $GOFILE -destination ./service_mock.go -package $GOPACKAGE
package user

import (
	"context"
	"errors"

	"github.com/syncnest-io/syncnest-server/internal/module/user/model"
)

var (
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrInvalidSession     = errors.New("invalid session")
	ErrInvalidUser        = errors.New("invalid user")
)

type Service interface {
	Create(ctx context.Context, params model.CreateUserParams) (model.User, error)
	List(ctx context.Context) ([]model.User, error)
	Login(ctx context.Context, username, password string) (model.User, model.TokenPair, error)
	Refresh(ctx context.Context, refreshToken string) (model.TokenPair, error)
	Current(ctx context.Context, accessToken string) (model.User, error)
	Logout(ctx context.Context, refreshToken string) error
}
