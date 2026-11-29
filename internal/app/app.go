package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/samber/do/v2"

	"github.com/syncnest-io/syncnest-server/internal/config"
	userservice "github.com/syncnest-io/syncnest-server/internal/module/user/service"
	"github.com/syncnest-io/syncnest-server/internal/server"
	"github.com/syncnest-io/syncnest-server/internal/transport/admin"
	"github.com/syncnest-io/syncnest-server/internal/transport/desktop"
)

type BuildInfo struct {
	Version   string
	BuildTime string
	GitCommit string
}

type App struct {
	servers  *server.Group
	injector do.Injector
}

func New(cfg config.Config, build BuildInfo, logger *slog.Logger) (*App, error) {
	startedAt := time.Now()
	desktopService := desktop.New(build.Version)
	injector := do.New()
	do.ProvideValue(injector, cfg)
	config.Init(injector)
	redisClient, err := do.Invoke[*config.RedisClient](injector)
	if err != nil {
		return nil, fmt.Errorf("initialize redis: %w", err)
	}

	userService, err := userservice.NewService(redisClient.Client, userservice.SeedUser{
		ID:          1,
		Username:    cfg.Auth.Username,
		DisplayName: cfg.Auth.DisplayName,
		Role:        "admin",
	}, cfg.Auth.Password, cfg.Auth.SessionTimeout)
	if err != nil {
		injector.Shutdown()
		return nil, fmt.Errorf("initialize user service: %w", err)
	}
	adminService := admin.New(build.Version, startedAt, userService)

	return &App{
		injector: injector,
		servers: server.NewGroup([]server.Endpoint{
			{
				Name:    "admin",
				Addr:    cfg.Admin.Addr(),
				Handler: server.NewAdminHandler(adminService, cfg.Admin.AllowedOrigins, logger.With("server", "admin")),
			},
			{
				Name:    "desktop",
				Addr:    cfg.Desktop.Addr(),
				Handler: server.NewDesktopHandler(desktopService, logger.With("server", "desktop")),
			},
		}, cfg.Server.ShutdownTimeout, logger),
	}, nil
}

func (a *App) Run(ctx context.Context) error {
	runErr := a.servers.Run(ctx)
	shutdownReport := a.injector.Shutdown()
	if len(shutdownReport.Errors) == 0 {
		return runErr
	}
	return errors.Join(runErr, shutdownReport)
}
