package config

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/caarlos0/env/v8"
	"github.com/go-sql-driver/mysql"
	"github.com/pelletier/go-toml/v2"
	"github.com/samber/do/v2"
	"github.com/subosito/gotenv"
	"golang.org/x/sync/errgroup"
)

const envPrefix = "SYNCNEST_"

type Config struct {
	Admin    Endpoint `toml:"admin" envPrefix:"ADMIN_"`
	Desktop  Endpoint `toml:"desktop" envPrefix:"DESKTOP_"`
	Web      Web      `toml:"web" envPrefix:"WEB_"`
	Auth     Auth     `toml:"auth" envPrefix:"AUTH_"`
	Database Database `toml:"database" envPrefix:"DATABASE_"`
	Storage  Storage  `toml:"storage" envPrefix:"STORAGE_"`
	Redis    Redis    `toml:"redis" envPrefix:"REDIS_"`
	Server   Server   `toml:"server" envPrefix:"SERVER_"`
	Log      Log      `toml:"log" envPrefix:"LOG_"`
}

type Web struct {
	StaticDir string `toml:"static_dir" env:"STATIC_DIR"`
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
	JWTSecret string `toml:"jwt_secret" env:"JWT_SECRET" json:"-"`
}

type Redis struct {
	Addr     string `toml:"addr" env:"ADDR"`
	Username string `toml:"username" env:"USERNAME"`
	Password string `toml:"password" env:"PASSWORD" json:"-"`
	DB       int    `toml:"db" env:"DB"`
}

type Database struct {
	Host                    string        `toml:"host" env:"HOST"`
	Port                    int           `toml:"port" env:"PORT"`
	Username                string        `toml:"username" env:"USERNAME"`
	Password                string        `toml:"password" env:"PASSWORD" json:"-"`
	Name                    string        `toml:"name" env:"NAME"`
	MaxIdleConns            int           `toml:"max_idle_conns" env:"MAX_IDLE_CONNS"`
	MaxOpenConns            int           `toml:"max_open_conns" env:"MAX_OPEN_CONNS"`
	ConnMaxLifetime         string        `toml:"conn_max_lifetime" env:"CONN_MAX_LIFETIME"`
	ConnMaxLifetimeDuration time.Duration `toml:"-"`
}

// DSN builds the MySQL connection string from the configured fields.
func (d Database) DSN() string {
	dsn := mysql.NewConfig()
	dsn.User = d.Username
	dsn.Passwd = d.Password
	dsn.Net = "tcp"
	dsn.Addr = net.JoinHostPort(d.Host, strconv.Itoa(d.Port))
	dsn.DBName = d.Name
	dsn.ParseTime = true
	dsn.Loc = time.Local
	dsn.Params = map[string]string{"charset": "utf8mb4"}
	return dsn.FormatDSN()
}

type Storage struct {
	Path string `toml:"path" env:"PATH"`
}

type Log struct {
	Level string `toml:"level" env:"LEVEL"`
}

// Init 依赖注册
func (c Config) Init(i do.Injector) {
	do.ProvideValue(i, c)
	do.Provide(i, NewDatabaseClient)
	do.Provide(i, NewGormDB)
	do.Provide(i, NewCacheClient)
	do.Provide(i, NewRedis)
	do.Provide(i, NewObjectStorage)
}

// CheckReady 检查数据库、Redis连接
func (c Config) CheckReady(i do.Injector) error {
	group, ctx := errgroup.WithContext(context.Background())
	group.Go(func() error {
		return checkDatabaseReady(ctx, i)
	})
	group.Go(func() error {
		return checkRedisReady(ctx, i)
	})
	return group.Wait()
}

func Load(path string) (Config, error) {
	return load(path, ".env")
}

func load(path, dotenvPath string) (Config, error) {
	if strings.TrimSpace(path) == "" {
		return Config{}, errors.New("config path is required")
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("read config: %w", err)
	}
	var cfg Config
	if err := toml.Unmarshal(data, &cfg); err != nil {
		return Config{}, fmt.Errorf("decode config: %w", err)
	}

	environment, err := loadEnvironment(dotenvPath)
	if err != nil {
		return Config{}, err
	}
	if err := env.ParseWithOptions(&cfg, env.Options{Prefix: envPrefix, Environment: environment}); err != nil {
		return Config{}, fmt.Errorf("parse environment: %w", err)
	}
	if cfg.Server.Shutdown != "" {
		duration, err := time.ParseDuration(cfg.Server.Shutdown)
		if err != nil {
			return Config{}, fmt.Errorf("parse server.shutdown_timeout: %w", err)
		}
		cfg.Server.ShutdownTimeout = duration
	}
	if cfg.Database.ConnMaxLifetime != "" {
		duration, err := time.ParseDuration(cfg.Database.ConnMaxLifetime)
		if err != nil {
			return Config{}, fmt.Errorf("parse database.conn_max_lifetime: %w", err)
		}
		cfg.Database.ConnMaxLifetimeDuration = duration
	}
	if strings.TrimSpace(cfg.Storage.Path) == "" {
		cfg.Storage.Path = "data/storage"
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func loadEnvironment(dotenvPath string) (map[string]string, error) {
	environment := make(map[string]string)
	dotenv, err := gotenv.Read(dotenvPath)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("load dotenv: %w", err)
	}
	maps.Copy(environment, dotenv)
	for _, item := range os.Environ() {
		key, value, ok := strings.Cut(item, "=")
		if ok {
			environment[key] = value
		}
	}
	return environment, nil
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
	if len(c.Auth.JWTSecret) < 32 {
		return errors.New("auth.jwt_secret must be at least 32 bytes")
	}
	if strings.TrimSpace(c.Database.Host) == "" {
		return errors.New("database.host is required")
	}
	if c.Database.Port < 1 || c.Database.Port > 65535 {
		return errors.New("database.port must be between 1 and 65535")
	}
	if strings.TrimSpace(c.Database.Username) == "" {
		return errors.New("database.username is required")
	}
	if strings.TrimSpace(c.Database.Name) == "" {
		return errors.New("database.name is required")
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
