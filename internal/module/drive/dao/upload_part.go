package dao

import (
	"github.com/samber/do/v2"
	"gorm.io/gorm"

	"github.com/syncnest-io/syncnest-server/internal/module/drive"
	"github.com/syncnest-io/syncnest-server/internal/module/drive/model"
	"github.com/syncnest-io/syncnest-server/pkg/db"
)

type UploadPartDao struct {
	*db.BaseDAO[model.UploadPart, model.UploadPartFilter]
}

func NewUploadPartDao(i do.Injector) (drive.UploadPartDAO, error) {
	dbConn := do.MustInvoke[*gorm.DB](i)
	return &UploadPartDao{
		BaseDAO: db.NewBaseDAO[model.UploadPart, model.UploadPartFilter](dbConn),
	}, nil
}
