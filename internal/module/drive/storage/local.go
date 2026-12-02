package storage

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/syncnest-io/syncnest-server/internal/module/drive"
)

type Local struct {
	root string
}

func NewLocal(root string) (*Local, error) {
	absoluteRoot, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("resolve storage path: %w", err)
	}
	if err := os.MkdirAll(absoluteRoot, 0o700); err != nil {
		return nil, fmt.Errorf("create storage path: %w", err)
	}
	return &Local{root: absoluteRoot}, nil
}

func (s *Local) Put(ctx context.Context, content io.Reader) (drive.StoredObject, error) {
	temporary, err := os.CreateTemp(s.root, ".upload-*")
	if err != nil {
		return drive.StoredObject{}, fmt.Errorf("create temporary object: %w", err)
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)

	hash := sha256.New()
	size, copyErr := copyWithContext(ctx, io.MultiWriter(temporary, hash), content)
	closeErr := temporary.Close()
	if copyErr != nil {
		return drive.StoredObject{}, fmt.Errorf("write temporary object: %w", copyErr)
	}
	if closeErr != nil {
		return drive.StoredObject{}, fmt.Errorf("close temporary object: %w", closeErr)
	}

	checksum := hex.EncodeToString(hash.Sum(nil))
	key := filepath.Join(checksum[:2], checksum)
	objectPath := filepath.Join(s.root, key)
	if err := os.MkdirAll(filepath.Dir(objectPath), 0o700); err != nil {
		return drive.StoredObject{}, fmt.Errorf("create object directory: %w", err)
	}
	created := true
	if err := os.Link(temporaryPath, objectPath); err != nil {
		if !errors.Is(err, os.ErrExist) {
			return drive.StoredObject{}, fmt.Errorf("commit object: %w", err)
		}
		created = false
	}
	return drive.StoredObject{
		Key:      filepath.ToSlash(key),
		ETag:     checksum,
		Checksum: checksum,
		Size:     uint64(size),
		Created:  created,
	}, nil
}

func (s *Local) Delete(ctx context.Context, key string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	objectPath, err := s.objectPath(key)
	if err != nil {
		return err
	}
	if err := os.Remove(objectPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("delete object: %w", err)
	}
	return nil
}

func (s *Local) objectPath(key string) (string, error) {
	cleanKey := filepath.Clean(filepath.FromSlash(key))
	if cleanKey == "." || filepath.IsAbs(cleanKey) || cleanKey == ".." {
		return "", errors.New("invalid object key")
	}
	objectPath := filepath.Join(s.root, cleanKey)
	relative, err := filepath.Rel(s.root, objectPath)
	if err != nil || relative == ".." || len(relative) >= 3 && relative[:3] == ".."+string(filepath.Separator) {
		return "", errors.New("invalid object key")
	}
	return objectPath, nil
}

func copyWithContext(ctx context.Context, destination io.Writer, source io.Reader) (int64, error) {
	buffer := make([]byte, 128*1024)
	var written int64
	for {
		if err := ctx.Err(); err != nil {
			return written, err
		}
		read, readErr := source.Read(buffer)
		if read > 0 {
			count, writeErr := destination.Write(buffer[:read])
			written += int64(count)
			if writeErr != nil {
				return written, writeErr
			}
			if count != read {
				return written, io.ErrShortWrite
			}
		}
		if readErr != nil {
			if errors.Is(readErr, io.EOF) {
				return written, nil
			}
			return written, readErr
		}
	}
}
