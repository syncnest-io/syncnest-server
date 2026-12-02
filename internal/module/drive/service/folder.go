package service

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/syncnest-io/syncnest-server/internal/module/drive"
	"github.com/syncnest-io/syncnest-server/internal/module/drive/model"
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
	if err := s.validateParent(ctx, params.OwnerID, params.ParentID, drive.ErrInvalidFolder); err != nil {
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
	if !params.ClientUpdatedAt.IsZero() {
		entry.ClientUpdatedAt = sql.NullTime{Time: params.ClientUpdatedAt, Valid: true}
	}
	if err := s.entries.Create(ctx, &entry); err != nil {
		return model.Entry{}, fmt.Errorf("create folder entry: %w", err)
	}
	return entry, nil
}
