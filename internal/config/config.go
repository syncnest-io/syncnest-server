package config

import (
	"errors"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/pelletier/go-toml/v2"
)

const envPrefix = "SYNCNEST_"

type Config struct {
	Admin   Endpoint `toml:"admin"`
	Desktop Endpoint `toml:"desktop"`
	Auth    Auth     `toml:"auth"`
	Redis   Redis    `toml:"redis"`
	Server  Server   `toml:"server"`
	Log     Log      `toml:"log"`
}

type Endpoint struct {
	Host           string   `toml:"host"`
	Port           int      `toml:"port"`
	AllowedOrigins []string `toml:"allowed_origins"`
}

func (e Endpoint) Addr() string {
	return net.JoinHostPort(e.Host, strconv.Itoa(e.Port))
}

type Server struct {
	ShutdownTimeout time.Duration `toml:"-"`
	Shutdown        string        `toml:"shutdown_timeout"`
}

type Auth struct {
	Username       string        `toml:"username"`
	Password       string        `toml:"password"`
	DisplayName    string        `toml:"display_name"`
	Session        string        `toml:"session_ttl"`
	SessionTimeout time.Duration `toml:"-"`
}

type Redis struct {
	Addr     string `toml:"addr"`
	Username string `toml:"username"`
	Password string `toml:"password"`
	DB       int    `toml:"db"`
}

type Log struct {
	Level string `toml:"level"`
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

	if err := applyEnvironment(&cfg); err != nil {
		return Config{}, err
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

func applyEnvironment(cfg *Config) error {
	var err error
	if cfg.Admin.Host, err = envString("ADMIN_HOST", cfg.Admin.Host); err != nil {
		return err
	}
	if cfg.Admin.Port, err = envInt("ADMIN_PORT", cfg.Admin.Port); err != nil {
		return err
	}
	if cfg.Admin.AllowedOrigins, err = envStrings("ADMIN_ALLOWED_ORIGINS", cfg.Admin.AllowedOrigins); err != nil {
		return err
	}
	if cfg.Desktop.Host, err = envString("DESKTOP_HOST", cfg.Desktop.Host); err != nil {
		return err
	}
	if cfg.Desktop.Port, err = envInt("DESKTOP_PORT", cfg.Desktop.Port); err != nil {
		return err
	}
	if cfg.Auth.Username, err = envString("AUTH_USERNAME", cfg.Auth.Username); err != nil {
		return err
	}
	if cfg.Auth.Password, err = envString("AUTH_PASSWORD", cfg.Auth.Password); err != nil {
		return err
	}
	if cfg.Auth.DisplayName, err = envString("AUTH_DISPLAY_NAME", cfg.Auth.DisplayName); err != nil {
		return err
	}
	if cfg.Auth.Session, err = envString("AUTH_SESSION_TTL", cfg.Auth.Session); err != nil {
		return err
	}
	if cfg.Redis.Addr, err = envString("REDIS_ADDR", cfg.Redis.Addr); err != nil {
		return err
	}
	if cfg.Redis.Username, err = envString("REDIS_USERNAME", cfg.Redis.Username); err != nil {
		return err
	}
	if cfg.Redis.Password, err = envString("REDIS_PASSWORD", cfg.Redis.Password); err != nil {
		return err
	}
	if cfg.Redis.DB, err = envInt("REDIS_DB", cfg.Redis.DB); err != nil {
		return err
	}
	if cfg.Server.Shutdown, err = envString("SERVER_SHUTDOWN_TIMEOUT", cfg.Server.Shutdown); err != nil {
		return err
	}
	if cfg.Log.Level, err = envString("LOG_LEVEL", cfg.Log.Level); err != nil {
		return err
	}
	return nil
}

func envString(name, fallback string) (string, error) {
	value, ok := os.LookupEnv(envPrefix + name)
	if !ok {
		return fallback, nil
	}
	return value, nil
}

func envInt(name string, fallback int) (int, error) {
	value, ok := os.LookupEnv(envPrefix + name)
	if !ok {
		return fallback, nil
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return 0, fmt.Errorf("parse %s%s: %w", envPrefix, name, err)
	}
	return parsed, nil
}

func envStrings(name string, fallback []string) ([]string, error) {
	value, ok := os.LookupEnv(envPrefix + name)
	if !ok {
		return fallback, nil
	}
	if strings.TrimSpace(value) == "" {
		return nil, nil
	}
	values := strings.Split(value, ",")
	for index := range values {
		values[index] = strings.TrimSpace(values[index])
	}
	return values, nil
}
