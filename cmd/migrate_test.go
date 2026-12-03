package main

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"

	"github.com/syncnest-io/syncnest-server/internal/module/drive/model"
)

func TestBackfillDriveFoldersRegistersExistingRootDirectories(t *testing.T) {
	sqlDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	database, err := gorm.Open(mysql.New(mysql.Config{
		Conn:                      sqlDB,
		SkipInitializeWithVersion: true,
	}), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	mock.ExpectExec("INSERT INTO drive_folders").
		WithArgs(model.EntryKindDirectory).
		WillReturnResult(sqlmock.NewResult(0, 2))

	if err := backfillDriveFolders(context.Background(), database); err != nil {
		t.Fatalf("backfillDriveFolders() error = %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestBackfillDriveEntryFolderIDsScopesEntireTrees(t *testing.T) {
	sqlDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	database, err := gorm.Open(mysql.New(mysql.Config{
		Conn:                      sqlDB,
		SkipInitializeWithVersion: true,
	}), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	mock.ExpectExec("WITH RECURSIVE folder_entries").
		WillReturnResult(sqlmock.NewResult(0, 6))

	if err := backfillDriveEntryFolderIDs(context.Background(), database); err != nil {
		t.Fatalf("backfillDriveEntryFolderIDs() error = %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
