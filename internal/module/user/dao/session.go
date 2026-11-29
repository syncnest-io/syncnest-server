package dao

import (
	"gorm.io/gorm"

	"github.com/syncnest-io/syncnest-server/internal/module/user"
	"github.com/syncnest-io/syncnest-server/internal/module/user/model"
	"github.com/syncnest-io/syncnest-server/pkg/db"
)

type SessionDao struct {
	*db.BaseDAO[model.Session, model.SessionFilter]
}

func newSessionDao(dbConn *gorm.DB) user.SessionDAO {
	return &SessionDao{
		BaseDAO: db.NewBaseDAO[model.Session, model.SessionFilter](dbConn),
	}
}
