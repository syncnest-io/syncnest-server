package dao

import (
	"context"
	"database/sql"
	"sort"
	"time"

	"gorm.io/gorm"

	"github.com/syncnest-io/syncnest-server/internal/module/drive"
	"github.com/syncnest-io/syncnest-server/internal/module/drive/model"
	dbkit "github.com/syncnest-io/syncnest-server/pkg/db"
)

type SummaryDao struct {
	db *gorm.DB
}

func newSummaryDao(dbConn *gorm.DB) drive.SummaryDAO {
	return &SummaryDao{db: dbConn}
}

// latestContentTime mirrors the previous in-memory rule: the newest of the
// persisted update time, the optional client update time, and any entry
// timestamp reported for the folder.
func latestContentTime(fallback time.Time, candidates ...sql.NullTime) time.Time {
	latest := fallback
	for _, candidate := range candidates {
		if candidate.Valid && candidate.Time.After(latest) {
			latest = candidate.Time
		}
	}
	return latest
}

func (d *SummaryDao) GetSystemSummary(ctx context.Context, since time.Time) (model.SystemSummary, error) {
	var summary model.SystemSummary
	result := d.db.WithContext(ctx).Raw(`
		SELECT
			folders.folder_count,
			content.file_count,
			content.logical_storage_bytes,
			blobs.blob_count,
			blobs.physical_storage_bytes,
			blobs.pending_blob_count,
			blobs.failed_blob_count,
			blobs.deleting_blob_count,
			uploads.active_upload_count,
			uploads.completed_upload_count,
			uploads.failed_upload_count,
			uploads.expired_upload_count,
			uploads.aborted_upload_count
		FROM (SELECT COUNT(*) AS folder_count FROM drive_folders) AS folders
		CROSS JOIN (
			SELECT COUNT(*) AS file_count, COALESCE(SUM(size), 0) AS logical_storage_bytes
			FROM drive_entries WHERE kind = ?
		) AS content
		CROSS JOIN (
			SELECT
				COALESCE(SUM(CASE WHEN state = ? THEN 1 ELSE 0 END), 0) AS blob_count,
				COALESCE(SUM(CASE WHEN state = ? THEN size ELSE 0 END), 0) AS physical_storage_bytes,
				COALESCE(SUM(CASE WHEN state = ? THEN 1 ELSE 0 END), 0) AS pending_blob_count,
				COALESCE(SUM(CASE WHEN state = ? THEN 1 ELSE 0 END), 0) AS failed_blob_count,
				COALESCE(SUM(CASE WHEN state = ? THEN 1 ELSE 0 END), 0) AS deleting_blob_count
			FROM drive_blobs
		) AS blobs
		CROSS JOIN (
			SELECT
				COALESCE(SUM(CASE WHEN status IN (?, ?, ?, ?) THEN 1 ELSE 0 END), 0) AS active_upload_count,
				COALESCE(SUM(CASE WHEN status = ? AND updated_at >= ? THEN 1 ELSE 0 END), 0) AS completed_upload_count,
				COALESCE(SUM(CASE WHEN status = ? AND updated_at >= ? THEN 1 ELSE 0 END), 0) AS failed_upload_count,
				COALESCE(SUM(CASE WHEN status = ? AND updated_at >= ? THEN 1 ELSE 0 END), 0) AS expired_upload_count,
				COALESCE(SUM(CASE WHEN status = ? AND updated_at >= ? THEN 1 ELSE 0 END), 0) AS aborted_upload_count
			FROM drive_upload_sessions
		) AS uploads`,
		model.EntryKindFile,
		model.BlobStateReady,
		model.BlobStateReady,
		model.BlobStatePending,
		model.BlobStateFailed,
		model.BlobStateDeleting,
		model.UploadStatusInitiated,
		model.UploadStatusUploading,
		model.UploadStatusCompleting,
		model.UploadStatusCommitting,
		model.UploadStatusCompleted, since,
		model.UploadStatusFailed, since,
		model.UploadStatusExpired, since,
		model.UploadStatusAborted, since,
	).Scan(&summary)
	return summary, result.Error
}

// GetOwnerSummary aggregates one owner's folders and files in the database.
// It intentionally never loads entries into memory: entries can be numerous
// and this method sits on hot paths such as upload preparation and the admin
// user list.
func (d *SummaryDao) GetOwnerSummary(ctx context.Context, ownerID int64) (model.OwnerSummary, error) {
	var row ownerSummaryRow
	result := d.db.WithContext(ctx).Raw(`
		SELECT
			folders.folder_count,
			entries.file_count,
			entries.storage_bytes,
			folders.last_updated_at AS folder_updated_at,
			entries.last_updated_at AS entry_updated_at
		FROM (
			SELECT
				COUNT(*) AS folder_count,
				MAX(GREATEST(updated_at, COALESCE(client_updated_at, updated_at))) AS last_updated_at
			FROM drive_folders
			WHERE owner_id = ?
		) AS folders
		CROSS JOIN (
			SELECT
				COUNT(CASE WHEN kind = ? THEN 1 END) AS file_count,
				COALESCE(SUM(CASE WHEN kind = ? THEN size END), 0) AS storage_bytes,
				MAX(GREATEST(updated_at, COALESCE(client_updated_at, updated_at))) AS last_updated_at
			FROM drive_entries
			WHERE owner_id = ?
		) AS entries`,
		ownerID,
		model.EntryKindFile,
		model.EntryKindFile,
		ownerID,
	).Scan(&row)
	if result.Error != nil {
		return model.OwnerSummary{}, result.Error
	}
	return model.OwnerSummary{
		FolderCount:          uint64(row.FolderCount),
		FileCount:            uint64(row.FileCount),
		StorageBytes:         row.StorageBytes,
		LastContentUpdatedAt: latestContentTime(time.Time{}, row.FolderUpdatedAt, row.EntryUpdatedAt),
	}, nil
}

// ListRootFolders returns each synchronization root together with the
// aggregated file count, storage usage, and latest content timestamp of its
// descendants. The per-folder aggregation runs in a single grouped query.
func (d *SummaryDao) ListRootFolders(ctx context.Context, ownerID int64) ([]model.FolderSummary, error) {
	var rows []folderSummaryRow
	result := d.db.WithContext(ctx).Raw(`
		SELECT
			f.id,
			f.owner_id,
			f.name,
 f.key_envelope,
			f.revision,
			f.client_updated_at,
			f.created_at,
			f.updated_at,
			COALESCE(entries.file_count, 0) AS file_count,
			COALESCE(entries.storage_bytes, 0) AS storage_bytes,
			entries.last_updated_at AS entry_updated_at
		FROM drive_folders AS f
		LEFT JOIN (
			SELECT
				folder_id,
				COUNT(CASE WHEN kind = ? THEN 1 END) AS file_count,
				COALESCE(SUM(CASE WHEN kind = ? THEN size END), 0) AS storage_bytes,
				MAX(GREATEST(updated_at, COALESCE(client_updated_at, updated_at))) AS last_updated_at
			FROM drive_entries
			WHERE owner_id = ?
			GROUP BY folder_id
		) AS entries ON entries.folder_id = f.id
		WHERE f.owner_id = ?`,
		model.EntryKindFile,
		model.EntryKindFile,
		ownerID,
		ownerID,
	).Scan(&rows)
	if result.Error != nil {
		return nil, result.Error
	}

	summaries := make([]model.FolderSummary, 0, len(rows))
	for _, row := range rows {
		folder := model.Folder{
			KeyEnvelope: row.KeyEnvelope,
			Model: dbkit.Model{
				ID:        row.ID,
				CreatedAt: row.CreatedAt,
				UpdatedAt: row.UpdatedAt,
			},
			OwnerID:         row.OwnerID,
			Name:            row.Name,
			Revision:        row.Revision,
			ClientUpdatedAt: row.ClientUpdatedAt,
		}
		updatedAt := latestContentTime(folder.UpdatedAt, folder.ClientUpdatedAt, row.EntryUpdatedAt)
		summaries = append(summaries, model.FolderSummary{
			Folder:       folder,
			FileCount:    uint64(row.FileCount),
			StorageBytes: row.StorageBytes,
			UpdatedAt:    updatedAt,
		})
	}

	sort.Slice(summaries, func(i, j int) bool {
		if summaries[i].UpdatedAt.Equal(summaries[j].UpdatedAt) {
			return summaries[i].Folder.Name < summaries[j].Folder.Name
		}
		return summaries[i].UpdatedAt.After(summaries[j].UpdatedAt)
	})
	return summaries, nil
}

type ownerSummaryRow struct {
	FolderCount     int64        `gorm:"column:folder_count"`
	FileCount       int64        `gorm:"column:file_count"`
	StorageBytes    uint64       `gorm:"column:storage_bytes"`
	FolderUpdatedAt sql.NullTime `gorm:"column:folder_updated_at"`
	EntryUpdatedAt  sql.NullTime `gorm:"column:entry_updated_at"`
}

type folderSummaryRow struct {
	KeyEnvelope     []byte
	ID              int64        `gorm:"column:id"`
	OwnerID         int64        `gorm:"column:owner_id"`
	Name            string       `gorm:"column:name"`
	Revision        uint64       `gorm:"column:revision"`
	ClientUpdatedAt sql.NullTime `gorm:"column:client_updated_at"`
	CreatedAt       time.Time    `gorm:"column:created_at"`
	UpdatedAt       time.Time    `gorm:"column:updated_at"`
	FileCount       int64        `gorm:"column:file_count"`
	StorageBytes    uint64       `gorm:"column:storage_bytes"`
	EntryUpdatedAt  sql.NullTime `gorm:"column:entry_updated_at"`
}
