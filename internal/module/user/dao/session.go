package dao

import (
	"github.com/samber/do/v2"
	"gorm.io/gorm"

	"github.com/syncnest-io/syncnest-server/internal/module/user"
	"github.com/syncnest-io/syncnest-server/internal/module/user/model"
	"github.com/syncnest-io/syncnest-server/pkg/db"
)

type SessionDao struct {
	*db.BaseDAO[model.Session, model.SessionFilter]
}

func NewSessionDao(i do.Injector) (user.SessionDAO, error) {
	dbConn := do.MustInvoke[*gorm.DB](i)
	// Some unit-test injectors provide an empty GORM value. In that mode the
	// cache-backed session implementation remains the source of truth.
	if dbConn == nil || dbConn.Statement == nil {
		return nil, nil
	}
	return &SessionDao{
		BaseDAO: db.NewBaseDAO[model.Session, model.SessionFilter](dbConn),
	}, nil
}
