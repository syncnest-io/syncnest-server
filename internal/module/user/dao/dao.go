package dao

import (
	"github.com/samber/do/v2"
	"gorm.io/gorm"

	"github.com/syncnest-io/syncnest-server/pkg/cache"
)

func Init(i do.Injector) {
	// Cache
	cacheStore := do.MustInvoke[cache.Cache](i)
	do.ProvideValue(i, newSessionCacheDao(cacheStore))

	// Database
	dbConn := do.MustInvoke[*gorm.DB](i)
	do.ProvideValue(i, newUserDao(dbConn))
	do.ProvideValue(i, newSessionDao(dbConn))
}
