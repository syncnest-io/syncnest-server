package dao

import (
	"gorm.io/gorm"

	"github.com/syncnest-io/syncnest-server/internal/module/drive"
	"github.com/syncnest-io/syncnest-server/internal/module/drive/model"
	"github.com/syncnest-io/syncnest-server/pkg/db"
)

type FolderDao struct {
	*db.BaseDAO[model.Folder, model.FolderFilter]
}

func newFolderDao(dbConn *gorm.DB) drive.FolderDAO {
	return &FolderDao{
		BaseDAO: db.NewBaseDAO[model.Folder, model.FolderFilter](dbConn),
	}
}
