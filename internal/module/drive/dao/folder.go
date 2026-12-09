package dao

import (
	"context"

	"gorm.io/gorm"

	"github.com/syncnest-io/syncnest-server/internal/module/drive"
	"github.com/syncnest-io/syncnest-server/internal/module/drive/model"
	"github.com/syncnest-io/syncnest-server/pkg/db"
)

type FolderDao struct {
	*db.BaseDAO[model.Folder, model.FolderFilter]
}

func newFolderDao(dbConn *gorm.DB) drive.FolderDAO {
	return &FolderDao{
		BaseDAO: db.NewBaseDAO[model.Folder, model.FolderFilter](dbConn),
	}
}

func (d *FolderDao) DeleteTree(ctx context.Context, ownerID, folderID int64, expectedRevision uint64) (int64, error) {
	var deleted int64
	err := d.BaseDAO.Transaction(ctx, func(tx *gorm.DB) error {
		result := tx.Where(
			"id = ? AND owner_id = ? AND revision = ?",
			folderID, ownerID, expectedRevision,
		).Delete(&model.Folder{})
		if result.Error != nil {
			return result.Error
		}
		deleted = result.RowsAffected
		if deleted == 0 {
			return nil
		}
		return tx.Where("owner_id = ? AND folder_id = ?", ownerID, folderID).
			Delete(&model.Entry{}).Error
	})
	if err != nil {
		return 0, err
	}
	return deleted, nil
}
