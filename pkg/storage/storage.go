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

// ObjectStorage persists object content together with the transient buffers of
// resumable uploads. Partial buffers are addressed by a caller-owned key and
// survive request cancellation so the next attempt can continue appending.
type ObjectStorage interface {
	Put(ctx context.Context, content io.Reader) (StoredObject, error)
	Delete(ctx context.Context, key string) error
	// PartialSize reports how many bytes of a resumable upload are already
	// durably stored. Missing buffers report zero.
	PartialSize(ctx context.Context, key string) (uint64, error)
	// OpenPartial opens the resumable upload buffer for appending at offset.
	// Bytes beyond offset from an earlier attempt are discarded.
	OpenPartial(ctx context.Context, key string, offset uint64) (PartialWriter, error)
	// CommitPartial hashes the complete buffer, publishes it under its
	// content-addressed key, and consumes the buffer on success.
	CommitPartial(ctx context.Context, key string) (StoredObject, error)
	// DeletePartial discards an upload buffer and is safe to call for keys that
	// no longer exist.
	DeletePartial(ctx context.Context, key string) error
}

type ReadSeekCloser interface {
	io.Reader
	io.Seeker
	io.Closer
}

// ObjectReader is implemented by storage backends that can stream stored objects.
type ObjectReader interface {
	Open(ctx context.Context, key string) (ReadSeekCloser, error)
}

// PartialWriter appends to a resumable upload buffer. Closing it flushes the
// bytes that were written so a later attempt can resume from them.
type PartialWriter interface {
	io.Writer
	io.Closer
}
