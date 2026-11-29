package app

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/redis/go-redis/v9"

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
	servers     *server.Group
	redisClient *redis.Client
}

func New(cfg config.Config, build BuildInfo, logger *slog.Logger) (*App, error) {
	startedAt := time.Now()
	desktopService := desktop.New(build.Version)
	redisClient := redis.NewClient(&redis.Options{
		Addr:     cfg.Redis.Addr,
		Username: cfg.Redis.Username,
		Password: cfg.Redis.Password,
		DB:       cfg.Redis.DB,
	})
	pingContext, cancelPing := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelPing()
	if err := redisClient.Ping(pingContext).Err(); err != nil {
		_ = redisClient.Close()
		return nil, fmt.Errorf("connect to redis: %w", err)
	}

	userService, err := userservice.NewService(redisClient, userservice.SeedUser{
		ID:          1,
		Username:    cfg.Auth.Username,
		DisplayName: cfg.Auth.DisplayName,
		Role:        "admin",
	}, cfg.Auth.Password, cfg.Auth.SessionTimeout)
	if err != nil {
		_ = redisClient.Close()
		return nil, fmt.Errorf("initialize user service: %w", err)
	}
	adminService := admin.New(build.Version, startedAt, userService)

	return &App{
		redisClient: redisClient,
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
	defer a.redisClient.Close()
	return a.servers.Run(ctx)
}
