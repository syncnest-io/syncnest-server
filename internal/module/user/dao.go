//go:generate mockgen -source $GOFILE -destination ./dao_mock.go -package $GOPACKAGE
package user

import (
	"context"

	"github.com/syncnest-io/syncnest-server/internal/module/user/model"
	"github.com/syncnest-io/syncnest-server/pkg/db"
)

type UserDAO interface {
	Create(ctx context.Context, m *model.User, opts ...db.Option) error
	Update(ctx context.Context, filter *model.UserFilter, update map[string]any) (int64, error)
	UpdateOne(ctx context.Context, m *model.User, update map[string]any) error
	Count(ctx context.Context, filter *model.UserFilter, opts ...db.Option) (int64, error)
	Find(ctx context.Context, filter *model.UserFilter, opts ...db.Option) ([]*model.User, error)
	FindOneByID(ctx context.Context, id int64) (*model.User, error)
	FindOne(ctx context.Context, filter *model.UserFilter, opts ...db.Option) (*model.User, error)
	Delete(ctx context.Context, filter *model.UserFilter) (int64, error)
	DeleteOne(ctx context.Context, m *model.User) error
}

type SessionDAO interface {
	Create(ctx context.Context, m *model.Session, opts ...db.Option) error
	Update(ctx context.Context, filter *model.SessionFilter, update map[string]any) (int64, error)
	UpdateOne(ctx context.Context, m *model.Session, update map[string]any) error
	Count(ctx context.Context, filter *model.SessionFilter, opts ...db.Option) (int64, error)
	Find(ctx context.Context, filter *model.SessionFilter, opts ...db.Option) ([]*model.Session, error)
	FindOneByID(ctx context.Context, id int64) (*model.Session, error)
	FindOne(ctx context.Context, filter *model.SessionFilter, opts ...db.Option) (*model.Session, error)
	Delete(ctx context.Context, filter *model.SessionFilter) (int64, error)
	DeleteOne(ctx context.Context, m *model.Session) error
}
