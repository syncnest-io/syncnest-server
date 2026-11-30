package server

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"sync"
	"time"
)

type Endpoint struct {
	Name    string
	Addr    string
	Handler http.Handler
}

type Group struct {
	endpoints       []Endpoint
	shutdownTimeout time.Duration
	logger          *slog.Logger
}

func NewGroup(endpoints []Endpoint, shutdownTimeout time.Duration, logger *slog.Logger) *Group {
	return &Group{
		endpoints:       append([]Endpoint(nil), endpoints...),
		shutdownTimeout: shutdownTimeout,
		logger:          logger,
	}
}

func (g *Group) Run(ctx context.Context) error {
	listeners, err := g.listen()
	if err != nil {
		return err
	}

	protocols := new(http.Protocols)
	protocols.SetHTTP1(true)
	protocols.SetUnencryptedHTTP2(true)

	servers := make([]*http.Server, len(g.endpoints))
	results := make(chan error, len(g.endpoints))
	for index, endpoint := range g.endpoints {
		server := &http.Server{
			Addr:              endpoint.Addr,
			Handler:           endpoint.Handler,
			Protocols:         protocols,
			ReadHeaderTimeout: 10 * time.Second,
			IdleTimeout:       2 * time.Minute,
		}
		servers[index] = server
		listener := listeners[index]
		g.logger.Info("server started", "name", endpoint.Name, "addr", listener.Addr().String())
		go func(name string) {
			serveErr := server.Serve(listener)
			if errors.Is(serveErr, http.ErrServerClosed) {
				serveErr = nil
			}
			if serveErr != nil {
				serveErr = fmt.Errorf("serve %s: %w", name, serveErr)
			}
			results <- serveErr
		}(endpoint.Name)
	}

	var (
		runErr    error
		completed int
	)
	select {
	case <-ctx.Done():
	case runErr = <-results:
		completed = 1
		if runErr == nil {
			runErr = errors.New("server stopped unexpectedly")
		}
	}

	shutdownErr := g.shutdown(servers)
	if shutdownErr != nil {
		runErr = errors.Join(runErr, shutdownErr)
	}
	for ; completed < len(servers); completed++ {
		if serveErr := <-results; serveErr != nil {
			runErr = errors.Join(runErr, serveErr)
		}
	}
	return runErr
}

func (g *Group) listen() ([]net.Listener, error) {
	listeners := make([]net.Listener, 0, len(g.endpoints))
	for _, endpoint := range g.endpoints {
		listener, err := net.Listen("tcp", endpoint.Addr)
		if err != nil {
			for _, opened := range listeners {
				_ = opened.Close()
			}
			return nil, fmt.Errorf("listen %s on %s: %w", endpoint.Name, endpoint.Addr, err)
		}
		listeners = append(listeners, listener)
	}
	return listeners, nil
}

func (g *Group) shutdown(servers []*http.Server) error {
	ctx, cancel := context.WithTimeout(context.Background(), g.shutdownTimeout)
	defer cancel()

	var (
		shutdowns sync.WaitGroup
		mu        sync.Mutex
		errs      []error
	)
	for index, server := range servers {
		shutdowns.Add(1)
		go func(name string) {
			defer shutdowns.Done()
			g.logger.Info("server stopping", "name", name)
			if err := server.Shutdown(ctx); err != nil {
				_ = server.Close()
				mu.Lock()
				errs = append(errs, fmt.Errorf("shutdown %s: %w", name, err))
				mu.Unlock()
			}
		}(g.endpoints[index].Name)
	}
	shutdowns.Wait()
	return errors.Join(errs...)
}
