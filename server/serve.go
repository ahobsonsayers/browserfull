package server

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/ahobsonsayers/browserfull/frontend"
	"github.com/go-chi/chi/v5"
)

const (
	DefaultPort = 8080

	readHeaderTimeout = 5 * time.Second
	shutdownTimeout   = 5 * time.Second
)

type Config struct {
	Port int
}

func (c Config) withDefaults() Config {
	if c.Port == 0 {
		c.Port = DefaultPort
	}

	return c
}

func Start(ctx context.Context, config Config) error {
	config = config.withDefaults()

	router, err := newRouter()
	if err != nil {
		return fmt.Errorf("failed to create router: %w", err)
	}

	address := fmt.Sprintf(":%d", config.Port)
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
	case err := <-serverErr:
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

func newRouter() (http.Handler, error) {
	openapiValidationMiddleware, err := createOapiValidationMiddleware()
	if err != nil {
		return nil, fmt.Errorf("failed to create openapi validation middleware: %w", err)
	}

	apiRouter := chi.NewRouter()
	apiRouter.Use(openapiValidationMiddleware)
	apiServer := NewServer()
	apiHandler := HandlerFromMux(apiServer, apiRouter)

	router := chi.NewRouter()
	router.Use(createLoggerMiddleware())
	router.Mount("/api", apiHandler)

	frontendFs := frontend.DistFS()
	frontendHandler := http.FileServer(http.FS(frontendFs))
	router.Handle("/*", frontendHandler)

	return router, nil
}
