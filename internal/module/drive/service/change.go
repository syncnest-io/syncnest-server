package service

import (
	"context"
	"fmt"
	"math"

	"github.com/syncnest-io/syncnest-server/internal/module/drive"
	"github.com/syncnest-io/syncnest-server/internal/module/drive/model"
	"github.com/syncnest-io/syncnest-server/pkg/db"
)

const (
	defaultEntryChangePageSize = uint32(200)
	maxEntryChangePageSize     = uint32(500)
)

func (s *Service) ListEntryChanges(
	ctx context.Context,
	ownerID, folderID int64,
	afterSequence uint64,
	pageSize uint32,
) (model.EntryChangesPage, error) {
	if ownerID <= 0 || folderID <= 0 {
		return model.EntryChangesPage{}, fmt.Errorf("%w: owner and folder are required", drive.ErrInvalidFolder)
	}
	if afterSequence > math.MaxInt64 {
		return model.EntryChangesPage{}, fmt.Errorf("%w: change cursor is out of range", drive.ErrInvalidFolder)
	}
	if _, err := s.validateFolder(ctx, ownerID, folderID, drive.ErrFolderNotFound); err != nil {
		return model.EntryChangesPage{}, err
	}
	if pageSize == 0 {
		pageSize = defaultEntryChangePageSize
	} else if pageSize > maxEntryChangePageSize {
		pageSize = maxEntryChangePageSize
	}

	records, err := s.entryChanges.Find(ctx, &model.EntryChangeFilter{
		ID: db.Gt(int64(afterSequence)), OwnerID: db.Eq(ownerID), FolderID: db.Eq(folderID),
	}, db.WithOrder("+id", []string{"id"}), db.WithPaging(1, int64(pageSize)+1))
	if err != nil {
		return model.EntryChangesPage{}, fmt.Errorf("list drive entry changes: %w", err)
	}

	page := model.EntryChangesPage{NextSequence: afterSequence}
	if len(records) > int(pageSize) {
		page.HasMore = true
		records = records[:pageSize]
	}
	page.Changes = make([]model.EntryChange, 0, len(records))
	for _, record := range records {
		page.Changes = append(page.Changes, *record)
		page.NextSequence = uint64(record.ID)
	}
	return page, nil
}

// LatestEntryChangeCursor returns the newest visible change sequence for a
// folder. Mounting clients use it after establishing a full baseline so their
// first incremental request does not replay unrelated history.
func (s *Service) LatestEntryChangeCursor(ctx context.Context, ownerID, folderID int64) (uint64, error) {
	if ownerID <= 0 || folderID <= 0 {
		return 0, fmt.Errorf("%w: owner and folder are required", drive.ErrInvalidFolder)
	}
	if _, err := s.validateFolder(ctx, ownerID, folderID, drive.ErrFolderNotFound); err != nil {
		return 0, err
	}
	records, err := s.entryChanges.Find(ctx, &model.EntryChangeFilter{
		OwnerID: db.Eq(ownerID), FolderID: db.Eq(folderID),
	}, db.WithOrder("-id", []string{"id"}), db.WithPaging(1, 1))
	if err != nil {
		return 0, fmt.Errorf("find latest drive entry change: %w", err)
	}
	if len(records) == 0 {
		return 0, nil
	}
	return uint64(records[0].ID), nil
}
