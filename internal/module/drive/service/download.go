package service

import (
	"context"
	"fmt"
	"io"
	"path"
	"strings"

	"github.com/syncnest-io/syncnest-server/internal/module/drive"
	"github.com/syncnest-io/syncnest-server/internal/module/drive/model"
	"github.com/syncnest-io/syncnest-server/pkg/db"
	"github.com/syncnest-io/syncnest-server/pkg/storage"
)

func (s *Service) DownloadFile(ctx context.Context, ownerID, folderID int64, relativePath string) (model.Entry, io.ReadCloser, error) {
	if ownerID <= 0 || folderID <= 0 {
		return model.Entry{}, nil, fmt.Errorf("%w: owner and folder are required", drive.ErrInvalidFolder)
	}
	if _, err := s.validateFolder(ctx, ownerID, folderID, drive.ErrFolderNotFound); err != nil {
		return model.Entry{}, nil, err
	}

	cleanPath, err := cleanDownloadPath(relativePath)
	if err != nil {
		return model.Entry{}, nil, err
	}
	parentPath, name := path.Split(cleanPath)
	parentID, err := s.resolveDirectoryPath(ctx, ownerID, folderID, strings.TrimSuffix(parentPath, "/"))
	if err != nil {
		return model.Entry{}, nil, err
	}
	entry, err := s.entries.FindOne(ctx, &model.EntryFilter{
		OwnerID:  db.Eq(ownerID),
		FolderID: db.Eq(folderID),
		ParentID: db.Eq(parentID),
		Name:     db.Eq(name),
	})
	if db.IsRecordNotFound(err) {
		return model.Entry{}, nil, drive.ErrDirectoryNotFound
	}
	if err != nil {
		return model.Entry{}, nil, fmt.Errorf("find download entry: %w", err)
	}
	if entry.Kind != model.EntryKindFile || entry.BlobID == 0 {
		return model.Entry{}, nil, fmt.Errorf("%w: path is not a file", drive.ErrInvalidFolder)
	}
	blob, err := s.blobs.FindOneByID(ctx, entry.BlobID)
	if err != nil {
		return model.Entry{}, nil, fmt.Errorf("find download content: %w", err)
	}
	if blob.State != model.BlobStateReady {
		return model.Entry{}, nil, fmt.Errorf("download content is not ready")
	}
	readerStorage, ok := s.storage.(storage.ObjectReader)
	if !ok {
		return model.Entry{}, nil, fmt.Errorf("storage backend does not support downloads")
	}
	content, err := readerStorage.Open(ctx, blob.StorageKey)
	if err != nil {
		return model.Entry{}, nil, fmt.Errorf("open download content: %w", err)
	}
	entry.ContentHash = blob.Checksum
	entry.Size = blob.Size
	return *entry, content, nil
}

func cleanDownloadPath(relativePath string) (string, error) {
	relativePath = strings.TrimSpace(relativePath)
	cleanPath := path.Clean(relativePath)
	if relativePath == "" || cleanPath == "." || path.IsAbs(cleanPath) || cleanPath == ".." || strings.HasPrefix(cleanPath, "../") || strings.ContainsRune(cleanPath, '\\') {
		return "", fmt.Errorf("%w: invalid relative path", drive.ErrInvalidFolder)
	}
	return cleanPath, nil
}
