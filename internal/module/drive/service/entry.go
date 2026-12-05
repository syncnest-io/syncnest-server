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

func validateEntryName(name, kind string, invalidErr error) error {
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, `/\\`) || strings.ContainsRune(name, 0) {
		return fmt.Errorf("%w: invalid %s name", invalidErr, kind)
	}
	if len([]rune(name)) > 255 {
		return fmt.Errorf("%w: %s name is too long", invalidErr, kind)
	}
	return nil
}

func (s *Service) validateFolder(ctx context.Context, ownerID, folderID int64, invalidErr error) (*model.Folder, error) {
	folder, err := s.folders.FindOne(ctx, &model.FolderFilter{
		ID:      db.Eq(folderID),
		OwnerID: db.Eq(ownerID),
	})
	if db.IsRecordNotFound(err) {
		return nil, fmt.Errorf("%w: folder does not exist", invalidErr)
	}
	if err != nil {
		return nil, fmt.Errorf("find folder: %w", err)
	}
	return folder, nil
}

func (s *Service) validateParent(ctx context.Context, ownerID, folderID, parentID int64, invalidErr error) (*model.Entry, error) {
	if parentID == 0 {
		return nil, nil
	}
	parent, err := s.entries.FindOne(ctx, &model.EntryFilter{
		ID:       db.Eq(parentID),
		OwnerID:  db.Eq(ownerID),
		FolderID: db.Eq(folderID),
	})
	if db.IsRecordNotFound(err) {
		return nil, fmt.Errorf("%w: parent directory does not exist", invalidErr)
	}
	if err != nil {
		return nil, fmt.Errorf("find parent directory: %w", err)
	}
	if parent.Kind != model.EntryKindDirectory {
		return nil, fmt.Errorf("%w: parent is not a directory", invalidErr)
	}
	return parent, nil
}

func (s *Service) ensureEntryAvailable(ctx context.Context, folderID, parentID int64, name string) error {
	_, err := s.entries.FindOne(ctx, &model.EntryFilter{
		FolderID: db.Eq(folderID),
		ParentID: db.Eq(parentID),
		Name:     db.Eq(name),
	})
	if err == nil {
		return drive.ErrEntryExists
	}
	if db.IsRecordNotFound(err) {
		return nil
	}
	return fmt.Errorf("check drive entry: %w", err)
}

func (s *Service) DeleteEntry(
	ctx context.Context,
	ownerID, folderID, entryID int64,
	expectedRevision uint64,
) error {
	if ownerID <= 0 || folderID <= 0 || entryID <= 0 || expectedRevision == 0 {
		return fmt.Errorf("%w: owner, folder, entry, and revision are required", drive.ErrInvalidFolder)
	}
	if _, err := s.validateFolder(ctx, ownerID, folderID, drive.ErrFolderNotFound); err != nil {
		return err
	}
	entry, err := s.entries.FindOne(ctx, &model.EntryFilter{
		ID:       db.Eq(entryID),
		OwnerID:  db.Eq(ownerID),
		FolderID: db.Eq(folderID),
	})
	if db.IsRecordNotFound(err) {
		return drive.ErrEntryNotFound
	}
	if err != nil {
		return fmt.Errorf("find drive entry: %w", err)
	}
	if entry.Revision != expectedRevision {
		return drive.ErrRevisionConflict
	}

	relativePath, err := s.entryRelativePath(ctx, ownerID, folderID, entry)
	if err != nil {
		return err
	}
	deleted, err := s.entries.DeleteTree(ctx, ownerID, folderID, entryID, expectedRevision, relativePath)
	if err != nil {
		return fmt.Errorf("delete drive entry: %w", err)
	}
	if deleted == 0 {
		return drive.ErrRevisionConflict
	}
	return nil
}

func (s *Service) entryRelativePath(ctx context.Context, ownerID, folderID int64, entry *model.Entry) (string, error) {
	parts := []string{entry.Name}
	parentID := entry.ParentID
	seen := map[int64]struct{}{entry.ID: {}}
	for parentID != 0 {
		if _, exists := seen[parentID]; exists {
			return "", fmt.Errorf("%w: directory cycle", drive.ErrInvalidFolder)
		}
		seen[parentID] = struct{}{}
		parent, err := s.entries.FindOne(ctx, &model.EntryFilter{
			ID: db.Eq(parentID), OwnerID: db.Eq(ownerID), FolderID: db.Eq(folderID),
		})
		if db.IsRecordNotFound(err) {
			return "", drive.ErrDirectoryNotFound
		}
		if err != nil {
			return "", fmt.Errorf("find entry parent: %w", err)
		}
		parts = append([]string{parent.Name}, parts...)
		parentID = parent.ParentID
	}
	return path.Join(parts...), nil
}
