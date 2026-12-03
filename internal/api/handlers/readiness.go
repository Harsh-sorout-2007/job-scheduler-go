package handlers

import (
    "database/sql"
    "log/slog"
    "net/http"
)

func Readiness(db *sql.DB) http.HandlerFunc {
    return func(w http.ResponseWriter, r *http.Request) {
        if err := db.Ping(); err != nil {
            slog.Error("Database service unavailable", "error", err)
            http.Error(w, `{"status":"unavailable"}`, http.StatusServiceUnavailable)
            return
        }

        w.Header().Set("Content-Type", "application/json")
        w.WriteHeader(http.StatusOK)
        w.Write([]byte(`{"status":"ready"}`))
    }
}