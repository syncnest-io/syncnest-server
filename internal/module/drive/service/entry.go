package service

import (
	"context"
	"fmt"
	"path"
	"strings"
	"time"

	"github.com/syncnest-io/syncnest-server/internal/module/drive"
	"github.com/syncnest-io/syncnest-server/internal/module/drive/model"
	"github.com/syncnest-io/syncnest-server/pkg/db"
)

func validateEntryName(name, kind string, invalidErr error) error {
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, `/\\`) || strings.ContainsRune(name, 0) {
		return fmt.Errorf("%w: invalid %s name", invalidErr, kind)
	}
	if len([]rune(name)) > 255 && !encryptedName.MatchString(name) {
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
	if root, err := s.validateFolder(ctx, ownerID, folderID, drive.ErrFolderNotFound); err != nil {
		return err
	} else if !validMutation(ctx, root, "") {
		return drive.ErrInvalidFolder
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

// MoveEntry renames an entry or moves it below another directory while keeping
// its stable entry identity. Paths of a moved directory's descendants change
// implicitly because they are derived from the parent chain.
func (s *Service) MoveEntry(ctx context.Context, params model.MoveEntryParams) (model.Entry, error) {
	params.Name = strings.TrimSpace(params.Name)
	if params.OwnerID <= 0 || params.FolderID <= 0 || params.EntryID <= 0 || params.ExpectedRevision == 0 {
		return model.Entry{}, fmt.Errorf("%w: owner, folder, entry, and revision are required", drive.ErrInvalidFolder)
	}
	if params.ParentID < 0 {
		return model.Entry{}, fmt.Errorf("%w: invalid parent", drive.ErrInvalidFolder)
	}
	if err := validateEntryName(params.Name, "entry", drive.ErrInvalidFolder); err != nil {
		return model.Entry{}, err
	}
	if root, err := s.validateFolder(ctx, params.OwnerID, params.FolderID, drive.ErrFolderNotFound); err != nil {
		return model.Entry{}, err
	} else if !validMutation(ctx, root, params.Name) {
		return model.Entry{}, drive.ErrInvalidFolder
	}
	if _, err := s.validateParent(ctx, params.OwnerID, params.FolderID, params.ParentID, drive.ErrInvalidFolder); err != nil {
		return model.Entry{}, err
	}

	entry, err := s.entries.FindOne(ctx, &model.EntryFilter{
		ID:       db.Eq(params.EntryID),
		OwnerID:  db.Eq(params.OwnerID),
		FolderID: db.Eq(params.FolderID),
	})
	if db.IsRecordNotFound(err) {
		return model.Entry{}, drive.ErrEntryNotFound
	}
	if err != nil {
		return model.Entry{}, fmt.Errorf("find drive entry: %w", err)
	}
	if entry.Revision != params.ExpectedRevision {
		return model.Entry{}, drive.ErrRevisionConflict
	}
	if entry.ParentID == params.ParentID && entry.Name == params.Name {
		return *entry, nil
	}
	if err := s.validateMoveDestination(ctx, params.OwnerID, params.FolderID, entry.ID, params.ParentID); err != nil {
		return model.Entry{}, err
	}

	previousPath, err := s.entryRelativePath(ctx, params.OwnerID, params.FolderID, entry)
	if err != nil {
		return model.Entry{}, err
	}
	target := model.Entry{Name: params.Name, ParentID: params.ParentID}
	relativePath, err := s.entryRelativePath(ctx, params.OwnerID, params.FolderID, &target)
	if err != nil {
		return model.Entry{}, err
	}

	moved, err := s.entries.MoveWithChange(
		ctx, params.OwnerID, params.FolderID, params.EntryID, params.ExpectedRevision,
		params.ParentID, params.Name,
		&model.EntryChange{
			RelativePath:         relativePath,
			PreviousRelativePath: previousPath,
			Kind:                 model.EntryChangeKindMoved,
			ChangedAt:            time.Now().UTC(),
		},
	)
	if err != nil {
		return model.Entry{}, fmt.Errorf("move drive entry: %w", err)
	}
	return moved, nil
}

// validateMoveDestination prevents moving a directory into itself or one of its
// descendants, which would create an unreachable cycle.
func (s *Service) validateMoveDestination(ctx context.Context, ownerID, folderID, entryID, parentID int64) error {
	seen := map[int64]struct{}{}
	for parentID != 0 {
		if parentID == entryID {
			return fmt.Errorf("%w: cannot move an entry into itself", drive.ErrInvalidFolder)
		}
		if _, exists := seen[parentID]; exists {
			return fmt.Errorf("%w: directory cycle", drive.ErrInvalidFolder)
		}
		seen[parentID] = struct{}{}
		parent, err := s.entries.FindOne(ctx, &model.EntryFilter{
			ID: db.Eq(parentID), OwnerID: db.Eq(ownerID), FolderID: db.Eq(folderID),
		})
		if db.IsRecordNotFound(err) {
			return fmt.Errorf("%w: parent directory does not exist", drive.ErrInvalidFolder)
		}
		if err != nil {
			return fmt.Errorf("find move destination parent: %w", err)
		}
		parentID = parent.ParentID
	}
	return nil
}
