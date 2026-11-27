package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/integon/policy-hub-internal/internal/api"
	"github.com/integon/policy-hub-internal/internal/config"
	"github.com/integon/policy-hub-internal/internal/policy"
)

func main() {
	cfg := config.Load()

	// Load all policies from the filesystem into memory.
	repo, err := policy.NewFilesystemRepository(cfg.DataDir)
	if err != nil {
		slog.Error("failed to load policies", "error", err)
		os.Exit(1)
	}

	// Initialize API handler.
	handler := api.NewHandler(repo, cfg.AllowedOrigins)

	// Configure HTTP server.
	server := &http.Server{
		Addr:              cfg.Addr,
		Handler:           handler.Routes(),
		ReadHeaderTimeout: 5 * time.Second,
	}

	serverErrors := make(chan error, 1)

	// Start HTTP server.
	go func() {
		slog.Info(
			"starting policy hub",
			"addr", cfg.Addr,
			"data_dir", cfg.DataDir,
		)

		var err error

		if cfg.TLSCertFile != "" && cfg.TLSKeyFile != "" {
			err = server.ListenAndServeTLS(
				cfg.TLSCertFile,
				cfg.TLSKeyFile,
			)
		} else {
			err = server.ListenAndServe()
		}

		if !errors.Is(err, http.ErrServerClosed) {
			serverErrors <- err
		}
	}()

	// Wait for termination signal or server error.
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	defer signal.Stop(stop)

	select {
	case sig := <-stop:
		slog.Info("shutdown requested", "signal", sig.String())

	case err := <-serverErrors:
		slog.Error("http server failed", "error", err)
		os.Exit(1)
	}

	// Graceful shutdown.
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := server.Shutdown(ctx); err != nil {
		slog.Error("graceful shutdown failed", "error", err)
		os.Exit(1)
	}

	slog.Info("policy hub stopped")
}
