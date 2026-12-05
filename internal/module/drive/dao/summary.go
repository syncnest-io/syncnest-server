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
	var folderCount int64
	if err := d.db.WithContext(ctx).Model(&model.Folder{}).Count(&folderCount).Error; err != nil {
		return model.SystemSummary{}, err
	}
	summary.FolderCount = uint64(folderCount)

	var content struct {
		FileCount           uint64
		LogicalStorageBytes uint64
	}
	if err := d.db.WithContext(ctx).Model(&model.Entry{}).
		Select("COUNT(*) AS file_count, COALESCE(SUM(size), 0) AS logical_storage_bytes").
		Where("kind = ?", model.EntryKindFile).
		Scan(&content).Error; err != nil {
		return model.SystemSummary{}, err
	}
	summary.FileCount = content.FileCount
	summary.LogicalStorageBytes = content.LogicalStorageBytes

	var blobs struct {
		BlobCount            uint64
		PhysicalStorageBytes uint64
		PendingBlobCount     uint64
		FailedBlobCount      uint64
		DeletingBlobCount    uint64
	}
	if err := d.db.WithContext(ctx).Model(&model.Blob{}).Select(`
		COALESCE(SUM(CASE WHEN state = ? THEN 1 ELSE 0 END), 0) AS blob_count,
		COALESCE(SUM(CASE WHEN state = ? THEN size ELSE 0 END), 0) AS physical_storage_bytes,
		COALESCE(SUM(CASE WHEN state = ? THEN 1 ELSE 0 END), 0) AS pending_blob_count,
		COALESCE(SUM(CASE WHEN state = ? THEN 1 ELSE 0 END), 0) AS failed_blob_count,
		COALESCE(SUM(CASE WHEN state = ? THEN 1 ELSE 0 END), 0) AS deleting_blob_count`,
		model.BlobStateReady,
		model.BlobStateReady,
		model.BlobStatePending,
		model.BlobStateFailed,
		model.BlobStateDeleting,
	).Scan(&blobs).Error; err != nil {
		return model.SystemSummary{}, err
	}
	summary.BlobCount = blobs.BlobCount
	summary.PhysicalStorageBytes = blobs.PhysicalStorageBytes
	summary.PendingBlobCount = blobs.PendingBlobCount
	summary.FailedBlobCount = blobs.FailedBlobCount
	summary.DeletingBlobCount = blobs.DeletingBlobCount

	var uploads struct {
		ActiveUploadCount    uint64
		CompletedUploadCount uint64
		FailedUploadCount    uint64
		ExpiredUploadCount   uint64
		AbortedUploadCount   uint64
	}
	if err := d.db.WithContext(ctx).Model(&model.UploadSession{}).Select(`
		COALESCE(SUM(CASE WHEN status IN (?, ?, ?) THEN 1 ELSE 0 END), 0) AS active_upload_count,
		COALESCE(SUM(CASE WHEN status = ? AND updated_at >= ? THEN 1 ELSE 0 END), 0) AS completed_upload_count,
		COALESCE(SUM(CASE WHEN status = ? AND updated_at >= ? THEN 1 ELSE 0 END), 0) AS failed_upload_count,
		COALESCE(SUM(CASE WHEN status = ? AND updated_at >= ? THEN 1 ELSE 0 END), 0) AS expired_upload_count,
		COALESCE(SUM(CASE WHEN status = ? AND updated_at >= ? THEN 1 ELSE 0 END), 0) AS aborted_upload_count`,
		model.UploadStatusInitiated,
		model.UploadStatusUploading,
		model.UploadStatusCompleting,
		model.UploadStatusCompleted, since,
		model.UploadStatusFailed, since,
		model.UploadStatusExpired, since,
		model.UploadStatusAborted, since,
	).Scan(&uploads).Error; err != nil {
		return model.SystemSummary{}, err
	}
	summary.ActiveUploadCount = uploads.ActiveUploadCount
	summary.CompletedUploadCount = uploads.CompletedUploadCount
	summary.FailedUploadCount = uploads.FailedUploadCount
	summary.ExpiredUploadCount = uploads.ExpiredUploadCount
	summary.AbortedUploadCount = uploads.AbortedUploadCount

	return summary, nil
}
