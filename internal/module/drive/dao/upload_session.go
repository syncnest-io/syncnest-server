package dao

import (
	"github.com/samber/do/v2"
	"gorm.io/gorm"

	"github.com/syncnest-io/syncnest-server/internal/module/drive"
	"github.com/syncnest-io/syncnest-server/internal/module/drive/model"
	"github.com/syncnest-io/syncnest-server/pkg/db"
)

type UploadSessionDao struct {
	*db.BaseDAO[model.UploadSession, model.UploadSessionFilter]
}

func NewUploadSessionDao(i do.Injector) (drive.UploadSessionDAO, error) {
	dbConn := do.MustInvoke[*gorm.DB](i)
	return &UploadSessionDao{
		BaseDAO: db.NewBaseDAO[model.UploadSession, model.UploadSessionFilter](dbConn),
	}, nil
}
