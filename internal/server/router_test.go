package server_test

import (
	"bytes"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/samber/do/v2"

	userservice "github.com/syncnest-io/syncnest-server/internal/module/user/service"
	"github.com/syncnest-io/syncnest-server/internal/server"
	"github.com/syncnest-io/syncnest-server/internal/transport/admin"
	"github.com/syncnest-io/syncnest-server/internal/transport/desktop"
	syncnestv1 "github.com/syncnest-io/syncnest-server/pkg/proto/v1"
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
		{name: "admin service on admin port", handler: adminHandler, procedure: syncnestv1.AdminServiceGetSystemInfoProcedure, wantStatus: http.StatusOK},
		{name: "desktop service absent from admin port", handler: adminHandler, procedure: syncnestv1.DesktopServicePingProcedure, wantStatus: http.StatusNotFound},
		{name: "desktop service on desktop port", handler: desktopHandler, procedure: syncnestv1.DesktopServicePingProcedure, wantStatus: http.StatusOK},
		{name: "admin service absent from desktop port", handler: desktopHandler, procedure: syncnestv1.AdminServiceGetSystemInfoProcedure, wantStatus: http.StatusNotFound},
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
	request := httptest.NewRequest(http.MethodOptions, syncnestv1.AdminServiceGetSystemInfoProcedure, nil)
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
	do.ProvideValue[syncnestv1.AdminServiceHandler](injector, newAdminService(t))
	do.ProvideValue[syncnestv1.DesktopServiceHandler](injector, desktop.NewWithDependencies(server.Profile{Version: "test"}))
	return injector
}

func newAdminService(t *testing.T) *admin.Service {
	t.Helper()
	redisServer := miniredis.RunT(t)
	redisClient := redis.NewClient(&redis.Options{Addr: redisServer.Addr()})
	t.Cleanup(func() { _ = redisClient.Close() })
	users, err := userservice.NewWithDependencies(redisClient, userservice.SeedUser{ID: 1, Username: "admin"}, "secret", "test-jwt-secret-at-least-32-bytes")
	if err != nil {
		t.Fatal(err)
	}
	return admin.NewWithDependencies(server.Profile{Version: "test", StartedAt: time.Unix(1, 0)}, users)
}
