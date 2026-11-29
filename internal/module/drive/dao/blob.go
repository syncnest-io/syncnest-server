package dao

import (
	"gorm.io/gorm"

	"github.com/syncnest-io/syncnest-server/internal/module/drive"
	"github.com/syncnest-io/syncnest-server/internal/module/drive/model"
	"github.com/syncnest-io/syncnest-server/pkg/db"
)

type BlobDao struct {
	*db.BaseDAO[model.Blob, model.BlobFilter]
}

func newBlobDao(dbConn *gorm.DB) drive.BlobDAO {
	return &BlobDao{
		BaseDAO: db.NewBaseDAO[model.Blob, model.BlobFilter](dbConn),
	}
}
