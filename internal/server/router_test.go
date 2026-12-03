package server_test

import (
	"bytes"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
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
	webv1 "github.com/syncnest-io/syncnest-server/pkg/proto/syncnest/web/v1"
)

func TestHandlersExposeOnlyTheirOwnService(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	injector := newHandlerInjector(t)
	adminHandler := server.NewAdminHandler(injector, nil, logger)
	desktopHandler := server.NewDesktopHandler(injector, logger)

	tests := []struct {
		name       string
		handler    http.Handler
		procedure  string
		wantStatus int
	}{
		{name: "admin service on admin port", handler: adminHandler, procedure: webv1.AdminServiceGetSystemInfoProcedure, wantStatus: http.StatusOK},
		{name: "desktop service absent from admin port", handler: adminHandler, procedure: desktopv1.DesktopServicePingProcedure, wantStatus: http.StatusNotFound},
		{name: "directory service absent from admin port", handler: adminHandler, procedure: desktopv1.DirectoryServiceListFoldersProcedure, wantStatus: http.StatusNotFound},
		{name: "desktop auth absent from admin port", handler: adminHandler, procedure: desktopv1.DesktopAuthServiceGetCurrentUserProcedure, wantStatus: http.StatusNotFound},
		{name: "desktop service on desktop port", handler: desktopHandler, procedure: desktopv1.DesktopServicePingProcedure, wantStatus: http.StatusOK},
		{name: "directory service on desktop port", handler: desktopHandler, procedure: desktopv1.DirectoryServiceListFoldersProcedure, wantStatus: http.StatusUnauthorized},
		{name: "desktop auth on desktop port", handler: desktopHandler, procedure: desktopv1.DesktopAuthServiceGetCurrentUserProcedure, wantStatus: http.StatusUnauthorized},
		{name: "admin service absent from desktop port", handler: desktopHandler, procedure: webv1.AdminServiceGetSystemInfoProcedure, wantStatus: http.StatusNotFound},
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
	handler := server.NewAdminHandler(newHandlerInjector(t), nil, logger)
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
		logger,
	)
	request := httptest.NewRequest(http.MethodOptions, webv1.AdminServiceGetSystemInfoProcedure, nil)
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
