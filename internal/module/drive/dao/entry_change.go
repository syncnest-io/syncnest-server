package dao

import (
	"github.com/syncnest-io/syncnest-server/internal/module/drive"
	"github.com/syncnest-io/syncnest-server/internal/module/drive/model"
	"github.com/syncnest-io/syncnest-server/pkg/db"
	"gorm.io/gorm"
)

type EntryChangeDao struct {
	*db.BaseDAO[model.EntryChange, model.EntryChangeFilter]
}

func newEntryChangeDao(dbConn *gorm.DB) drive.EntryChangeDAO {
	return &EntryChangeDao{
		BaseDAO: db.NewBaseDAO[model.EntryChange, model.EntryChangeFilter](dbConn),
	}
}
