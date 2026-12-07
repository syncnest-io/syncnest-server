package service

import (
	"context"
	"fmt"
	"path"
	"strings"

	"github.com/syncnest-io/syncnest-server/internal/module/drive"
	"github.com/syncnest-io/syncnest-server/internal/module/drive/model"
	"github.com/syncnest-io/syncnest-server/pkg/db"
)

func (s *Service) ListDirectory(ctx context.Context, ownerID, folderID int64, relativePath string) ([]model.Entry, error) {
	if ownerID <= 0 || folderID <= 0 {
		return nil, fmt.Errorf("%w: owner and folder are required", drive.ErrInvalidFolder)
	}
	if _, err := s.validateFolder(ctx, ownerID, folderID, drive.ErrFolderNotFound); err != nil {
		return nil, err
	}

	parentID, err := s.resolveDirectoryPath(ctx, ownerID, folderID, relativePath)
	if err != nil {
		return nil, err
	}
	entries, err := s.entries.Find(ctx, &model.EntryFilter{
		OwnerID:  db.Eq(ownerID),
		FolderID: db.Eq(folderID),
		ParentID: db.Eq(parentID),
	})
	if err != nil {
		return nil, fmt.Errorf("list directory entries: %w", err)
	}
	blobIDs := make([]int64, 0, len(entries))
	for _, entry := range entries {
		if entry.Kind == model.EntryKindFile {
			blobIDs = append(blobIDs, entry.BlobID)
		}
	}
	blobsByID := make(map[int64]*model.Blob, len(blobIDs))
	if len(blobIDs) > 0 {
		blobs, err := s.blobs.Find(ctx, nil, db.WithWhere("id IN ?", blobIDs))
		if err != nil {
			return nil, fmt.Errorf("find directory content: %w", err)
		}
		for _, blob := range blobs {
			blobsByID[blob.ID] = blob
		}
	}

	result := make([]model.Entry, 0, len(entries))
	for _, entry := range entries {
		if entry.Kind == model.EntryKindFile {
			blob, ok := blobsByID[entry.BlobID]
			if !ok {
				return nil, fmt.Errorf("find entry content: blob %d not found", entry.BlobID)
			}
			entry.ContentHash = blob.Checksum
		}
		result = append(result, *entry)
	}
	return result, nil
}

func (s *Service) resolveDirectoryPath(ctx context.Context, ownerID, folderID int64, relativePath string) (int64, error) {
	relativePath = strings.TrimSpace(relativePath)
	if relativePath == "" || relativePath == "." {
		return 0, nil
	}
	cleanPath := path.Clean(relativePath)
	if path.IsAbs(cleanPath) || cleanPath == ".." || strings.HasPrefix(cleanPath, "../") || strings.ContainsRune(cleanPath, '\\') {
		return 0, fmt.Errorf("%w: invalid relative path", drive.ErrInvalidFolder)
	}

	parentID := int64(0)
	for _, name := range strings.Split(cleanPath, "/") {
		entry, err := s.entries.FindOne(ctx, &model.EntryFilter{
			OwnerID:  db.Eq(ownerID),
			FolderID: db.Eq(folderID),
			ParentID: db.Eq(parentID),
			Name:     db.Eq(name),
		})
		if db.IsRecordNotFound(err) {
			return 0, drive.ErrDirectoryNotFound
		}
		if err != nil {
			return 0, fmt.Errorf("find directory entry: %w", err)
		}
		if entry.Kind != model.EntryKindDirectory {
			return 0, drive.ErrDirectoryNotFound
		}
		parentID = entry.ID
	}
	return parentID, nil
}
