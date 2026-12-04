package server

import (
	"fmt"
	"log/slog"
	"net/http"
	"runtime/debug"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"github.com/samber/do/v2"
	desktopv1 "github.com/syncnest-io/syncnest-server/pkg/proto/syncnest/desktop/v1"
	webv1 "github.com/syncnest-io/syncnest-server/pkg/proto/syncnest/web/v1"
)

type DesktopFileRoutes struct {
	Handler http.Handler
}

func NewAdminHandler(i do.Injector, allowedOrigins []string, logger *slog.Logger) http.Handler {
	service := do.MustInvoke[webv1.AdminServiceHandler](i)
	connectServer := connect.NewServer()
	webv1.RegisterAdminServiceHandler(connectServer, service)
	return corsMiddleware(allowedOrigins, newHandler(connectServer, nil, logger))
}

func NewDesktopHandler(i do.Injector, logger *slog.Logger) http.Handler {
	service := do.MustInvoke[desktopv1.DesktopServiceHandler](i)
	directoryService := do.MustInvoke[desktopv1.DirectoryServiceHandler](i)
	authService := do.MustInvoke[desktopv1.DesktopAuthServiceHandler](i)
	connectServer := connect.NewServer()
	desktopv1.RegisterDesktopServiceHandler(connectServer, service)
	desktopv1.RegisterDirectoryServiceHandler(connectServer, directoryService)
	desktopv1.RegisterDesktopAuthServiceHandler(connectServer, authService)
	fileRoutes := do.MustInvoke[DesktopFileRoutes](i)
	return newHandler(connectServer, fileRoutes.Handler, logger)
}

func newHandler(connectServer *connect.Server, fileRoutes http.Handler, logger *slog.Logger) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok\n"))
	})
	if fileRoutes != nil {
		mux.Handle("/files/", fileRoutes)
	}
	connecthttp.Mount(mux, connectServer)
	return recoverMiddleware(logger, requestLoggerMiddleware(logger, mux))
}

func requestLoggerMiddleware(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		startedAt := time.Now()
		next.ServeHTTP(w, r)
		logger.InfoContext(r.Context(), "request completed",
			"method", r.Method,
			"path", r.URL.Path,
			"duration", fmt.Sprintf("%.3fs", time.Since(startedAt).Seconds()),
		)
	})
}

func recoverMiddleware(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if recovered := recover(); recovered != nil {
				logger.ErrorContext(r.Context(), "request panic",
					"error", recovered,
					"stack", string(debug.Stack()),
				)
				http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func corsMiddleware(allowedOrigins []string, next http.Handler) http.Handler {
	allowed := make(map[string]struct{}, len(allowedOrigins))
	for _, origin := range allowedOrigins {
		allowed[origin] = struct{}{}
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin == "" {
			next.ServeHTTP(w, r)
			return
		}
		if _, ok := allowed[origin]; !ok {
			http.Error(w, http.StatusText(http.StatusForbidden), http.StatusForbidden)
			return
		}

		w.Header().Add("Vary", "Origin")
		w.Header().Set("Access-Control-Allow-Origin", origin)
		w.Header().Set("Access-Control-Allow-Credentials", "true")
		w.Header().Set("Access-Control-Expose-Headers", "Grpc-Message, Grpc-Status, Grpc-Status-Details-Bin")
		if r.Method == http.MethodOptions {
			w.Header().Add("Vary", "Access-Control-Request-Method")
			w.Header().Add("Vary", "Access-Control-Request-Headers")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
			if headers := r.Header.Get("Access-Control-Request-Headers"); headers != "" {
				w.Header().Set("Access-Control-Allow-Headers", headers)
			}
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}
