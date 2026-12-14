package storage

import "errors"

var (
	// ErrPartialOffset reports a resume offset past the stored buffer size.
	ErrPartialOffset = errors.New("upload offset exceeds stored bytes")
	// ErrPartialNotFound reports a missing resumable upload buffer.
	ErrPartialNotFound = errors.New("upload buffer not found")
)
