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
