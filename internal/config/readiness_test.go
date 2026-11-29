package config

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/samber/do/v2"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

func TestCheckReadyRunsChecksInParallel(t *testing.T) {
	sqlDB, mock, err := sqlmock.New(sqlmock.MonitorPingsOption(true))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	dbConn, err := gorm.Open(mysql.New(mysql.Config{
		Conn:                      sqlDB,
		SkipInitializeWithVersion: true,
	}), &gorm.Config{DisableAutomaticPing: true})
	if err != nil {
		t.Fatal(err)
	}
	mock.ExpectPing()

	redisServer := miniredis.RunT(t)
	redisClient := redis.NewClient(&redis.Options{Addr: redisServer.Addr()})
	t.Cleanup(func() { _ = redisClient.Close() })

	started := make(chan struct{}, 2)
	release := make(chan struct{})
	var releaseOnce sync.Once
	releaseChecks := func() { releaseOnce.Do(func() { close(release) }) }
	t.Cleanup(releaseChecks)

	injector := do.New()
	do.Provide(injector, func(do.Injector) (*gorm.DB, error) {
		started <- struct{}{}
		<-release
		return dbConn, nil
	})
	do.Provide(injector, func(do.Injector) (*redis.Client, error) {
		started <- struct{}{}
		<-release
		return redisClient, nil
	})

	done := make(chan error, 1)
	go func() { done <- (Config{}).CheckReady(injector) }()
	for range 2 {
		select {
		case <-started:
		case <-time.After(time.Second):
			t.Fatal("readiness checks did not start in parallel")
		}
	}
	releaseChecks()
	if err := <-done; err != nil {
		t.Fatalf("CheckReady() error = %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestCheckReadyReturnsFirstError(t *testing.T) {
	databaseErr := errors.New("database unavailable")
	redisErr := errors.New("redis unavailable")
	injector := do.New()
	do.Provide(injector, func(do.Injector) (*gorm.DB, error) {
		return nil, databaseErr
	})
	do.Provide(injector, func(do.Injector) (*redis.Client, error) {
		return nil, redisErr
	})

	err := (Config{}).CheckReady(injector)
	if !errors.Is(err, databaseErr) && !errors.Is(err, redisErr) {
		t.Fatalf("CheckReady() error = %v, want first readiness error", err)
	}
}
