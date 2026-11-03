package dao

import (
	"github.com/samber/do/v2"
)

// Init 注册Dao
func Init(i do.Injector) {
	do.Provide(i, NewBlobDao)
	do.Provide(i, NewEntryDao)
	do.Provide(i, NewUploadSessionDao)
	do.Provide(i, NewUploadPartDao)
}
