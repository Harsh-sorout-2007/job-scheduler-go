package router

import (
	"database/sql"
	"net/http"

	"job-scheduler/internal/api/handlers"
	"job-scheduler/internal/api/middlewares"
)

func New(db *sql.DB, apiKey string, allowList []string) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", handlers.Health)
	mux.HandleFunc("GET /readyz", handlers.Readiness(db))

	jobMux := http.NewServeMux()
	registerJobRoutes(jobMux, db, allowList)

	mux.Handle("/api/v1/", middlewares.Auth(apiKey, jobMux))

	return middlewares.Recovery(
		middlewares.RequestID(middlewares.Logging(mux)))
}
