package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLoadAppliesEnvironmentOverrides(t *testing.T) {
	path := writeTestConfig(t)
	t.Setenv("SYNCNEST_ADMIN_PORT", "9080")
	t.Setenv("SYNCNEST_ADMIN_ALLOWED_ORIGINS", "https://admin.example.com,https://ops.example.com")
	t.Setenv("SYNCNEST_SERVER_SHUTDOWN_TIMEOUT", "3s")
	t.Setenv("SYNCNEST_LOG_LEVEL", "debug")
	t.Setenv("SYNCNEST_AUTH_USERNAME", "operator")
	t.Setenv("SYNCNEST_AUTH_JWT_SECRET", "environment-jwt-secret-at-least-32-bytes")
	t.Setenv("SYNCNEST_DATABASE_DSN", "syncnest:secret@tcp(database.internal:3306)/syncnest?parseTime=True")
	t.Setenv("SYNCNEST_DATABASE_MAX_IDLE_CONNS", "4")
	t.Setenv("SYNCNEST_DATABASE_MAX_OPEN_CONNS", "20")
	t.Setenv("SYNCNEST_DATABASE_CONN_MAX_LIFETIME", "30m")
	t.Setenv("SYNCNEST_REDIS_ADDR", "redis.internal:6380")
	t.Setenv("SYNCNEST_REDIS_DB", "2")

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.Admin.Port != 9080 {
		t.Fatalf("Admin.Port = %d, want 9080", cfg.Admin.Port)
	}
	if len(cfg.Admin.AllowedOrigins) != 2 || cfg.Admin.AllowedOrigins[1] != "https://ops.example.com" {
		t.Fatalf("Admin.AllowedOrigins = %#v", cfg.Admin.AllowedOrigins)
	}
	if cfg.Server.ShutdownTimeout != 3*time.Second {
		t.Fatalf("ShutdownTimeout = %s, want 3s", cfg.Server.ShutdownTimeout)
	}
	if cfg.Log.Level != "debug" {
		t.Fatalf("Log.Level = %q, want debug", cfg.Log.Level)
	}
	if cfg.Auth.Username != "operator" || cfg.Auth.JWTSecret != "environment-jwt-secret-at-least-32-bytes" {
		t.Fatalf("Auth = %#v", cfg.Auth)
	}
	if cfg.Database.MaxIdleConns != 4 || cfg.Database.MaxOpenConns != 20 || cfg.Database.ConnMaxLifetimeDuration != 30*time.Minute {
		t.Fatalf("Database = %#v", cfg.Database)
	}
	if cfg.Redis.Addr != "redis.internal:6380" || cfg.Redis.DB != 2 {
		t.Fatalf("Redis = %#v", cfg.Redis)
	}
}

func TestLoadRejectsInvalidEnvironmentValue(t *testing.T) {
	path := writeTestConfig(t)
	t.Setenv("SYNCNEST_ADMIN_PORT", "invalid")

	_, err := Load(path)
	if err == nil || !strings.Contains(err.Error(), "parse environment") {
		t.Fatalf("Load() error = %v, want environment parse error", err)
	}
}

func TestLoadRequiresTOMLFile(t *testing.T) {
	if _, err := Load(""); err == nil || !strings.Contains(err.Error(), "config path is required") {
		t.Fatalf("Load() error = %v, want required path error", err)
	}

	path := filepath.Join(t.TempDir(), "missing.toml")
	if _, err := Load(path); err == nil || !strings.Contains(err.Error(), "read config") {
		t.Fatalf("Load() error = %v, want read config error", err)
	}
}

func TestValidateRejectsSharedAddress(t *testing.T) {
	cfg := Config{
		Admin:   Endpoint{Host: "127.0.0.1", Port: 8080},
		Desktop: Endpoint{Host: "127.0.0.1", Port: 8080},
		Auth: Auth{
			Username:  "admin",
			Password:  "secret",
			JWTSecret: "test-jwt-secret-at-least-32-bytes",
		},
		Server: Server{ShutdownTimeout: time.Second},
		Log:    Log{Level: "info"},
	}
	if err := cfg.Validate(); err == nil {
		t.Fatal("Validate() error = nil, want shared address error")
	}
}

func writeTestConfig(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.toml")
	contents := []byte(`[admin]
host = "127.0.0.1"
port = 8080
allowed_origins = ["http://localhost:3000"]

[desktop]
host = "127.0.0.1"
port = 8081

[auth]
username = "admin"
password = "secret"
display_name = "Administrator"
jwt_secret = "test-jwt-secret-at-least-32-bytes"

[database]
dsn = "syncnest:secret@tcp(127.0.0.1:3306)/syncnest?parseTime=True"
max_idle_conns = 5
max_open_conns = 20
conn_max_lifetime = "1h"

[redis]
addr = "127.0.0.1:6379"
db = 0

[server]
shutdown_timeout = "5s"

[log]
level = "info"
`)
	if err := os.WriteFile(path, contents, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}
