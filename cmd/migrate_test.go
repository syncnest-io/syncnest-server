package main

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

func TestMigrateLegacyDriveFolderDataPromotesFoldersAndRemovesRootEntries(t *testing.T) {
	sqlDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	database, err := gorm.Open(mysql.New(mysql.Config{
		Conn: sqlDB, SkipInitializeWithVersion: true,
	}), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}

	mock.ExpectExec("UPDATE drive_folders AS drive_folder").WillReturnResult(sqlmock.NewResult(0, 2))
	mock.ExpectExec("WITH RECURSIVE folder_entries").WillReturnResult(sqlmock.NewResult(0, 6))
	mock.ExpectExec("UPDATE drive_entries AS drive_entry").WillReturnResult(sqlmock.NewResult(0, 4))
	mock.ExpectExec("UPDATE drive_folders").WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectExec("UPDATE drive_folders").WillReturnResult(sqlmock.NewResult(0, 2))
	mock.ExpectExec("UPDATE drive_folders").WillReturnResult(sqlmock.NewResult(0, 2))
	mock.ExpectExec("ALTER TABLE drive_folders AUTO_INCREMENT").WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectExec("DELETE root_entry").WillReturnResult(sqlmock.NewResult(0, 2))

	if err := migrateLegacyDriveFolderData(context.Background(), database); err != nil {
		t.Fatalf("migrateLegacyDriveFolderData() error = %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestMigrationModelsIncludeDriveFolder(t *testing.T) {
	for _, candidate := range migrationModels() {
		if _, ok := candidate.(interface{ TableName() string }); ok {
			if candidate.(interface{ TableName() string }).TableName() == "drive_folders" {
				return
			}
		}
	}
	t.Fatal("drive_folders model is missing")
}
