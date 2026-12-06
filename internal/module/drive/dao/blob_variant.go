package dao

import (
	"github.com/syncnest-io/syncnest-server/internal/module/drive"
	"github.com/syncnest-io/syncnest-server/internal/module/drive/model"
	"github.com/syncnest-io/syncnest-server/pkg/db"
	"gorm.io/gorm"
)

type BlobVariantDao struct {
	*db.BaseDAO[model.BlobVariant, model.BlobVariantFilter]
}

func newBlobVariantDao(dbConn *gorm.DB) drive.BlobVariantDAO {
	return &BlobVariantDao{
		BaseDAO: db.NewBaseDAO[model.BlobVariant, model.BlobVariantFilter](dbConn),
	}
}
