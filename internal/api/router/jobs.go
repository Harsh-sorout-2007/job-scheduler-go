package router

import (
	"database/sql"
	"net/http"

	"job-scheduler/internal/api/handlers"
)

func registerJobRoutes(mux *http.ServeMux, db *sql.DB, allowList []string) {
	mux.HandleFunc("POST /api/v1/jobs", handlers.PostJobs(db, allowList))
	mux.HandleFunc("GET /api/v1/jobs/{id}", handlers.GetJob(db))
	mux.HandleFunc("GET /api/v1/jobs", handlers.ListJobs(db))
}
