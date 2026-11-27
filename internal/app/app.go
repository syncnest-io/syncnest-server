package app

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/syncnest-io/syncnest-server/internal/config"
	"github.com/syncnest-io/syncnest-server/internal/module/user"
	"github.com/syncnest-io/syncnest-server/internal/server"
	"github.com/syncnest-io/syncnest-server/internal/transport/admin"
	"github.com/syncnest-io/syncnest-server/internal/transport/desktop"
	webtransport "github.com/syncnest-io/syncnest-server/internal/transport/web"
)

type BuildInfo struct {
	Version   string
	BuildTime string
	GitCommit string
}

type App struct {
	servers *server.Group
}

func New(cfg config.Config, build BuildInfo, logger *slog.Logger) (*App, error) {
	startedAt := time.Now()
	adminService := admin.New(build.Version, startedAt)
	desktopService := desktop.New(build.Version)
	userService, err := user.NewMemoryService(user.User{
		ID:          "1",
		Username:    cfg.Auth.Username,
		DisplayName: cfg.Auth.DisplayName,
		Role:        "admin",
	}, cfg.Auth.Password, cfg.Auth.SessionTimeout)
	if err != nil {
		return nil, fmt.Errorf("initialize user service: %w", err)
	}
	authHandler := webtransport.NewAuthHandler(userService)

	return &App{
		servers: server.NewGroup([]server.Endpoint{
			{
				Name:    "admin",
				Addr:    cfg.Admin.Addr(),
				Handler: server.NewAdminHandler(adminService, authHandler, cfg.Admin.AllowedOrigins, logger.With("server", "admin")),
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
	return a.servers.Run(ctx)
}
