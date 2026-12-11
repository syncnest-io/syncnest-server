package dao

import (
	"github.com/samber/do/v2"
	"gorm.io/gorm"

	"github.com/syncnest-io/syncnest-server/internal/module/user"
	"github.com/syncnest-io/syncnest-server/internal/module/user/model"
	"github.com/syncnest-io/syncnest-server/pkg/db"
)

type UserPolicyDao struct {
	*db.BaseDAO[model.UserPolicy, model.UserPolicyFilter]
}

func NewUserPolicyDao(i do.Injector) (user.UserPolicyDAO, error) {
	dbConn := do.MustInvoke[*gorm.DB](i)
	return &UserPolicyDao{BaseDAO: db.NewBaseDAO[model.UserPolicy, model.UserPolicyFilter](dbConn)}, nil
}
