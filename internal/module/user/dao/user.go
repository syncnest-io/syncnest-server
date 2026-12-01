package dao

import (
	"github.com/samber/do/v2"
	"gorm.io/gorm"

	"github.com/syncnest-io/syncnest-server/internal/module/user"
	"github.com/syncnest-io/syncnest-server/internal/module/user/model"
	"github.com/syncnest-io/syncnest-server/pkg/db"
)

type UserDao struct {
	*db.BaseDAO[model.User, model.UserFilter]
}

func NewUserDao(i do.Injector) (user.UserDAO, error) {
	dbConn := do.MustInvoke[*gorm.DB](i)
	return &UserDao{
		BaseDAO: db.NewBaseDAO[model.User, model.UserFilter](dbConn),
	}, nil
}
