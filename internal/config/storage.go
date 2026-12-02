package config

import (
	"github.com/samber/do/v2"

	"github.com/syncnest-io/syncnest-server/pkg/storage"
)

func NewObjectStorage(i do.Injector) (storage.ObjectStorage, error) {
	cfg := do.MustInvoke[Config](i)
	return storage.NewLocal(cfg.Storage.Path)
}
