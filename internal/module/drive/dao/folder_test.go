package dao

import (
	"context"
	"errors"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"

	"github.com/syncnest-io/syncnest-server/internal/module/drive"
)

func TestFolderDaoDeleteTreeDeletesFolderAndEntriesInOneTransaction(t *testing.T) {
	dao, mock := newFolderTestDao(t)
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("DELETE FROM `drive_folders` WHERE id = ? AND owner_id = ? AND revision = ?")).
		WithArgs(int64(50), int64(7), uint64(3)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(regexp.QuoteMeta("DELETE FROM `drive_entries` WHERE owner_id = ? AND folder_id = ?")).
		WithArgs(int64(7), int64(50)).
		WillReturnResult(sqlmock.NewResult(0, 3))
	mock.ExpectCommit()

	deleted, err := dao.DeleteTree(context.Background(), 7, 50, 3)
	if err != nil {
		t.Fatalf("DeleteTree() error = %v", err)
	}
	if deleted != 1 {
		t.Fatalf("DeleteTree() deleted = %d", deleted)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestFolderDaoDeleteTreePreservesEntriesOnRevisionConflict(t *testing.T) {
	dao, mock := newFolderTestDao(t)
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("DELETE FROM `drive_folders` WHERE id = ? AND owner_id = ? AND revision = ?")).
		WithArgs(int64(50), int64(7), uint64(3)).
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectCommit()

	deleted, err := dao.DeleteTree(context.Background(), 7, 50, 3)
	if err != nil {
		t.Fatalf("DeleteTree() error = %v", err)
	}
	if deleted != 0 {
		t.Fatalf("DeleteTree() deleted = %d", deleted)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestFolderDaoDeleteTreeRollsBackFolderWhenEntryDeleteFails(t *testing.T) {
	dao, mock := newFolderTestDao(t)
	deleteErr := errors.New("delete entries failed")
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("DELETE FROM `drive_folders` WHERE id = ? AND owner_id = ? AND revision = ?")).
		WithArgs(int64(50), int64(7), uint64(3)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(regexp.QuoteMeta("DELETE FROM `drive_entries` WHERE owner_id = ? AND folder_id = ?")).
		WithArgs(int64(7), int64(50)).
		WillReturnError(deleteErr)
	mock.ExpectRollback()

	deleted, err := dao.DeleteTree(context.Background(), 7, 50, 3)
	if !errors.Is(err, deleteErr) {
		t.Fatalf("DeleteTree() error = %v", err)
	}
	if deleted != 0 {
		t.Fatalf("DeleteTree() deleted = %d", deleted)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func newFolderTestDao(t *testing.T) (drive.FolderDAO, sqlmock.Sqlmock) {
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
	return newFolderDao(dbConn), mock
}
