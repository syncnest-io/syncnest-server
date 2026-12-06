package dao

import (
	"github.com/samber/do/v2"
	"gorm.io/gorm"
)

// Init 注册Dao
func Init(i do.Injector) {
	dbConn := do.MustInvoke[*gorm.DB](i)
	do.ProvideValue(i, newBlobDao(dbConn))
	do.ProvideValue(i, newBlobVariantDao(dbConn))
	do.ProvideValue(i, newEntryDao(dbConn))
	do.ProvideValue(i, newEntryChangeDao(dbConn))
	do.ProvideValue(i, newFolderDao(dbConn))
	do.ProvideValue(i, newSummaryDao(dbConn))
	do.ProvideValue(i, newUploadSessionDao(dbConn))
	do.ProvideValue(i, newUploadPartDao(dbConn))
}
