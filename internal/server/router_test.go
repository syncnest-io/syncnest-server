package server_test

import (
	"bytes"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/golang/mock/gomock"
	"github.com/samber/do/v2"
	"gorm.io/gorm"

	"github.com/syncnest-io/syncnest-server/internal/config"
	"github.com/syncnest-io/syncnest-server/internal/module/drive"
	userservice "github.com/syncnest-io/syncnest-server/internal/module/user/service"
	"github.com/syncnest-io/syncnest-server/internal/server"
	"github.com/syncnest-io/syncnest-server/internal/transport/admin"
	"github.com/syncnest-io/syncnest-server/internal/transport/desktop"
	"github.com/syncnest-io/syncnest-server/pkg/cache"
	desktopv1 "github.com/syncnest-io/syncnest-server/pkg/proto/syncnest/desktop/v1"
	adminv1 "github.com/syncnest-io/syncnest-server/pkg/proto/syncnest/admin/v1"
)

func TestHandlersExposeOnlyTheirOwnService(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	injector := newHandlerInjector(t)
	adminHandler := server.NewAdminHandler(injector, nil, nil, logger)
	desktopHandler := server.NewDesktopHandler(injector, logger)

	tests := []struct {
		name       string
		handler    http.Handler
		procedure  string
		wantStatus int
	}{
		{name: "admin service on admin port", handler: adminHandler, procedure: adminv1.AdminServiceGetSystemInfoProcedure, wantStatus: http.StatusOK},
		{name: "desktop service absent from admin port", handler: adminHandler, procedure: desktopv1.DesktopServicePingProcedure, wantStatus: http.StatusNotFound},
		{name: "directory service absent from admin port", handler: adminHandler, procedure: desktopv1.DirectoryServiceListFoldersProcedure, wantStatus: http.StatusNotFound},
		{name: "desktop auth absent from admin port", handler: adminHandler, procedure: desktopv1.DesktopAuthServiceGetCurrentUserProcedure, wantStatus: http.StatusNotFound},
		{name: "desktop service on desktop port", handler: desktopHandler, procedure: desktopv1.DesktopServicePingProcedure, wantStatus: http.StatusOK},
		{name: "directory service on desktop port", handler: desktopHandler, procedure: desktopv1.DirectoryServiceListFoldersProcedure, wantStatus: http.StatusUnauthorized},
		{name: "desktop auth on desktop port", handler: desktopHandler, procedure: desktopv1.DesktopAuthServiceGetCurrentUserProcedure, wantStatus: http.StatusUnauthorized},
		{name: "admin service absent from desktop port", handler: desktopHandler, procedure: adminv1.AdminServiceGetSystemInfoProcedure, wantStatus: http.StatusNotFound},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPost, test.procedure, bytes.NewBufferString("{}"))
			request.Header.Set("Content-Type", "application/json")
			response := httptest.NewRecorder()
			test.handler.ServeHTTP(response, request)
			if response.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d; body = %s", response.Code, test.wantStatus, response.Body.String())
			}
		})
	}
}

func TestHealth(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	handler := server.NewAdminHandler(newHandlerInjector(t), nil, nil, logger)
	request := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusOK)
	}
}

func TestAdminCORSPreflight(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	handler := server.NewAdminHandler(
		newHandlerInjector(t),
		[]string{"http://localhost:5173"},
		nil,
		logger,
	)
	request := httptest.NewRequest(http.MethodOptions, adminv1.AdminServiceGetSystemInfoProcedure, nil)
	request.Header.Set("Origin", "http://localhost:5173")
	request.Header.Set("Access-Control-Request-Method", http.MethodPost)
	request.Header.Set("Access-Control-Request-Headers", "Content-Type,Connect-Protocol-Version")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusNoContent)
	}
	if got := response.Header().Get("Access-Control-Allow-Origin"); got != "http://localhost:5173" {
		t.Fatalf("Access-Control-Allow-Origin = %q", got)
	}
}

func TestAdminAllowsSameOriginWithoutCORSConfiguration(t *testing.T) {
	handler := server.NewAdminHandler(
		newHandlerInjector(t),
		nil,
		nil,
		slog.New(slog.NewTextHandler(io.Discard, nil)),
	)
	request := httptest.NewRequest(http.MethodPost, adminv1.AdminServiceGetSystemInfoProcedure, bytes.NewBufferString("{}"))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Origin", "http://example.com")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", response.Code, http.StatusOK, response.Body.String())
	}
}

func TestAdminServesWebFilesAndSPAFallback(t *testing.T) {
	staticDir := t.TempDir()
	writeWebFile(t, staticDir, "index.html", "<html>admin</html>")
	writeWebFile(t, staticDir, "assets/app-123.js", "console.log('admin')")
	webRoutes, err := server.NewWebHandler(staticDir)
	if err != nil {
		t.Fatalf("NewWebHandler() error = %v", err)
	}
	handler := server.NewAdminHandler(
		newHandlerInjector(t),
		nil,
		webRoutes,
		slog.New(slog.NewTextHandler(io.Discard, nil)),
	)

	tests := []struct {
		name       string
		method     string
		path       string
		wantStatus int
		wantBody   string
		wantCache  string
	}{
		{name: "index", method: http.MethodGet, path: "/", wantStatus: http.StatusOK, wantBody: "<html>admin</html>", wantCache: "no-cache"},
		{name: "asset", method: http.MethodGet, path: "/assets/app-123.js", wantStatus: http.StatusOK, wantBody: "console.log('admin')", wantCache: "public, max-age=31536000, immutable"},
		{name: "SPA fallback", method: http.MethodGet, path: "/overview", wantStatus: http.StatusOK, wantBody: "<html>admin</html>", wantCache: "no-cache"},
		{name: "missing asset", method: http.MethodGet, path: "/assets/missing.js", wantStatus: http.StatusNotFound},
		{name: "non-GET fallback", method: http.MethodPost, path: "/overview", wantStatus: http.StatusNotFound},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(test.method, test.path, nil)
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			if response.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d; body = %s", response.Code, test.wantStatus, response.Body.String())
			}
			if test.wantBody != "" && response.Body.String() != test.wantBody {
				t.Fatalf("body = %q, want %q", response.Body.String(), test.wantBody)
			}
			if test.wantCache != "" && response.Header().Get("Cache-Control") != test.wantCache {
				t.Fatalf("Cache-Control = %q, want %q", response.Header().Get("Cache-Control"), test.wantCache)
			}
		})
	}
}

func TestNewWebHandlerRequiresIndex(t *testing.T) {
	_, err := server.NewWebHandler(t.TempDir())
	if err == nil {
		t.Fatal("NewWebHandler() error = nil, want missing index error")
	}
}

func writeWebFile(t *testing.T, root, name, contents string) {
	t.Helper()
	path := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
		t.Fatal(err)
	}
}

func newHandlerInjector(t *testing.T) do.Injector {
	t.Helper()
	injector := do.New()
	do.ProvideValue(injector, config.Config{Auth: config.Auth{JWTSecret: "test-jwt-secret-at-least-32-bytes"}})
	do.ProvideValue[cache.Cache](injector, cache.NewMemory())
	do.ProvideValue(injector, &gorm.DB{})
	do.ProvideValue[drive.Service](injector, drive.NewMockService(gomock.NewController(t)))
	userservice.Init(injector)
	profile := server.Profile{Version: "test", StartedAt: time.Unix(1, 0)}
	admin.Init(injector, profile)
	desktop.Init(injector, profile)
	return injector
}
