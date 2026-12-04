package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/ahobsonsayers/browserfull/internal/agentbrowser"
	"github.com/ahobsonsayers/browserfull/internal/config"
	"github.com/ahobsonsayers/browserfull/internal/proxy"
	"github.com/ahobsonsayers/browserfull/server"
	"github.com/ahobsonsayers/browserfull/server/middleware"
	"github.com/go-chi/chi/v5"
	"github.com/joho/godotenv"
	"github.com/urfave/cli/v3"
)

const (
	readHeaderTimeout = 5 * time.Second
	shutdownTimeout   = 5 * time.Second
)

func loadConfig(cmd *cli.Command) (*config.Config, error) {
	cfg, err := config.Load()
	if err != nil {
		return nil, err
	}

	port := cmd.Int("port")
	if port == 0 {
		return cfg, nil
	}

	if port > 65535 {
		return nil, fmt.Errorf("port %d is out of range", port)
	}

	cfg.Port = uint16(port)

	return cfg, nil
}

func serve(ctx context.Context, cmd *cli.Command) error {
	err := godotenv.Load()
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}

	cfg, err := loadConfig(cmd)
	if err != nil {
		return err
	}

	openapiSpec, err := server.GetSpec()
	if err != nil {
		return fmt.Errorf("failed to load openapi spec: %w", err)
	}

	ab, err := agentbrowser.New(cfg)
	if err != nil {
		return err
	}

	err = ab.StartDashboard()
	if err != nil {
		return fmt.Errorf("failed to start dashboard: %w", err)
	}

	router := chi.NewRouter()
	router.Use(middleware.Logger("browserfull")) // Contains recoverer

	// Register api routes on group so take priority if matched
	router.Group(func(r chi.Router) {
		r.Use(middleware.OpenAPIValidation("/", openapiSpec))
		apiServer := server.NewServer(ab, cfg)
		server.HandlerFromMux(apiServer, r)
	})

	// Serve dashboard only on its known paths
	dashboard := proxy.Dashboard()
	router.Handle("/", dashboard)
	router.Handle("/_next/*", dashboard)
	router.Handle("/api/*", dashboard) // This is the dashboard api
	router.Handle("/favicon.ico", dashboard)

	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()

	address := fmt.Sprintf("0.0.0.0:%d", cfg.Port)
	httpServer := &http.Server{
		Addr:              address,
		Handler:           router,
		ReadHeaderTimeout: readHeaderTimeout,
	}

	serverErr := make(chan error, 1)
	go func() {
		serverErr <- httpServer.ListenAndServe()
	}()

	log.Printf("Server listening on %s\n", address)

	select {
	case err = <-serverErr:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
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
