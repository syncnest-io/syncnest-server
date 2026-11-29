package dao

import (
	"gorm.io/gorm"

	"github.com/syncnest-io/syncnest-server/internal/module/drive"
	"github.com/syncnest-io/syncnest-server/internal/module/drive/model"
	"github.com/syncnest-io/syncnest-server/pkg/db"
)

type UploadPartDao struct {
	*db.BaseDAO[model.UploadPart, model.UploadPartFilter]
}

func newUploadPartDao(dbConn *gorm.DB) drive.UploadPartDAO {
	return &UploadPartDao{
		BaseDAO: db.NewBaseDAO[model.UploadPart, model.UploadPartFilter](dbConn),
	}
}
