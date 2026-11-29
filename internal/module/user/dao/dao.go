package dao

import (
	"github.com/samber/do/v2"
	"gorm.io/gorm"
)

func Init(i do.Injector) {
	dbConn := do.MustInvoke[*gorm.DB](i)
	do.ProvideValue(i, newUserDao(dbConn))
	do.ProvideValue(i, newSessionDao(dbConn))
}
