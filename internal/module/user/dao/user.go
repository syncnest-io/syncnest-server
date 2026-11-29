package dao

import (
	"gorm.io/gorm"

	"github.com/syncnest-io/syncnest-server/internal/module/user"
	"github.com/syncnest-io/syncnest-server/internal/module/user/model"
	"github.com/syncnest-io/syncnest-server/pkg/db"
)

type UserDao struct {
	*db.BaseDAO[model.User, model.UserFilter]
}

func newUserDao(dbConn *gorm.DB) user.UserDAO {
	return &UserDao{
		BaseDAO: db.NewBaseDAO[model.User, model.UserFilter](dbConn),
	}
}
