package router

import (
    "database/sql"
    "net/http"

    "job-scheduler/internal/api/handlers"
)

func New(db *sql.DB) http.Handler {
    mux := http.NewServeMux()

    mux.HandleFunc("/healthz", handlers.Health)
    mux.HandleFunc("/readyz", handlers.Readiness(db))

    return mux
}