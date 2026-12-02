package app

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/samber/do/v2"

	"github.com/syncnest-io/syncnest-server/internal/config"
	"github.com/syncnest-io/syncnest-server/internal/module/drive"
	driveservice "github.com/syncnest-io/syncnest-server/internal/module/drive/service"
	drivestorage "github.com/syncnest-io/syncnest-server/internal/module/drive/storage"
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

func New(cfg config.Config, build BuildInfo, logger *slog.Logger) (app *App, err error) {
	profile := server.Profile{
		Version:   build.Version,
		StartedAt: time.Now(),
	}
	injector := do.New()
	defer func() {
		if err != nil {
			injector.Shutdown()
			return
		}
	}()
	cfg.Init(injector)
	err = cfg.CheckReady(injector)
	if err != nil {
		return
	}

	// module service
	storage, err := drivestorage.NewLocal(cfg.Storage.Path)
	if err != nil {
		return nil, err
	}
	do.ProvideValue[drive.ObjectStorage](injector, storage)
	driveservice.Init(injector)
	userservice.Init(injector)

	// api service
	admin.Init(injector, profile)
	desktop.Init(injector, profile)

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
