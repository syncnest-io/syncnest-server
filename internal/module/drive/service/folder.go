package service

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/syncnest-io/syncnest-server/internal/module/drive"
	"github.com/syncnest-io/syncnest-server/internal/module/drive/model"
	"github.com/syncnest-io/syncnest-server/pkg/db"
)

func (s *Service) AddFolder(ctx context.Context, params model.AddFolderParams) (model.Folder, error) {
	params.Name = strings.TrimSpace(params.Name)
	if params.OwnerID <= 0 {
		return model.Folder{}, fmt.Errorf("%w: owner is required", drive.ErrInvalidFolder)
	}
	if err := validateEntryName(params.Name, "folder", drive.ErrInvalidFolder); err != nil {
		return model.Folder{}, err
	}
	if err := s.ensureFolderAvailable(ctx, params.OwnerID, params.Name); err != nil {
		return model.Folder{}, err
	}

	if len(params.KeyEnvelope) > 0 {
		if len(params.KeyEnvelope) != 145 || params.KeyEnvelope[0] != 1 || !encryptedName.MatchString(params.Name) || !params.ClientUpdatedAt.IsZero() {
			return model.Folder{}, drive.ErrInvalidFolder
		}
	} else if len([]rune(params.Name)) > 255 {
		return model.Folder{}, drive.ErrInvalidFolder
	}
	folder := model.Folder{KeyEnvelope: params.KeyEnvelope, OwnerID: params.OwnerID, Name: params.Name, Revision: 1}
	if !params.ClientUpdatedAt.IsZero() {
		folder.ClientUpdatedAt = sql.NullTime{Time: params.ClientUpdatedAt, Valid: true}
	}
	if err := s.folders.Create(ctx, &folder); err != nil {
		return model.Folder{}, fmt.Errorf("create folder: %w", err)
	}
	return folder, nil
}

func (s *Service) RenameFolder(
	ctx context.Context,
	ownerID, folderID int64,
	name string,
	expectedRevision uint64,
) (model.Folder, error) {
	name = strings.TrimSpace(name)
	if ownerID <= 0 || folderID <= 0 || expectedRevision == 0 {
		return model.Folder{}, fmt.Errorf("%w: owner, folder, and revision are required", drive.ErrInvalidFolder)
	}
	if err := validateEntryName(name, "folder", drive.ErrInvalidFolder); err != nil {
		return model.Folder{}, err
	}

	folder, err := s.folders.FindOne(ctx, &model.FolderFilter{
		ID:      db.Eq(folderID),
		OwnerID: db.Eq(ownerID),
	})
	if db.IsRecordNotFound(err) {
		return model.Folder{}, drive.ErrFolderNotFound
	}
	if err != nil {
		return model.Folder{}, fmt.Errorf("find folder: %w", err)
	}
	if !validMutation(ctx, folder, name) {
		return model.Folder{}, drive.ErrInvalidFolder
	}
	if folder.Revision != expectedRevision {
		return model.Folder{}, drive.ErrRevisionConflict
	}
	if folder.Name == name {
		return *folder, nil
	}
	if err := s.ensureFolderNameAvailable(ctx, ownerID, folderID, name); err != nil {
		return model.Folder{}, err
	}

	updatedAt := time.Now()
	updated, err := s.folders.Update(ctx, &model.FolderFilter{
		ID:       db.Eq(folderID),
		OwnerID:  db.Eq(ownerID),
		Revision: db.Eq(expectedRevision),
	}, map[string]any{
		"name":              name,
		"revision":          expectedRevision + 1,
		"client_updated_at": updatedAt,
		"updated_at":        updatedAt,
	})
	if err != nil {
		return model.Folder{}, fmt.Errorf("rename folder: %w", err)
	}
	if updated == 0 {
		return model.Folder{}, drive.ErrRevisionConflict
	}
	folder.Name = name
	folder.Revision = expectedRevision + 1
	folder.ClientUpdatedAt = sql.NullTime{Time: updatedAt, Valid: true}
	folder.UpdatedAt = updatedAt
	return *folder, nil
}

func (s *Service) RotateFolderKey(ctx context.Context, ownerID, folderID int64, expectedRevision uint64, keyEnvelope []byte) (model.Folder, error) {
	if ownerID <= 0 || folderID <= 0 || expectedRevision == 0 || len(keyEnvelope) != 145 || keyEnvelope[0] != 1 {
		return model.Folder{}, fmt.Errorf("%w: invalid key envelope", drive.ErrInvalidFolder)
	}
	folder, err := s.folders.FindOne(ctx, &model.FolderFilter{ID: db.Eq(folderID), OwnerID: db.Eq(ownerID)})
	if db.IsRecordNotFound(err) {
		return model.Folder{}, drive.ErrFolderNotFound
	}
	if err != nil {
		return model.Folder{}, fmt.Errorf("find folder: %w", err)
	}
	if len(folder.KeyEnvelope) == 0 || folder.Revision != expectedRevision {
		return model.Folder{}, drive.ErrRevisionConflict
	}
	updated, err := s.folders.Update(ctx, &model.FolderFilter{
		ID: db.Eq(folderID), OwnerID: db.Eq(ownerID), Revision: db.Eq(expectedRevision),
	}, map[string]any{"key_envelope": keyEnvelope, "revision": expectedRevision + 1, "updated_at": time.Now()})
	if err != nil {
		return model.Folder{}, fmt.Errorf("rotate folder key: %w", err)
	}
	if updated == 0 {
		return model.Folder{}, drive.ErrRevisionConflict
	}
	folder.KeyEnvelope = append([]byte(nil), keyEnvelope...)
	folder.Revision = expectedRevision + 1
	return *folder, nil
}

func (s *Service) AddDirectory(ctx context.Context, params model.AddDirectoryParams) (model.Entry, error) {
	params.Name = strings.TrimSpace(params.Name)
	if params.OwnerID <= 0 || params.FolderID <= 0 {
		return model.Entry{}, fmt.Errorf("%w: owner and folder are required", drive.ErrInvalidFolder)
	}
	if params.ParentID < 0 {
		return model.Entry{}, fmt.Errorf("%w: invalid parent", drive.ErrInvalidFolder)
	}
	if err := validateEntryName(params.Name, "directory", drive.ErrInvalidFolder); err != nil {
		return model.Entry{}, err
	}
	if root, err := s.validateFolder(ctx, params.OwnerID, params.FolderID, drive.ErrInvalidFolder); err != nil {
		return model.Entry{}, err
	} else if !validMutation(ctx, root, params.Name) || (len(root.KeyEnvelope) > 0 && !params.ClientUpdatedAt.IsZero()) {
		return model.Entry{}, drive.ErrInvalidFolder
	}
	if _, err := s.validateParent(ctx, params.OwnerID, params.FolderID, params.ParentID, drive.ErrInvalidFolder); err != nil {
		return model.Entry{}, err
	}
	if err := s.ensureEntryAvailable(ctx, params.FolderID, params.ParentID, params.Name); err != nil {
		return model.Entry{}, err
	}

	entry := model.Entry{
		OwnerID:  params.OwnerID,
		FolderID: params.FolderID,
		ParentID: params.ParentID,
		Name:     params.Name,
		Kind:     model.EntryKindDirectory,
		Revision: 1,
	}
	if !params.ClientUpdatedAt.IsZero() {
		entry.ClientUpdatedAt = sql.NullTime{Time: params.ClientUpdatedAt, Valid: true}
	}
	relativePath, err := s.entryRelativePath(ctx, params.OwnerID, params.FolderID, &entry)
	if err != nil {
		return model.Entry{}, err
	}
	change := &model.EntryChange{
		RelativePath: relativePath,
		Kind:         model.EntryChangeKindCreated,
		ChangedAt:    time.Now().UTC(),
	}
	if err := s.entries.CreateWithChange(ctx, &entry, change); err != nil {
		return model.Entry{}, fmt.Errorf("create directory entry: %w", err)
	}
	return entry, nil
}

func (s *Service) DeleteFolder(ctx context.Context, ownerID, folderID int64, expectedRevision uint64) error {
	if ownerID <= 0 || folderID <= 0 || expectedRevision == 0 {
		return fmt.Errorf("%w: owner, folder, and revision are required", drive.ErrInvalidFolder)
	}
	registeredFolder, err := s.folders.FindOne(ctx, &model.FolderFilter{
		ID:      db.Eq(folderID),
		OwnerID: db.Eq(ownerID),
	})
	if db.IsRecordNotFound(err) {
		return drive.ErrFolderNotFound
	}
	if err != nil {
		return fmt.Errorf("find folder: %w", err)
	}
	if !validMutation(ctx, registeredFolder, "") {
		return drive.ErrInvalidFolder
	}
	if registeredFolder.Revision != expectedRevision {
		return drive.ErrRevisionConflict
	}
	deleted, err := s.folders.DeleteTree(ctx, ownerID, folderID, expectedRevision)
	if err != nil {
		return fmt.Errorf("delete folder: %w", err)
	}
	if deleted == 0 {
		return drive.ErrRevisionConflict
	}
	return nil
}

func (s *Service) ensureFolderAvailable(ctx context.Context, ownerID int64, name string) error {
	_, err := s.folders.FindOne(ctx, &model.FolderFilter{
		OwnerID: db.Eq(ownerID),
		Name:    db.Eq(name),
	})
	if err == nil {
		return drive.ErrEntryExists
	}
	if db.IsRecordNotFound(err) {
		return nil
	}
	return fmt.Errorf("check folder: %w", err)
}

func (s *Service) ensureFolderNameAvailable(ctx context.Context, ownerID, folderID int64, name string) error {
	folder, err := s.folders.FindOne(ctx, &model.FolderFilter{
		OwnerID: db.Eq(ownerID),
		Name:    db.Eq(name),
	})
	if err == nil && folder.ID != folderID {
		return drive.ErrEntryExists
	}
	if err == nil || db.IsRecordNotFound(err) {
		return nil
	}
	return fmt.Errorf("check folder: %w", err)
}
