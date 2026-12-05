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
