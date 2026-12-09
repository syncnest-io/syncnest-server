package dao

import (
	"context"
	"time"

	"gorm.io/gorm"

	"github.com/syncnest-io/syncnest-server/internal/module/drive"
	"github.com/syncnest-io/syncnest-server/internal/module/drive/model"
)

type SummaryDao struct {
	db *gorm.DB
}

func newSummaryDao(dbConn *gorm.DB) drive.SummaryDAO {
	return &SummaryDao{db: dbConn}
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
