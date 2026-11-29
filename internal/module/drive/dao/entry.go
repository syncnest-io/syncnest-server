package dao

import (
	"gorm.io/gorm"

	"github.com/syncnest-io/syncnest-server/internal/module/drive"
	"github.com/syncnest-io/syncnest-server/internal/module/drive/model"
	"github.com/syncnest-io/syncnest-server/pkg/db"
)

type EntryDao struct {
	*db.BaseDAO[model.Entry, model.EntryFilter]
}

func newEntryDao(dbConn *gorm.DB) drive.EntryDAO {
	return &EntryDao{
		BaseDAO: db.NewBaseDAO[model.Entry, model.EntryFilter](dbConn),
	}
}
