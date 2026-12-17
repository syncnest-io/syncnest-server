package server

import (
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path"
	"runtime/debug"
	"strings"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"github.com/samber/do/v2"
	adminv1 "github.com/syncnest-io/syncnest-server/pkg/proto/syncnest/admin/v1"
	desktopv1 "github.com/syncnest-io/syncnest-server/pkg/proto/syncnest/desktop/v1"
)

type DesktopFileRoutes struct {
	Handler http.Handler
}

func NewAdminHandler(i do.Injector, allowedOrigins []string, webRoutes http.Handler, logger *slog.Logger) http.Handler {
	service := do.MustInvoke[adminv1.AdminServiceHandler](i)
	connectServer := connect.NewServer()
	adminv1.RegisterAdminServiceHandler(connectServer, service)
	return securityHeadersMiddleware(corsMiddleware(allowedOrigins, newHandler(connectServer, nil, webRoutes, logger)))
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
	return newHandler(connectServer, fileRoutes.Handler, nil, logger)
}

func NewWebHandler(directory string) (http.Handler, error) {
	directory = strings.TrimSpace(directory)
	if directory == "" {
		return nil, nil
	}

	root := os.DirFS(directory)
	info, err := fs.Stat(root, "index.html")
	if err != nil {
		return nil, fmt.Errorf("open web index in %s: %w", directory, err)
	}
	if info.IsDir() {
		return nil, fmt.Errorf("web index in %s is a directory", directory)
	}
	return &webHandler{root: root}, nil
}

type webHandler struct {
	root fs.FS
}

func (h *webHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.NotFound(w, r)
		return
	}

	name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
	if name == "." {
		name = "index.html"
	}
	info, err := fs.Stat(h.root, name)
	if err != nil || info.IsDir() {
		if strings.HasPrefix(name, "assets/") {
			http.NotFound(w, r)
			return
		}
		name = "index.html"
	}

	if strings.HasPrefix(name, "assets/") {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		w.Header().Set("Cache-Control", "no-cache")
	}
	http.ServeFileFS(w, r, h.root, name)
}

func newHandler(connectServer *connect.Server, fileRoutes, fallbackRoutes http.Handler, logger *slog.Logger) http.Handler {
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
	if fallbackRoutes != nil {
		mux.Handle("/", fallbackRoutes)
	}
	return recoverMiddleware(logger, requestLoggerMiddleware(logger, mux))
}

func securityHeadersMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'self'; base-uri 'self'; frame-ancestors 'none'; object-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'self'; font-src 'self'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		next.ServeHTTP(w, r)
	})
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
		if _, ok := allowed[origin]; !ok && !sameOrigin(r, origin) {
			http.Error(w, http.StatusText(http.StatusForbidden), http.StatusForbidden)
			return
		}

		w.Header().Add("Vary", "Origin")
		w.Header().Set("Access-Control-Allow-Origin", origin)
		w.Header().Set("Access-Control-Allow-Credentials", "true")
		w.Header().Set("Access-Control-Expose-Headers", "Grpc-Message, Grpc-Status, Grpc-Status-Details-Bin, Retry-After")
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

func sameOrigin(r *http.Request, origin string) bool {
	parsed, err := url.Parse(origin)
	if err != nil || parsed.Host == "" {
		return false
	}

	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	if forwarded := strings.TrimSpace(strings.Split(r.Header.Get("X-Forwarded-Proto"), ",")[0]); forwarded != "" {
		scheme = forwarded
	}
	return parsed.Scheme == scheme && parsed.Host == r.Host
}
