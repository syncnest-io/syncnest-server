package service

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/syncnest-io/syncnest-server/internal/module/drive"
	"github.com/syncnest-io/syncnest-server/internal/module/drive/model"
	"github.com/syncnest-io/syncnest-server/pkg/db"
)

func (s *Service) AddFolder(ctx context.Context, params model.AddFolderParams) (model.Entry, error) {
	params.Name = strings.TrimSpace(params.Name)
	if params.OwnerID <= 0 {
		return model.Entry{}, fmt.Errorf("%w: owner is required", drive.ErrInvalidFolder)
	}
	if params.ParentID < 0 {
		return model.Entry{}, fmt.Errorf("%w: invalid parent", drive.ErrInvalidFolder)
	}
	if err := validateEntryName(params.Name, "folder", drive.ErrInvalidFolder); err != nil {
		return model.Entry{}, err
	}
	parent, err := s.validateParent(ctx, params.OwnerID, params.ParentID, drive.ErrInvalidFolder)
	if err != nil {
		return model.Entry{}, err
	}
	if err := s.ensureEntryAvailable(ctx, params.OwnerID, params.ParentID, params.Name); err != nil {
		return model.Entry{}, err
	}

	entry := model.Entry{
		OwnerID:  params.OwnerID,
		ParentID: params.ParentID,
		Name:     params.Name,
		Kind:     model.EntryKindDirectory,
		Revision: 1,
	}
	if parent != nil {
		entry.FolderID = parent.FolderID
	}
	if !params.ClientUpdatedAt.IsZero() {
		entry.ClientUpdatedAt = sql.NullTime{Time: params.ClientUpdatedAt, Valid: true}
	}
	if err := s.entries.Create(ctx, &entry); err != nil {
		return model.Entry{}, fmt.Errorf("create folder entry: %w", err)
	}
	if params.ParentID == 0 {
		folder := model.Folder{OwnerID: params.OwnerID, EntryID: entry.ID}
		if err := s.folders.Create(ctx, &folder); err != nil {
			if rollbackErr := s.entries.DeleteOne(context.WithoutCancel(ctx), &entry); rollbackErr != nil {
				return model.Entry{}, fmt.Errorf("create folder registration: %v; rollback folder entry: %w", err, rollbackErr)
			}
			return model.Entry{}, fmt.Errorf("create folder registration: %w", err)
		}
		entry.FolderID = folder.ID
		if err := s.entries.UpdateOne(ctx, &entry, map[string]any{"folder_id": folder.ID}); err != nil {
			folderRollbackErr := s.folders.DeleteOne(context.WithoutCancel(ctx), &folder)
			entryRollbackErr := s.entries.DeleteOne(context.WithoutCancel(ctx), &entry)
			if folderRollbackErr != nil || entryRollbackErr != nil {
				return model.Entry{}, fmt.Errorf("assign folder registration: %v; rollback registration: %v; rollback folder entry: %v", err, folderRollbackErr, entryRollbackErr)
			}
			return model.Entry{}, fmt.Errorf("assign folder registration: %w", err)
		}
	}
	return entry, nil
}

func (s *Service) DeleteFolder(ctx context.Context, ownerID, folderID int64) error {
	if ownerID <= 0 || folderID <= 0 {
		return fmt.Errorf("%w: owner and folder are required", drive.ErrInvalidFolder)
	}
	registeredFolder, err := s.folders.FindOne(ctx, &model.FolderFilter{
		OwnerID: db.Eq(ownerID),
		EntryID: db.Eq(folderID),
	})
	if db.IsRecordNotFound(err) {
		return drive.ErrFolderNotFound
	}
	if err != nil {
		return fmt.Errorf("find folder registration: %w", err)
	}
	if _, err := s.entries.Delete(ctx, &model.EntryFilter{
		OwnerID:  db.Eq(ownerID),
		FolderID: db.Eq(registeredFolder.ID),
	}); err != nil {
		return fmt.Errorf("delete folder entries: %w", err)
	}
	if err := s.folders.DeleteOne(ctx, registeredFolder); err != nil {
		return fmt.Errorf("delete folder registration: %w", err)
	}
	return nil
}
