package main

import (
	"context"
	"errors"
	"fmt"

	"github.com/samber/do/v2"
	"github.com/spf13/cobra"
	"gorm.io/gorm"

	"github.com/syncnest-io/syncnest-server/internal/config"
	drivemodel "github.com/syncnest-io/syncnest-server/internal/module/drive/model"
	usermodel "github.com/syncnest-io/syncnest-server/internal/module/user/model"
)

func newMigrateCommand(options *commandOptions, migrate migrateTablesFunc) *cobra.Command {
	command := &cobra.Command{
		Use:   "migrate",
		Short: "Run database migrations",
	}
	command.AddCommand(newMigrateTableCommand(options, migrate))
	return command
}

func newMigrateTableCommand(options *commandOptions, migrate migrateTablesFunc) *cobra.Command {
	return &cobra.Command{
		Use:   "table",
		Short: "Create or update database tables",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := migrate(cmd.Context(), options.configPath); err != nil {
				return err
			}
			_, err := fmt.Fprintln(cmd.OutOrStdout(), "migrated database tables")
			return err
		},
	}
}

func migrateTables(ctx context.Context, configPath string) (err error) {
	cfg, err := config.Load(configPath)
	if err != nil {
		return err
	}

	injector := do.New()
	defer func() {
		shutdownReport := injector.Shutdown()
		if len(shutdownReport.Errors) != 0 {
			err = errors.Join(err, shutdownReport)
		}
	}()

	cfg.Init(injector)
	database, err := do.Invoke[*gorm.DB](injector)
	if err != nil {
		return fmt.Errorf("initialize database: %w", err)
	}
	if err := database.WithContext(ctx).AutoMigrate(migrationModels()...); err != nil {
		return fmt.Errorf("migrate database tables: %w", err)
	}
	return nil
}

func migrationModels() []any {
	return []any{
		&usermodel.User{},
		&usermodel.UserPolicy{},
		&usermodel.Session{},
		&drivemodel.Blob{},
		&drivemodel.BlobVariant{},
		&drivemodel.Entry{},
		&drivemodel.EntryChange{},
		&drivemodel.Folder{},
		&drivemodel.UploadSession{},
		&drivemodel.UploadPart{},
	}
}
