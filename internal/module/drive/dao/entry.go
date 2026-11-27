package dao

import (
	"github.com/samber/do/v2"
	"gorm.io/gorm"

	"github.com/syncnest-io/syncnest-server/internal/module/drive"
	"github.com/syncnest-io/syncnest-server/internal/module/drive/model"
	"github.com/syncnest-io/syncnest-server/pkg/db"
)

type EntryDao struct {
	*db.BaseDAO[model.Entry, model.EntryFilter]
}

func NewEntryDao(i do.Injector) (drive.EntryDAO, error) {
	dbConn := do.MustInvoke[*gorm.DB](i)
	return &EntryDao{
		BaseDAO: db.NewBaseDAO[model.Entry, model.EntryFilter](dbConn),
	}, nil
}
