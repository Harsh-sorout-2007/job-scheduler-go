package main

import (
	"job-scheduler/internal/api/router"
	"job-scheduler/internal/config"
	"job-scheduler/internal/store"
	"log"
	"log/slog"
	"net/http"
	"os"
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
		Addr:    cfg.HTTPAddr,
		Handler: router.New(db, cfg.APIKey),
	}

	logger.Info("Server listening", "address", cfg.HTTPAddr)

	// Start server.
	if err := srv.ListenAndServe(); err != nil {
		if err != http.ErrServerClosed {
			logger.Error("Server stopped", "error", err)
			os.Exit(1)
		}
	}
}
