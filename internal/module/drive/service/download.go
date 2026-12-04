package service

import (
	"context"
	"fmt"
	"path"
	"strings"

	"github.com/syncnest-io/syncnest-server/internal/module/drive"
	"github.com/syncnest-io/syncnest-server/internal/module/drive/model"
	"github.com/syncnest-io/syncnest-server/pkg/db"
	"github.com/syncnest-io/syncnest-server/pkg/storage"
)

func (s *Service) ResolveDownload(ctx context.Context, ownerID, folderID int64, relativePath string) (model.Entry, error) {
	if ownerID <= 0 || folderID <= 0 {
		return model.Entry{}, fmt.Errorf("%w: owner and folder are required", drive.ErrInvalidFolder)
	}
	if _, err := s.validateFolder(ctx, ownerID, folderID, drive.ErrFolderNotFound); err != nil {
		return model.Entry{}, err
	}

	cleanPath, err := cleanDownloadPath(relativePath)
	if err != nil {
		return model.Entry{}, err
	}
	parentPath, name := path.Split(cleanPath)
	parentID, err := s.resolveDirectoryPath(ctx, ownerID, folderID, strings.TrimSuffix(parentPath, "/"))
	if err != nil {
		return model.Entry{}, err
	}
	entry, err := s.entries.FindOne(ctx, &model.EntryFilter{
		OwnerID:  db.Eq(ownerID),
		FolderID: db.Eq(folderID),
		ParentID: db.Eq(parentID),
		Name:     db.Eq(name),
	})
	if db.IsRecordNotFound(err) {
		return model.Entry{}, drive.ErrDirectoryNotFound
	}
	if err != nil {
		return model.Entry{}, fmt.Errorf("find download entry: %w", err)
	}
	return s.hydrateDownloadEntry(ctx, entry)
}

func (s *Service) OpenDownload(ctx context.Context, ownerID, entryID int64, revision uint64) (model.Entry, drive.ReadSeekCloser, error) {
	if ownerID <= 0 || entryID <= 0 || revision == 0 {
		return model.Entry{}, nil, fmt.Errorf("%w: owner, entry, and revision are required", drive.ErrInvalidFolder)
	}
	entry, err := s.entries.FindOne(ctx, &model.EntryFilter{
		ID: db.Eq(entryID), OwnerID: db.Eq(ownerID), Revision: db.Eq(revision),
	})
	if db.IsRecordNotFound(err) {
		return model.Entry{}, nil, drive.ErrDirectoryNotFound
	}
	if err != nil {
		return model.Entry{}, nil, fmt.Errorf("find download entry: %w", err)
	}
	hydrated, err := s.hydrateDownloadEntry(ctx, entry)
	if err != nil {
		return model.Entry{}, nil, err
	}
	blob, err := s.blobs.FindOneByID(ctx, hydrated.BlobID)
	if err != nil {
		return model.Entry{}, nil, fmt.Errorf("find download content: %w", err)
	}
	readerStorage, ok := s.storage.(storage.ObjectReader)
	if !ok {
		return model.Entry{}, nil, fmt.Errorf("storage backend does not support downloads")
	}
	content, err := readerStorage.Open(ctx, blob.StorageKey)
	if err != nil {
		return model.Entry{}, nil, fmt.Errorf("open download content: %w", err)
	}
	return hydrated, content, nil
}

func (s *Service) hydrateDownloadEntry(ctx context.Context, entry *model.Entry) (model.Entry, error) {
	if entry.Kind != model.EntryKindFile || entry.BlobID == 0 {
		return model.Entry{}, fmt.Errorf("%w: path is not a file", drive.ErrInvalidFolder)
	}
	blob, err := s.blobs.FindOneByID(ctx, entry.BlobID)
	if err != nil {
		return model.Entry{}, fmt.Errorf("find download content: %w", err)
	}
	if blob.State != model.BlobStateReady {
		return model.Entry{}, fmt.Errorf("download content is not ready")
	}
	entry.ContentHash = blob.Checksum
	entry.Size = blob.Size
	return *entry, nil
}

func cleanDownloadPath(relativePath string) (string, error) {
	relativePath = strings.TrimSpace(relativePath)
	cleanPath := path.Clean(relativePath)
	if relativePath == "" || cleanPath == "." || path.IsAbs(cleanPath) || cleanPath == ".." || strings.HasPrefix(cleanPath, "../") || strings.ContainsRune(cleanPath, '\\') {
		return "", fmt.Errorf("%w: invalid relative path", drive.ErrInvalidFolder)
	}
	return cleanPath, nil
}
