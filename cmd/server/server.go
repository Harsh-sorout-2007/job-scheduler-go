package main

import (
	"context"
	"errors"
	"job-scheduler/internal/api/router"
	"job-scheduler/internal/config"
	"job-scheduler/internal/store"
	"log"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	// Initialize structured JSON logging.
	handler := slog.NewJSONHandler(os.Stdout, nil)
	logger := slog.New(handler)
	slog.SetDefault(logger)

	// Load configuration.
	cfg, err := config.Load()
	if err != nil {
		log.Fatal("Error loading config: ", err)
	}

	// Connect to PostgreSQL.
	db, err := store.ConnectDB(cfg.DatabaseURL)
	if err != nil {
		log.Fatal("Error connecting to database: ", err)
	}
	defer db.Close()

	// Configure HTTP server.
	srv := &http.Server{
		Addr:         cfg.HTTPAddr,
		Handler:      router.New(db, cfg.APIKey),
		ReadTimeout:  5 * time.Second,
		WriteTimeout: 10 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	// Listen for termination signals.
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(stop)

	// Start server in a separate goroutine.
	go func() {
		logger.Info("Server listening", "address", cfg.HTTPAddr)

		if err = srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("Server failed", "error", err)
			os.Exit(1)
		}
	}()

	// Wait until a termination signal is received.
	<-stop
	logger.Info("ShutDown signal received")

	// Give ongoing requests time to finish.
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err = srv.Shutdown(ctx); err != nil {
		logger.Error("Graceful shutdown failed", "error", err)

		if closeErr := srv.Close(); closeErr != nil {
			logger.Error("Server close failed", "error", closeErr)
		}
	}

	logger.Info("Server Stopped")
}
