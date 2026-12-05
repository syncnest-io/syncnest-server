package dao

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"

	"github.com/syncnest-io/syncnest-server/internal/module/drive/model"
)

func TestSummaryDaoGetSystemSummary(t *testing.T) {
	sqlDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	dbConn, err := gorm.Open(mysql.New(mysql.Config{
		Conn:                      sqlDB,
		SkipInitializeWithVersion: true,
	}), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	since := time.Date(2026, 12, 4, 8, 0, 0, 0, time.UTC)

	mock.ExpectQuery("SELECT count\\(\\*\\) FROM .*drive_folders.*").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(4))
	mock.ExpectQuery("(?s)SELECT COUNT\\(\\*\\).*logical_storage_bytes.*drive_entries.*kind = \\?").
		WithArgs(model.EntryKindFile).
		WillReturnRows(sqlmock.NewRows([]string{"file_count", "logical_storage_bytes"}).AddRow(12, 8192))
	mock.ExpectQuery("(?s)SELECT.*blob_count.*physical_storage_bytes.*drive_blobs.*").
		WithArgs(model.BlobStateReady, model.BlobStateReady, model.BlobStatePending, model.BlobStateFailed, model.BlobStateDeleting).
		WillReturnRows(sqlmock.NewRows([]string{
			"blob_count", "physical_storage_bytes", "pending_blob_count", "failed_blob_count", "deleting_blob_count",
		}).AddRow(8, 6144, 1, 2, 3))
	mock.ExpectQuery("(?s)SELECT.*active_upload_count.*completed_upload_count.*drive_upload_sessions.*").
		WithArgs(
			model.UploadStatusInitiated, model.UploadStatusUploading, model.UploadStatusCompleting,
			model.UploadStatusCompleted, since,
			model.UploadStatusFailed, since,
			model.UploadStatusExpired, since,
			model.UploadStatusAborted, since,
		).
		WillReturnRows(sqlmock.NewRows([]string{
			"active_upload_count", "completed_upload_count", "failed_upload_count", "expired_upload_count", "aborted_upload_count",
		}).AddRow(3, 9, 2, 1, 4))

	got, err := newSummaryDao(dbConn).GetSystemSummary(context.Background(), since)
	if err != nil {
		t.Fatalf("GetSystemSummary() error = %v", err)
	}
	want := model.SystemSummary{
		FolderCount: 4, FileCount: 12, LogicalStorageBytes: 8192,
		BlobCount: 8, PhysicalStorageBytes: 6144, PendingBlobCount: 1, FailedBlobCount: 2, DeletingBlobCount: 3,
		ActiveUploadCount: 3, CompletedUploadCount: 9, FailedUploadCount: 2, ExpiredUploadCount: 1, AbortedUploadCount: 4,
	}
	if got != want {
		t.Fatalf("GetSystemSummary() = %#v, want %#v", got, want)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
