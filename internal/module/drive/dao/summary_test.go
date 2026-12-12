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

func openSummaryMockDB(t *testing.T) (*gorm.DB, sqlmock.Sqlmock) {
	t.Helper()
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
	return dbConn, mock
}

func TestSummaryDaoGetSystemSummary(t *testing.T) {
	dbConn, mock := openSummaryMockDB(t)
	since := time.Date(2026, 12, 4, 8, 0, 0, 0, time.UTC)

	mock.ExpectQuery("(?s)SELECT.*folder_count.*CROSS JOIN.*drive_entries.*CROSS JOIN.*drive_blobs.*CROSS JOIN.*drive_upload_sessions.*").
		WithArgs(
			model.EntryKindFile,
			model.BlobStateReady, model.BlobStateReady, model.BlobStatePending, model.BlobStateFailed, model.BlobStateDeleting,
			model.UploadStatusInitiated, model.UploadStatusUploading, model.UploadStatusCompleting, model.UploadStatusCommitting,
			model.UploadStatusCompleted, since,
			model.UploadStatusFailed, since,
			model.UploadStatusExpired, since,
			model.UploadStatusAborted, since,
		).
		WillReturnRows(sqlmock.NewRows([]string{
			"folder_count", "file_count", "logical_storage_bytes",
			"blob_count", "physical_storage_bytes", "pending_blob_count", "failed_blob_count", "deleting_blob_count",
			"active_upload_count", "completed_upload_count", "failed_upload_count", "expired_upload_count", "aborted_upload_count",
		}).AddRow(4, 12, 8192, 8, 6144, 1, 2, 3, 3, 9, 2, 1, 4))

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

func TestSummaryDaoGetOwnerSummary(t *testing.T) {
	dbConn, mock := openSummaryMockDB(t)
	folderUpdatedAt := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)
	entryUpdatedAt := time.Date(2026, 12, 2, 11, 0, 0, 0, time.UTC)

	mock.ExpectQuery("(?s)SELECT.*folder_count.*FROM.*drive_folders.*CROSS JOIN.*drive_entries.*").
		WithArgs(int64(7), model.EntryKindFile, model.EntryKindFile, int64(7)).
		WillReturnRows(sqlmock.NewRows([]string{
			"folder_count", "file_count", "storage_bytes", "folder_updated_at", "entry_updated_at",
		}).AddRow(2, 4, 185, folderUpdatedAt, entryUpdatedAt))

	got, err := newSummaryDao(dbConn).GetOwnerSummary(context.Background(), 7)
	if err != nil {
		t.Fatalf("GetOwnerSummary() error = %v", err)
	}
	want := model.OwnerSummary{
		FolderCount:          2,
		FileCount:            4,
		StorageBytes:         185,
		LastContentUpdatedAt: entryUpdatedAt,
	}
	if got != want {
		t.Fatalf("GetOwnerSummary() = %#v, want %#v", got, want)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestSummaryDaoGetOwnerSummaryWithoutContent(t *testing.T) {
	dbConn, mock := openSummaryMockDB(t)

	mock.ExpectQuery("(?s)SELECT.*folder_count.*FROM.*drive_folders.*CROSS JOIN.*drive_entries.*").
		WithArgs(int64(9), model.EntryKindFile, model.EntryKindFile, int64(9)).
		WillReturnRows(sqlmock.NewRows([]string{
			"folder_count", "file_count", "storage_bytes", "folder_updated_at", "entry_updated_at",
		}).AddRow(0, 0, 0, nil, nil))

	got, err := newSummaryDao(dbConn).GetOwnerSummary(context.Background(), 9)
	if err != nil {
		t.Fatalf("GetOwnerSummary() error = %v", err)
	}
	if got != (model.OwnerSummary{}) {
		t.Fatalf("GetOwnerSummary() = %#v, want zero value", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestSummaryDaoListRootFolders(t *testing.T) {
	dbConn, mock := openSummaryMockDB(t)
	createdAt := time.Date(2026, 11, 30, 8, 0, 0, 0, time.UTC)
	updatedAt := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)
	folderClientUpdatedAt := time.Date(2026, 12, 1, 9, 30, 0, 0, time.UTC)
	entryUpdatedAt := time.Date(2026, 12, 2, 11, 0, 0, 0, time.UTC)

	mock.ExpectQuery("(?s)SELECT.*FROM drive_folders AS f.*LEFT JOIN.*drive_entries.*").
		WithArgs(model.EntryKindFile, model.EntryKindFile, int64(7), int64(7)).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "owner_id", "name", "revision", "client_updated_at", "created_at", "updated_at",
			"file_count", "storage_bytes", "entry_updated_at",
		}).
			AddRow(10, 7, "Work", 1, nil, createdAt, updatedAt, 2, 150, entryUpdatedAt).
			AddRow(20, 7, "Archive", 1, folderClientUpdatedAt, createdAt, updatedAt, 2, 35, nil))

	got, err := newSummaryDao(dbConn).ListRootFolders(context.Background(), 7)
	if err != nil {
		t.Fatalf("ListRootFolders() error = %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("ListRootFolders() length = %d, want 2", len(got))
	}
	work := got[0]
	if work.Folder.ID != 10 || work.Folder.OwnerID != 7 || work.Folder.Name != "Work" ||
		work.FileCount != 2 || work.StorageBytes != 150 {
		t.Fatalf("first folder = %#v", work)
	}
	if !work.UpdatedAt.Equal(entryUpdatedAt) {
		t.Fatalf("first UpdatedAt = %v, want %v", work.UpdatedAt, entryUpdatedAt)
	}
	if !work.Folder.CreatedAt.Equal(createdAt) || !work.Folder.UpdatedAt.Equal(updatedAt) {
		t.Fatalf("first folder timestamps = %#v", work.Folder.Model)
	}

	archive := got[1]
	if archive.Folder.ID != 20 || archive.FileCount != 2 || archive.StorageBytes != 35 {
		t.Fatalf("second folder = %#v", archive)
	}
	if !archive.Folder.ClientUpdatedAt.Valid || !archive.UpdatedAt.Equal(folderClientUpdatedAt) {
		t.Fatalf("second UpdatedAt = %v, want %v", archive.UpdatedAt, folderClientUpdatedAt)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
