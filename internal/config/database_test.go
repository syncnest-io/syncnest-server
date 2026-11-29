package config

import (
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"gorm.io/driver/mysql"
)

func TestDatabaseClientLifecycle(t *testing.T) {
	sqlDB, mock, err := sqlmock.New(sqlmock.MonitorPingsOption(true))
	if err != nil {
		t.Fatal(err)
	}
	mock.ExpectPing()

	client, err := newDatabaseClient(Database{
		MaxIdleConns:            3,
		MaxOpenConns:            7,
		ConnMaxLifetimeDuration: 30 * time.Minute,
	}, mysql.New(mysql.Config{
		Conn:                      sqlDB,
		SkipInitializeWithVersion: true,
	}))
	if err != nil {
		t.Fatalf("newDatabaseClient() error = %v", err)
	}
	stats := client.sqlDB.Stats()
	if stats.MaxOpenConnections != 7 {
		t.Fatalf("MaxOpenConnections = %d, want 7", stats.MaxOpenConnections)
	}

	mock.ExpectClose()
	if err := client.Shutdown(); err != nil {
		t.Fatalf("Shutdown() error = %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
