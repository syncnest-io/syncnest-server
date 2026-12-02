//go:generate mockgen -source $GOFILE -destination ./storage_mock.go -package $GOPACKAGE
package storage

import (
	"context"
	"io"
)

type StoredObject struct {
	Key      string
	ETag     string
	Checksum string
	Size     uint64
	Created  bool
}

type ObjectStorage interface {
	Put(ctx context.Context, content io.Reader) (StoredObject, error)
	Delete(ctx context.Context, key string) error
}
