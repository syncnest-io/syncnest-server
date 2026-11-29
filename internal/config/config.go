package config

import (
	"errors"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/caarlos0/env/v8"
	"github.com/pelletier/go-toml/v2"
	"github.com/samber/do/v2"
)

const envPrefix = "SYNCNEST_"

type Config struct {
	Admin    Endpoint `toml:"admin" envPrefix:"ADMIN_"`
	Desktop  Endpoint `toml:"desktop" envPrefix:"DESKTOP_"`
	Auth     Auth     `toml:"auth" envPrefix:"AUTH_"`
	Database Database `toml:"database" envPrefix:"DATABASE_"`
	Redis    Redis    `toml:"redis" envPrefix:"REDIS_"`
	Server   Server   `toml:"server" envPrefix:"SERVER_"`
	Log      Log      `toml:"log" envPrefix:"LOG_"`
}

type Endpoint struct {
	Host           string   `toml:"host" env:"HOST"`
	Port           int      `toml:"port" env:"PORT"`
	AllowedOrigins []string `toml:"allowed_origins" env:"ALLOWED_ORIGINS" envSeparator:","`
}

func (e Endpoint) Addr() string {
	return net.JoinHostPort(e.Host, strconv.Itoa(e.Port))
}

type Server struct {
	ShutdownTimeout time.Duration `toml:"-"`
	Shutdown        string        `toml:"shutdown_timeout" env:"SHUTDOWN_TIMEOUT"`
}

type Auth struct {
	Username       string        `toml:"username" env:"USERNAME"`
	Password       string        `toml:"password" env:"PASSWORD"`
	DisplayName    string        `toml:"display_name" env:"DISPLAY_NAME"`
	Session        string        `toml:"session_ttl" env:"SESSION_TTL"`
	SessionTimeout time.Duration `toml:"-"`
}

type Redis struct {
	Addr     string `toml:"addr" env:"ADDR"`
	Username string `toml:"username" env:"USERNAME"`
	Password string `toml:"password" env:"PASSWORD"`
	DB       int    `toml:"db" env:"DB"`
}

type Database struct {
	DSN                     string        `toml:"dsn" env:"DSN"`
	MaxIdleConns            int           `toml:"max_idle_conns" env:"MAX_IDLE_CONNS"`
	MaxOpenConns            int           `toml:"max_open_conns" env:"MAX_OPEN_CONNS"`
	ConnMaxLifetime         string        `toml:"conn_max_lifetime" env:"CONN_MAX_LIFETIME"`
	ConnMaxLifetimeDuration time.Duration `toml:"-"`
}

type Log struct {
	Level string `toml:"level" env:"LEVEL"`
}

func Init(i do.Injector) {
	do.Provide(i, NewDatabaseClient)
	do.Provide(i, NewGormDB)
	do.Provide(i, NewRedisClient)
}

func Load(path string) (Config, error) {
	cfg := Config{
		Admin: Endpoint{
			Host:           "0.0.0.0",
			Port:           8080,
			AllowedOrigins: []string{"http://localhost:3000", "http://localhost:5173"},
		},
		Desktop: Endpoint{Host: "0.0.0.0", Port: 8081},
		Auth: Auth{
			Username:       "admin",
			Password:       "syncnest",
			DisplayName:    "SyncNest Administrator",
			Session:        "24h",
			SessionTimeout: 24 * time.Hour,
		},
		Database: Database{
			DSN:                     "root:syncnest@tcp(127.0.0.1:3306)/syncnest?charset=utf8mb4&parseTime=True&loc=Local",
			MaxIdleConns:            10,
			MaxOpenConns:            100,
			ConnMaxLifetime:         "1h",
			ConnMaxLifetimeDuration: time.Hour,
		},
		Redis: Redis{Addr: "127.0.0.1:6379"},
		Server: Server{
			Shutdown:        "10s",
			ShutdownTimeout: 10 * time.Second,
		},
		Log: Log{Level: "info"},
	}

	if path != "" {
		data, err := os.ReadFile(path)
		if err != nil {
			return Config{}, fmt.Errorf("read config: %w", err)
		}
		if err := toml.Unmarshal(data, &cfg); err != nil {
			return Config{}, fmt.Errorf("decode config: %w", err)
		}
	}

	if err := env.ParseWithOptions(&cfg, env.Options{Prefix: envPrefix}); err != nil {
		return Config{}, fmt.Errorf("parse environment: %w", err)
	}
	if cfg.Server.Shutdown != "" {
		duration, err := time.ParseDuration(cfg.Server.Shutdown)
		if err != nil {
			return Config{}, fmt.Errorf("parse server.shutdown_timeout: %w", err)
		}
		cfg.Server.ShutdownTimeout = duration
	}
	if cfg.Auth.Session != "" {
		duration, err := time.ParseDuration(cfg.Auth.Session)
		if err != nil {
			return Config{}, fmt.Errorf("parse auth.session_ttl: %w", err)
		}
		cfg.Auth.SessionTimeout = duration
	}
	if cfg.Database.ConnMaxLifetime != "" {
		duration, err := time.ParseDuration(cfg.Database.ConnMaxLifetime)
		if err != nil {
			return Config{}, fmt.Errorf("parse database.conn_max_lifetime: %w", err)
		}
		cfg.Database.ConnMaxLifetimeDuration = duration
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func (c Config) Validate() error {
	if err := validateEndpoint("admin", c.Admin); err != nil {
		return err
	}
	if err := validateEndpoint("desktop", c.Desktop); err != nil {
		return err
	}
	if c.Admin.Addr() == c.Desktop.Addr() {
		return errors.New("admin and desktop endpoints must use different addresses")
	}
	if strings.TrimSpace(c.Auth.Username) == "" || c.Auth.Password == "" {
		return errors.New("auth username and password are required")
	}
	if c.Auth.SessionTimeout <= 0 {
		return errors.New("auth.session_ttl must be positive")
	}
	if strings.TrimSpace(c.Database.DSN) == "" {
		return errors.New("database.dsn is required")
	}
	if c.Database.MaxIdleConns < 0 {
		return errors.New("database.max_idle_conns must not be negative")
	}
	if c.Database.MaxOpenConns <= 0 {
		return errors.New("database.max_open_conns must be positive")
	}
	if c.Database.MaxIdleConns > c.Database.MaxOpenConns {
		return errors.New("database.max_idle_conns must not exceed max_open_conns")
	}
	if c.Database.ConnMaxLifetimeDuration < 0 {
		return errors.New("database.conn_max_lifetime must not be negative")
	}
	if strings.TrimSpace(c.Redis.Addr) == "" {
		return errors.New("redis.addr is required")
	}
	if c.Redis.DB < 0 {
		return errors.New("redis.db must not be negative")
	}
	if c.Server.ShutdownTimeout <= 0 {
		return errors.New("server.shutdown_timeout must be positive")
	}
	switch strings.ToLower(c.Log.Level) {
	case "debug", "info", "warn", "error":
	default:
		return fmt.Errorf("unsupported log.level %q", c.Log.Level)
	}
	return nil
}

func validateEndpoint(name string, endpoint Endpoint) error {
	if endpoint.Port < 1 || endpoint.Port > 65535 {
		return fmt.Errorf("%s.port must be between 1 and 65535", name)
	}
	return nil
}
