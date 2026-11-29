package dao

import (
	"gorm.io/gorm"

	"github.com/syncnest-io/syncnest-server/internal/module/drive"
	"github.com/syncnest-io/syncnest-server/internal/module/drive/model"
	"github.com/syncnest-io/syncnest-server/pkg/db"
)

type UploadSessionDao struct {
	*db.BaseDAO[model.UploadSession, model.UploadSessionFilter]
}

func newUploadSessionDao(dbConn *gorm.DB) drive.UploadSessionDAO {
	return &UploadSessionDao{
		BaseDAO: db.NewBaseDAO[model.UploadSession, model.UploadSessionFilter](dbConn),
	}
}
