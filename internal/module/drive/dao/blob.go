package dao

import (
	"github.com/samber/do/v2"
	"gorm.io/gorm"

	"github.com/syncnest-io/syncnest-server/internal/module/drive"
	"github.com/syncnest-io/syncnest-server/internal/module/drive/model"
	"github.com/syncnest-io/syncnest-server/pkg/db"
)

type BlobDao struct {
	*db.BaseDAO[model.Blob, model.BlobFilter]
}

func NewBlobDao(i do.Injector) (drive.BlobDAO, error) {
	dbConn := do.MustInvoke[*gorm.DB](i)
	return &BlobDao{
		BaseDAO: db.NewBaseDAO[model.Blob, model.BlobFilter](dbConn),
	}, nil
}
