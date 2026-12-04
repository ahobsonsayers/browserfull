package server

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/ahobsonsayers/browserfull/internal/agentbrowser"
	"github.com/ahobsonsayers/browserfull/internal/config"
	"github.com/ahobsonsayers/browserfull/internal/proxy"
	"github.com/go-chi/chi/v5"
)

const (
	readHeaderTimeout = 5 * time.Second
	shutdownTimeout   = 5 * time.Second
)

func Start(ctx context.Context, cfg *config.Config) error {
	router, err := newRouter(cfg)
	if err != nil {
		return fmt.Errorf("failed to create router: %w", err)
	}

	address := fmt.Sprintf(":%d", cfg.Port)
	httpServer := &http.Server{
		Addr:              address,
		Handler:           router,
		ReadHeaderTimeout: readHeaderTimeout,
	}

	serverErr := make(chan error, 1)
	go func() {
		serverErr <- httpServer.ListenAndServe()
	}()

	slog.Info("Server listening", "address", httpServer.Addr)

	select {
	case err = <-serverErr:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return fmt.Errorf("server stopped: %w", err)

	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()

		err = httpServer.Shutdown(shutdownCtx)
		if err != nil {
			return fmt.Errorf("failed to shut down server: %w", err)
		}

		return nil
	}
}

func newRouter(cfg *config.Config) (http.Handler, error) {
	// Create router
	router := chi.NewRouter()
	router.Use(createLoggerMiddleware())

	// Create agent-browser instance
	ab, err := agentbrowser.New(cfg)
	if err != nil {
		return nil, err
	}

	// Start the agent-browser dashboard
	err = ab.StartDashboard()
	if err != nil {
		return nil, fmt.Errorf("failed to start dashboard: %w", err)
	}

	openapiValidationMiddleware, err := createOapiValidationMiddleware()
	if err != nil {
		return nil, fmt.Errorf("failed to create openapi validation middleware: %w", err)
	}

	// Register api routes on a group so they take priority over the dashboard paths
	router.Group(func(r chi.Router) {
		r.Use(openapiValidationMiddleware)
		apiServer := NewServer(ab, cfg)
		HandlerFromMux(apiServer, r)
	})

	// Serve dashboard only on its known paths
	dashboard := proxy.Dashboard()
	router.Handle("/", dashboard)
	router.Handle("/_next/*", dashboard)
	router.Handle("/api/*", dashboard) // This is the dashboard api
	router.Handle("/favicon.ico", dashboard)

	return router, nil
}
