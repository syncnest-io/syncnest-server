package dao

import "github.com/samber/do/v2"

func Init(i do.Injector) {
	do.Provide(i, NewUserDao)
	do.Provide(i, NewSessionDao)
}
