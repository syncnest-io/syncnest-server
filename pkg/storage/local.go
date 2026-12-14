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

func (s *Local) Put(ctx context.Context, content io.Reader) (StoredObject, error) {
	temporary, err := os.CreateTemp(s.root, ".upload-*")
	if err != nil {
		return StoredObject{}, fmt.Errorf("create temporary object: %w", err)
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)

	hash := sha256.New()
	size, copyErr := copyWithContext(ctx, io.MultiWriter(temporary, hash), content)
	closeErr := temporary.Close()
	if copyErr != nil {
		return StoredObject{}, fmt.Errorf("write temporary object: %w", copyErr)
	}
	if closeErr != nil {
		return StoredObject{}, fmt.Errorf("close temporary object: %w", closeErr)
	}
	stored, _, err := s.publish(temporaryPath, hex.EncodeToString(hash.Sum(nil)), uint64(size))
	if err != nil {
		return StoredObject{}, err
	}
	return stored, nil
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

func (s *Local) Open(ctx context.Context, key string) (ReadSeekCloser, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	objectPath, err := s.objectPath(key)
	if err != nil {
		return nil, err
	}
	file, err := os.Open(objectPath)
	if err != nil {
		return nil, fmt.Errorf("open object: %w", err)
	}
	return file, nil
}

func (s *Local) PartialSize(ctx context.Context, key string) (uint64, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	partialPath, err := s.partialPath(key)
	if err != nil {
		return 0, err
	}
	info, err := os.Stat(partialPath)
	if errors.Is(err, os.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("stat upload buffer: %w", err)
	}
	return uint64(info.Size()), nil
}

func (s *Local) OpenPartial(ctx context.Context, key string, offset uint64) (PartialWriter, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	partialPath, err := s.partialPath(key)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(partialPath), 0o700); err != nil {
		return nil, fmt.Errorf("create upload buffer directory: %w", err)
	}
	file, err := os.OpenFile(partialPath, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, fmt.Errorf("open upload buffer: %w", err)
	}
	info, err := file.Stat()
	if err != nil {
		_ = file.Close()
		return nil, fmt.Errorf("stat upload buffer: %w", err)
	}
	if int64(offset) > info.Size() {
		_ = file.Close()
		return nil, fmt.Errorf("%w: buffer holds %d bytes, requested offset %d", ErrPartialOffset, info.Size(), offset)
	}
	if int64(offset) < info.Size() {
		if err := file.Truncate(int64(offset)); err != nil {
			_ = file.Close()
			return nil, fmt.Errorf("truncate upload buffer: %w", err)
		}
	}
	if _, err := file.Seek(int64(offset), io.SeekStart); err != nil {
		_ = file.Close()
		return nil, fmt.Errorf("seek upload buffer: %w", err)
	}
	return file, nil
}

func (s *Local) CommitPartial(ctx context.Context, key string) (StoredObject, error) {
	partialPath, err := s.partialPath(key)
	if err != nil {
		return StoredObject{}, err
	}
	file, err := os.Open(partialPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return StoredObject{}, fmt.Errorf("%w: upload buffer %s", ErrPartialNotFound, key)
		}
		return StoredObject{}, fmt.Errorf("open upload buffer: %w", err)
	}
	hash := sha256.New()
	size, copyErr := copyWithContext(ctx, hash, file)
	closeErr := file.Close()
	if copyErr != nil {
		return StoredObject{}, fmt.Errorf("hash upload buffer: %w", copyErr)
	}
	if closeErr != nil {
		return StoredObject{}, fmt.Errorf("close upload buffer: %w", closeErr)
	}
	stored, _, err := s.publish(partialPath, hex.EncodeToString(hash.Sum(nil)), uint64(size))
	if err != nil {
		return StoredObject{}, err
	}
	// The buffer is consumed once its bytes live under the object key.
	if err := os.Remove(partialPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return StoredObject{}, fmt.Errorf("remove committed upload buffer: %w", err)
	}
	return stored, nil
}

func (s *Local) DeletePartial(ctx context.Context, key string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	partialPath, err := s.partialPath(key)
	if err != nil {
		return err
	}
	if err := os.Remove(partialPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("delete upload buffer: %w", err)
	}
	return nil
}

// publish links sourcePath into the content-addressed object tree.
func (s *Local) publish(sourcePath, checksum string, size uint64) (StoredObject, bool, error) {
	key := filepath.Join(checksum[:2], checksum)
	objectPath := filepath.Join(s.root, key)
	if err := os.MkdirAll(filepath.Dir(objectPath), 0o700); err != nil {
		return StoredObject{}, false, fmt.Errorf("create object directory: %w", err)
	}
	created := true
	if err := os.Link(sourcePath, objectPath); err != nil {
		if !errors.Is(err, os.ErrExist) {
			return StoredObject{}, false, fmt.Errorf("commit object: %w", err)
		}
		created = false
	}
	return StoredObject{
		Key:      filepath.ToSlash(key),
		ETag:     checksum,
		Checksum: checksum,
		Size:     size,
		Created:  created,
	}, created, nil
}

func (s *Local) objectPath(key string) (string, error) {
	return s.keyPath(key)
}

func (s *Local) partialPath(key string) (string, error) {
	return s.keyPath(filepath.Join(".partials", key))
}

func (s *Local) keyPath(key string) (string, error) {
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
