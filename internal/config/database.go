package config

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/samber/do/v2"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

type DatabaseClient struct {
	DB    *gorm.DB
	sqlDB *sql.DB
}

func NewDatabaseClient(i do.Injector) (*DatabaseClient, error) {
	cfg := do.MustInvoke[Config](i)
	dialector := mysql.New(mysql.Config{
		DSN:                       cfg.Database.DSN,
		SkipInitializeWithVersion: true,
	})
	return newDatabaseClient(cfg.Database, dialector)
}

func NewGormDB(i do.Injector) (*gorm.DB, error) {
	client, err := do.Invoke[*DatabaseClient](i)
	if err != nil {
		return nil, err
	}
	return client.DB, nil
}

func newDatabaseClient(cfg Database, dialector gorm.Dialector) (*DatabaseClient, error) {
	dbConn, err := gorm.Open(dialector, &gorm.Config{DisableAutomaticPing: true})
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	sqlDB, err := dbConn.DB()
	if err != nil {
		return nil, fmt.Errorf("get database connection pool: %w", err)
	}
	sqlDB.SetMaxIdleConns(cfg.MaxIdleConns)
	sqlDB.SetMaxOpenConns(cfg.MaxOpenConns)
	sqlDB.SetConnMaxLifetime(cfg.ConnMaxLifetimeDuration)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := sqlDB.PingContext(ctx); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("connect to database: %w", err)
	}
	return &DatabaseClient{DB: dbConn, sqlDB: sqlDB}, nil
}

func (c *DatabaseClient) Shutdown() error {
	return c.sqlDB.Close()
}
