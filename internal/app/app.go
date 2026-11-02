package app

import (
	"context"
	"log/slog"
	"time"

	"github.com/syncnest-io/syncnest-server/internal/config"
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
	servers *server.Group
}

func New(cfg config.Config, build BuildInfo, logger *slog.Logger) *App {
	startedAt := time.Now()
	adminService := admin.New(build.Version, startedAt)
	desktopService := desktop.New(build.Version)

	return &App{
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
	}
}

func (a *App) Run(ctx context.Context) error {
	return a.servers.Run(ctx)
}
