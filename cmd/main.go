package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/samber/do/v2"
	"github.com/spf13/cobra"

	"github.com/syncnest-io/syncnest-server/internal/app"
	"github.com/syncnest-io/syncnest-server/internal/config"
	"github.com/syncnest-io/syncnest-server/internal/module/user"
	userdao "github.com/syncnest-io/syncnest-server/internal/module/user/dao"
	"github.com/syncnest-io/syncnest-server/internal/module/user/model"
	userservice "github.com/syncnest-io/syncnest-server/internal/module/user/service"
)

var (
	version   = "unknown"
	buildTime = "unknown"
	gitCommit = "unknown"
)

type commandOptions struct {
	configPath string
}

type createUserFunc func(context.Context, string, model.CreateUserParams) (model.User, error)

type migrateTablesFunc func(context.Context, string) error

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := newRootCommand().ExecuteContext(ctx); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func newRootCommand() *cobra.Command {
	return newRootCommandWithOperations(createUser, migrateTables)
}

func newRootCommandWithCreateUser(create createUserFunc) *cobra.Command {
	return newRootCommandWithOperations(create, migrateTables)
}

func newRootCommandWithOperations(create createUserFunc, migrate migrateTablesFunc) *cobra.Command {
	options := &commandOptions{}
	command := &cobra.Command{
		Use:           "syncnest",
		Short:         "SyncNest server and administration tools",
		SilenceErrors: true,
		SilenceUsage:  true,
	}
	command.SetOut(os.Stdout)
	command.SetErr(os.Stderr)
	command.PersistentFlags().StringVar(&options.configPath, "config", "configs/config.toml", "path to the TOML configuration file")
	command.AddCommand(
		newServeCommand(options),
		newMigrateCommand(options, migrate),
		newUserCommand(options, create),
	)
	return command
}

func newServeCommand(options *commandOptions) *cobra.Command {
	return &cobra.Command{
		Use:   "serve",
		Short: "Start the SyncNest server",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runServe(cmd.Context(), options.configPath, cmd.OutOrStdout())
		},
	}
}

func runServe(ctx context.Context, configPath string, stdout io.Writer) error {
	cfg, err := config.Load(configPath)
	if err != nil {
		return err
	}
	logger := newLogger(stdout, cfg.Log.Level)
	logger.Debug("config info", "config", cfg)
	logger.Info("starting syncnest",
		"version", version,
		"build_time", buildTime,
		"git_commit", gitCommit,
	)

	application, err := app.New(cfg, app.BuildInfo{
		Version:   version,
		BuildTime: buildTime,
		GitCommit: gitCommit,
	}, logger)
	if err != nil {
		return err
	}
	return application.Run(ctx)
}

func newUserCommand(options *commandOptions, create createUserFunc) *cobra.Command {
	command := &cobra.Command{
		Use:   "user",
		Short: "Manage users",
	}
	command.AddCommand(newUserAddCommand(options, create))
	return command
}

func newUserAddCommand(options *commandOptions, create createUserFunc) *cobra.Command {
	params := model.CreateUserParams{Role: model.RoleUser}
	var role string
	command := &cobra.Command{
		Use:   "add",
		Short: "Create a user",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			params.Role = model.Role(strings.ToLower(strings.TrimSpace(role)))
			created, err := create(cmd.Context(), options.configPath, params)
			if err != nil {
				return err
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "created user %s (%s)\n", created.Username, created.Role)
			return err
		},
	}
	command.Flags().StringVar(&params.Username, "username", "", "login username")
	command.Flags().StringVar(&params.Password, "password", "", "login password")
	command.Flags().StringVar(&params.DisplayName, "display-name", "", "display name (defaults to username)")
	command.Flags().StringVar(&role, "role", string(model.RoleUser), "user role: admin or user")
	_ = command.MarkFlagRequired("username")
	_ = command.MarkFlagRequired("password")
	return command
}

func createUser(ctx context.Context, configPath string, params model.CreateUserParams) (created model.User, err error) {
	cfg, err := config.Load(configPath)
	if err != nil {
		return model.User{}, err
	}
	injector := do.New()
	defer func() {
		shutdownReport := injector.Shutdown()
		if len(shutdownReport.Errors) != 0 {
			err = errors.Join(err, shutdownReport)
		}
	}()

	cfg.Init(injector)
	userdao.Init(injector)
	users, err := do.Invoke[user.UserDAO](injector)
	if err != nil {
		return model.User{}, fmt.Errorf("initialize user DAO: %w", err)
	}
	service, err := userservice.NewWithUserDAO(users)
	if err != nil {
		return model.User{}, fmt.Errorf("initialize user service: %w", err)
	}
	return service.Create(ctx, params)
}

func newLogger(output io.Writer, level string) *slog.Logger {
	var slogLevel slog.Level
	switch strings.ToLower(level) {
	case "debug":
		slogLevel = slog.LevelDebug
	case "warn":
		slogLevel = slog.LevelWarn
	case "error":
		slogLevel = slog.LevelError
	default:
		slogLevel = slog.LevelInfo
	}
	return slog.New(slog.NewJSONHandler(output, &slog.HandlerOptions{Level: slogLevel}))
}
