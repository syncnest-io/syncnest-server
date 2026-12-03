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
	if err := backfillDriveFolders(ctx, database); err != nil {
		return fmt.Errorf("backfill drive folders: %w", err)
	}
	if err := backfillDriveEntryFolderIDs(ctx, database); err != nil {
		return fmt.Errorf("backfill drive entry folder IDs: %w", err)
	}
	return nil
}

func backfillDriveEntryFolderIDs(ctx context.Context, database *gorm.DB) error {
	return database.WithContext(ctx).Exec(`
		WITH RECURSIVE folder_entries AS (
			SELECT drive_folder.id AS folder_id, drive_folder.entry_id AS entry_id
			FROM drive_folders AS drive_folder
			UNION ALL
			SELECT folder_entries.folder_id, child.id
			FROM drive_entries AS child
			INNER JOIN folder_entries ON child.parent_id = folder_entries.entry_id
		)
		UPDATE drive_entries AS drive_entry
		INNER JOIN folder_entries ON folder_entries.entry_id = drive_entry.id
		SET drive_entry.folder_id = folder_entries.folder_id
		WHERE drive_entry.folder_id <> folder_entries.folder_id`).Error
}

func backfillDriveFolders(ctx context.Context, database *gorm.DB) error {
	return database.WithContext(ctx).Exec(`
		INSERT INTO drive_folders (owner_id, entry_id, created_at, updated_at)
		SELECT drive_entry.owner_id, drive_entry.id, drive_entry.created_at, drive_entry.updated_at
		FROM drive_entries AS drive_entry
		LEFT JOIN drive_folders AS drive_folder ON drive_folder.entry_id = drive_entry.id
		WHERE drive_entry.parent_id = 0
		  AND drive_entry.kind = ?
		  AND drive_folder.id IS NULL`, drivemodel.EntryKindDirectory).Error
}

func migrationModels() []any {
	return []any{
		&usermodel.User{},
		&usermodel.Session{},
		&drivemodel.Blob{},
		&drivemodel.Entry{},
		&drivemodel.Folder{},
		&drivemodel.UploadSession{},
		&drivemodel.UploadPart{},
	}
}
