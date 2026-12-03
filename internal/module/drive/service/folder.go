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

	folder := model.Folder{OwnerID: params.OwnerID, Name: params.Name, Revision: 1}
	if !params.ClientUpdatedAt.IsZero() {
		folder.ClientUpdatedAt = sql.NullTime{Time: params.ClientUpdatedAt, Valid: true}
	}
	if err := s.folders.Create(ctx, &folder); err != nil {
		return model.Folder{}, fmt.Errorf("create folder: %w", err)
	}
	return folder, nil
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
	if _, err := s.validateFolder(ctx, params.OwnerID, params.FolderID, drive.ErrInvalidFolder); err != nil {
		return model.Entry{}, err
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
	if err := s.entries.Create(ctx, &entry); err != nil {
		return model.Entry{}, fmt.Errorf("create directory entry: %w", err)
	}
	return entry, nil
}

func (s *Service) DeleteFolder(ctx context.Context, ownerID, folderID int64) error {
	if ownerID <= 0 || folderID <= 0 {
		return fmt.Errorf("%w: owner and folder are required", drive.ErrInvalidFolder)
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
	if _, err := s.entries.Delete(ctx, &model.EntryFilter{
		OwnerID:  db.Eq(ownerID),
		FolderID: db.Eq(folderID),
	}); err != nil {
		return fmt.Errorf("delete folder entries: %w", err)
	}
	if err := s.folders.DeleteOne(ctx, registeredFolder); err != nil {
		return fmt.Errorf("delete folder: %w", err)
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
