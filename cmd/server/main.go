
package main

import (
	"job-scheduler/internal/api/router"
	"job-scheduler/internal/config"
	"job-scheduler/internal/store"
	"log/slog"
	"net/http"
	"os"
)

func main() {
	// Initialize structured JSON logging.
	handler := slog.NewJSONHandler(os.Stdout, nil)
	logger := slog.New(handler)
	slog.SetDefault(logger)

	// Load and validate configuration.
	cfg, err := config.Load()
	if err != nil {
		logger.Error("Error loading config", "error", err)
		os.Exit(1)
	}

	// Connect to PostgreSQL.
	db, err := store.ConnectDB(cfg.DatabaseURL)
	if err != nil {
		logger.Error("Error connecting to database", "error", err)
		os.Exit(1)
	}
	defer db.Close()

	// Configure and start HTTP server.
	server := &http.Server{
		Addr:    cfg.HTTPAddr,
		Handler: router.New(db),
	}

	logger.Info("Server listening", "address", cfg.HTTPAddr)

	if err := server.ListenAndServe(); err != nil {
		logger.Error("Server stopped", "error", err)
		os.Exit(1)
	}
}
