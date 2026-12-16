package dao

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/syncnest-io/syncnest-server/internal/module/drive"
	"github.com/syncnest-io/syncnest-server/internal/module/drive/model"
	"github.com/syncnest-io/syncnest-server/pkg/db"
)

type EntryDao struct {
	*db.BaseDAO[model.Entry, model.EntryFilter]
}

func newEntryDao(dbConn *gorm.DB) drive.EntryDAO {
	return &EntryDao{
		BaseDAO: db.NewBaseDAO[model.Entry, model.EntryFilter](dbConn),
	}
}

func (d *EntryDao) DeleteTree(
	ctx context.Context,
	ownerID, folderID, entryID int64,
	expectedRevision uint64,
	relativePath string,
) (int64, error) {
	var deleted int64
	err := d.BaseDAO.Transaction(ctx, func(tx *gorm.DB) error {
		var root model.Entry
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where(
			"id = ? AND owner_id = ? AND folder_id = ? AND revision = ?",
			entryID, ownerID, folderID, expectedRevision,
		).First(&root).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		change := model.EntryChange{
			OwnerID: ownerID, FolderID: folderID, EntryID: root.ID,
			RelativePath: relativePath, Kind: model.EntryChangeKindDeleted,
			EntryKind: root.Kind, Revision: root.Revision, ChangedAt: time.Now().UTC(),
		}
		if err := tx.Create(&change).Error; err != nil {
			return err
		}

		entryIDs := []int64{entryID}
		parents := []int64{entryID}
		for len(parents) > 0 {
			var childIDs []int64
			if err := tx.Model(&model.Entry{}).
				Where("owner_id = ? AND folder_id = ? AND parent_id IN ?", ownerID, folderID, parents).
				Pluck("id", &childIDs).Error; err != nil {
				return err
			}
			entryIDs = append(entryIDs, childIDs...)
			parents = childIDs
		}

		result := tx.Where("owner_id = ? AND folder_id = ? AND id IN ?", ownerID, folderID, entryIDs).
			Delete(&model.Entry{})
		if result.Error != nil {
			return result.Error
		}
		deleted = result.RowsAffected
		return nil
	})
	return deleted, err
}

// CreateWithChange inserts an entry and its synchronization event in one
// transaction so consumers never observe an entry without a matching change.
func (d *EntryDao) CreateWithChange(ctx context.Context, entry *model.Entry, change *model.EntryChange) error {
	return d.BaseDAO.Transaction(ctx, func(tx *gorm.DB) error {
		if err := tx.Create(entry).Error; err != nil {
			return err
		}
		change.OwnerID = entry.OwnerID
		change.FolderID = entry.FolderID
		change.EntryID = entry.ID
		change.EntryKind = entry.Kind
		change.Revision = entry.Revision
		if change.ChangedAt.IsZero() {
			change.ChangedAt = time.Now().UTC()
		}
		return tx.Create(change).Error
	})
}

// UpdateWithChange applies a revision-checked entry update and records the
// matching change event in the same transaction.
func (d *EntryDao) UpdateWithChange(
	ctx context.Context,
	filter *model.EntryFilter,
	update map[string]any,
	change *model.EntryChange,
) (int64, error) {
	var updated int64
	err := d.BaseDAO.Transaction(ctx, func(tx *gorm.DB) error {
		tx = tx.Model(new(model.Entry))
		if filter != nil {
			where, args, buildErr := db.BuildQuery(filter)
			if buildErr != nil {
				return buildErr
			}
			if where != "" {
				tx = tx.Where(where, args...)
			}
		}
		result := tx.Updates(update)
		if result.Error != nil {
			return result.Error
		}
		updated = result.RowsAffected
		if updated == 0 {
			return nil
		}
		// Callers may only supply the path and kind; fill the identity fields
		// from the filter so the change log always stays attributable.
		if change.EntryID == 0 && filter != nil && len(filter.ID.Args) > 0 {
			change.EntryID, _ = filter.ID.Args[0].(int64)
		}
		if change.OwnerID == 0 && filter != nil && len(filter.OwnerID.Args) > 0 {
			change.OwnerID, _ = filter.OwnerID.Args[0].(int64)
		}
		if change.FolderID == 0 && filter != nil && len(filter.FolderID.Args) > 0 {
			change.FolderID, _ = filter.FolderID.Args[0].(int64)
		}
		if change.Revision == 0 {
			change.Revision, _ = update["revision"].(uint64)
		}
		if change.EntryID == 0 || change.OwnerID == 0 || change.FolderID == 0 {
			return errors.New("entry change is missing owner, folder, or entry identity")
		}
		if change.ChangedAt.IsZero() {
			change.ChangedAt = time.Now().UTC()
		}
		return tx.Create(change).Error
	})
	return updated, err
}

// MoveWithChange moves or renames an entry and records a moved event. Moving a
// directory implicitly moves its whole subtree because descendants derive their
// path from the parent chain.
func (d *EntryDao) MoveWithChange(
	ctx context.Context,
	ownerID, folderID, entryID int64,
	expectedRevision uint64,
	newParentID int64,
	newName string,
	change *model.EntryChange,
) (model.Entry, error) {
	var moved model.Entry
	err := d.BaseDAO.Transaction(ctx, func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ? AND owner_id = ? AND folder_id = ?", entryID, ownerID, folderID).
			First(&moved).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return drive.ErrEntryNotFound
			}
			return err
		}
		if moved.Revision != expectedRevision {
			return drive.ErrRevisionConflict
		}
		var conflictCount int64
		if err := tx.Model(&model.Entry{}).
			Where("owner_id = ? AND folder_id = ? AND parent_id = ? AND name = ? AND id <> ?",
				ownerID, folderID, newParentID, newName, entryID).
			Count(&conflictCount).Error; err != nil {
			return err
		}
		if conflictCount > 0 {
			return drive.ErrEntryExists
		}

		nextRevision := moved.Revision + 1
		if err := tx.Model(&model.Entry{}).
			Where("id = ? AND owner_id = ? AND folder_id = ?", entryID, ownerID, folderID).
			Updates(map[string]any{
				"parent_id": newParentID,
				"name":      newName,
				"revision":  nextRevision,
			}).Error; err != nil {
			return err
		}
		moved.ParentID = newParentID
		moved.Name = newName
		moved.Revision = nextRevision

		change.OwnerID = ownerID
		change.FolderID = folderID
		change.EntryID = entryID
		change.EntryKind = moved.Kind
		change.Revision = nextRevision
		if change.ChangedAt.IsZero() {
			change.ChangedAt = time.Now().UTC()
		}
		return tx.Create(change).Error
	})
	if err != nil {
		return model.Entry{}, err
	}
	return moved, nil
}
