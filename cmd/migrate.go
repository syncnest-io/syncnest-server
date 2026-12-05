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
	if err := migrateLegacyDriveFolderRoots(ctx, database); err != nil {
		return fmt.Errorf("migrate drive folder roots: %w", err)
	}
	if err := database.WithContext(ctx).AutoMigrate(migrationModels()...); err != nil {
		return fmt.Errorf("migrate database tables: %w", err)
	}
	return nil
}

func migrateLegacyDriveFolderRoots(ctx context.Context, database *gorm.DB) error {
	migrator := database.WithContext(ctx).Migrator()
	if !migrator.HasTable("drive_folders") || !migrator.HasColumn("drive_folders", "entry_id") {
		return nil
	}
	for _, field := range []string{"Name", "Revision", "ClientUpdatedAt"} {
		if !migrator.HasColumn(&drivemodel.Folder{}, field) {
			if err := migrator.AddColumn(&drivemodel.Folder{}, field); err != nil {
				return fmt.Errorf("add folder %s column: %w", field, err)
			}
		}
	}
	if migrator.HasIndex(&drivemodel.Entry{}, "uk_drive_entries_name") {
		if err := migrator.DropIndex(&drivemodel.Entry{}, "uk_drive_entries_name"); err != nil {
			return fmt.Errorf("drop legacy entry name index: %w", err)
		}
	}
	if err := migrateLegacyDriveFolderData(ctx, database); err != nil {
		return err
	}
	if migrator.HasIndex(&drivemodel.Folder{}, "uk_drive_folders_entry") {
		if err := migrator.DropIndex(&drivemodel.Folder{}, "uk_drive_folders_entry"); err != nil {
			return fmt.Errorf("drop legacy folder entry index: %w", err)
		}
	}
	if err := migrator.DropColumn("drive_folders", "entry_id"); err != nil {
		return fmt.Errorf("drop folder entry ID: %w", err)
	}
	return nil
}

func migrateLegacyDriveFolderData(ctx context.Context, database *gorm.DB) error {
	if err := database.WithContext(ctx).Exec(`
		UPDATE drive_folders AS drive_folder
		INNER JOIN drive_entries AS root_entry ON root_entry.id = drive_folder.entry_id
		SET drive_folder.name = root_entry.name,
			drive_folder.revision = root_entry.revision,
			drive_folder.client_updated_at = root_entry.client_updated_at,
			drive_folder.created_at = root_entry.created_at,
			drive_folder.updated_at = root_entry.updated_at`).Error; err != nil {
		return fmt.Errorf("copy root metadata: %w", err)
	}
	if err := database.WithContext(ctx).Exec(`
		WITH RECURSIVE folder_entries AS (
			SELECT drive_folder.entry_id AS folder_id, drive_folder.entry_id AS entry_id
			FROM drive_folders AS drive_folder
			UNION ALL
			SELECT folder_entries.folder_id, child.id
			FROM drive_entries AS child
			INNER JOIN folder_entries ON child.parent_id = folder_entries.entry_id
		)
		UPDATE drive_entries AS drive_entry
		INNER JOIN folder_entries ON folder_entries.entry_id = drive_entry.id
		SET drive_entry.folder_id = folder_entries.folder_id
		WHERE drive_entry.folder_id <> folder_entries.folder_id`).Error; err != nil {
		return fmt.Errorf("backfill entry folder IDs: %w", err)
	}
	if err := database.WithContext(ctx).Exec(`
		UPDATE drive_entries AS drive_entry
		INNER JOIN drive_folders AS drive_folder ON drive_entry.parent_id = drive_folder.entry_id
		SET drive_entry.parent_id = 0`).Error; err != nil {
		return fmt.Errorf("reparent direct children: %w", err)
	}
	// Preserve the desktop's stored root Entry ID by making it the Folder's new
	// primary key. The temporary high-bit range prevents collisions between old
	// Folder IDs and target Entry IDs; IDs are otherwise restricted to int64.
	if err := database.WithContext(ctx).Exec(`
		UPDATE drive_folders
		SET id = entry_id
		WHERE id > 9223372036854775807`).Error; err != nil {
		return fmt.Errorf("recover interrupted folder ID migration: %w", err)
	}
	if err := database.WithContext(ctx).Exec(`
		UPDATE drive_folders
		SET id = id + 9223372036854775808`).Error; err != nil {
		return fmt.Errorf("stage folder IDs: %w", err)
	}
	if err := database.WithContext(ctx).Exec(`
		UPDATE drive_folders
		SET id = entry_id`).Error; err != nil {
		return fmt.Errorf("promote root entry IDs to folder IDs: %w", err)
	}
	if err := database.WithContext(ctx).Exec(`ALTER TABLE drive_folders AUTO_INCREMENT = 1`).Error; err != nil {
		return fmt.Errorf("reset folder ID sequence: %w", err)
	}
	if err := database.WithContext(ctx).Exec(`
		DELETE root_entry
		FROM drive_entries AS root_entry
		INNER JOIN drive_folders AS drive_folder ON drive_folder.entry_id = root_entry.id`).Error; err != nil {
		return fmt.Errorf("delete legacy root entries: %w", err)
	}
	return nil
}

func migrationModels() []any {
	return []any{
		&usermodel.User{},
		&usermodel.Session{},
		&drivemodel.Blob{},
		&drivemodel.Entry{},
		&drivemodel.EntryChange{},
		&drivemodel.Folder{},
		&drivemodel.UploadSession{},
		&drivemodel.UploadPart{},
	}
}
