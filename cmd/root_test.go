package main

import (
	"bytes"
	"context"
	"strings"
	"testing"

	drivemodel "github.com/syncnest-io/syncnest-server/internal/module/drive/model"
	"github.com/syncnest-io/syncnest-server/internal/module/user/model"
)

func TestUserAddCommand(t *testing.T) {
	var gotConfigPath string
	var gotParams model.CreateUserParams
	create := func(_ context.Context, configPath string, params model.CreateUserParams) (model.User, error) {
		gotConfigPath = configPath
		gotParams = params
		return model.User{Username: "admin", Role: model.RoleAdmin}, nil
	}
	var stdout, stderr bytes.Buffer
	command := newRootCommandWithCreateUser(create)
	command.SetOut(&stdout)
	command.SetErr(&stderr)
	command.SetArgs([]string{
		"--config", "custom.toml",
		"user", "add",
		"--username", " Admin ",
		"--password", "secret",
		"--display-name", "Administrator",
		"--role", "ADMIN",
	})

	if err := command.ExecuteContext(context.Background()); err != nil {
		t.Fatalf("ExecuteContext() error = %v", err)
	}
	if gotConfigPath != "custom.toml" {
		t.Fatalf("config path = %q", gotConfigPath)
	}
	if gotParams.Username != " Admin " || gotParams.Password != "secret" || gotParams.DisplayName != "Administrator" || gotParams.Role != model.RoleAdmin {
		t.Fatalf("params = %#v", gotParams)
	}
	if got := stdout.String(); got != "created user admin (admin)\n" {
		t.Fatalf("stdout = %q", got)
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q", stderr.String())
	}
}

func TestMigrateTableCommand(t *testing.T) {
	var gotConfigPath string
	migrate := func(_ context.Context, configPath string) error {
		gotConfigPath = configPath
		return nil
	}
	var stdout, stderr bytes.Buffer
	command := newRootCommandWithOperations(nil, migrate)
	command.SetOut(&stdout)
	command.SetErr(&stderr)
	command.SetArgs([]string{"--config", "custom.toml", "migrate", "table"})

	if err := command.ExecuteContext(context.Background()); err != nil {
		t.Fatalf("ExecuteContext() error = %v", err)
	}
	if gotConfigPath != "custom.toml" {
		t.Fatalf("config path = %q", gotConfigPath)
	}
	if got := stdout.String(); got != "migrated database tables\n" {
		t.Fatalf("stdout = %q", got)
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q", stderr.String())
	}
}

func TestMigrationModelsIncludeDriveFoldersAndBlobVariants(t *testing.T) {
	foundFolder := false
	foundBlobVariant := false
	for _, migrationModel := range migrationModels() {
		switch migrationModel.(type) {
		case *drivemodel.Folder:
			foundFolder = true
		case *drivemodel.BlobVariant:
			foundBlobVariant = true
		}
	}
	if !foundFolder || !foundBlobVariant {
		t.Fatalf("migration models = folder %v, blob variant %v", foundFolder, foundBlobVariant)
	}
}

func TestServeCommandRejectsPositionalArguments(t *testing.T) {
	command := newRootCommandWithCreateUser(nil)
	command.SetArgs([]string{"serve", "unexpected"})
	err := command.ExecuteContext(context.Background())
	if err == nil || !strings.Contains(err.Error(), "unknown command") {
		t.Fatalf("ExecuteContext() error = %v, want argument error", err)
	}
}

func TestServerCommandIsNotRegistered(t *testing.T) {
	command := newRootCommandWithCreateUser(nil)
	command.SetArgs([]string{"server"})
	err := command.ExecuteContext(context.Background())
	if err == nil || !strings.Contains(err.Error(), "unknown command") {
		t.Fatalf("ExecuteContext() error = %v, want unknown command", err)
	}
}
