package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/samber/do/v2"
	"gorm.io/gorm"

	"github.com/syncnest-io/syncnest-server/internal/config"
	driveservice "github.com/syncnest-io/syncnest-server/internal/module/drive/service"
	userservice "github.com/syncnest-io/syncnest-server/internal/module/user/service"
	"github.com/syncnest-io/syncnest-server/internal/server"
	"github.com/syncnest-io/syncnest-server/internal/transport/admin"
	"github.com/syncnest-io/syncnest-server/internal/transport/desktop"
	syncnestv1 "github.com/syncnest-io/syncnest-server/pkg/proto/v1"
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
	injector := do.New()
	do.ProvideValue(injector, cfg)
	config.Init(injector)
	driveservice.Init(injector)
	userservice.Init(injector)
	admin.Init(injector)
	desktop.Init(injector)
	if _, err := do.Invoke[*gorm.DB](injector); err != nil {
		injector.Shutdown()
		return nil, fmt.Errorf("initialize database: %w", err)
	}
	redisClient, err := do.Invoke[*config.RedisClient](injector)
	if err != nil {
		injector.Shutdown()
		return nil, fmt.Errorf("initialize redis: %w", err)
	}

	do.ProvideValue(injector, userservice.Dependencies{
		Redis: redisClient.Client,
		Seed: userservice.SeedUser{
			ID:          1,
			Username:    cfg.Auth.Username,
			DisplayName: cfg.Auth.DisplayName,
			Role:        "admin",
		},
		Password:   cfg.Auth.Password,
		SessionTTL: cfg.Auth.SessionTimeout,
	})
	do.ProvideValue(injector, admin.Dependencies{Version: build.Version, StartedAt: startedAt})
	do.ProvideValue(injector, desktop.Dependencies{Version: build.Version})
	if _, err := do.Invoke[syncnestv1.AdminServiceHandler](injector); err != nil {
		injector.Shutdown()
		return nil, fmt.Errorf("initialize admin transport: %w", err)
	}
	if _, err := do.Invoke[syncnestv1.DesktopServiceHandler](injector); err != nil {
		injector.Shutdown()
		return nil, fmt.Errorf("initialize desktop transport: %w", err)
	}

	return &App{
		injector: injector,
		servers: server.NewGroup([]server.Endpoint{
			{
				Name:    "admin",
				Addr:    cfg.Admin.Addr(),
				Handler: server.NewAdminHandler(injector, cfg.Admin.AllowedOrigins, logger.With("server", "admin")),
			},
			{
				Name:    "desktop",
				Addr:    cfg.Desktop.Addr(),
				Handler: server.NewDesktopHandler(injector, logger.With("server", "desktop")),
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
