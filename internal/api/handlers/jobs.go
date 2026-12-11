package handlers

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"job-scheduler/internal/api/response"
	"net/http"
	"strings"
	"time"
)

type CreateJobRequest struct {
	Name          string `json:"name"`
	Type          string `json:"type"`
	Kind          string `json:"kind"`
	ScheduledTime string `json:"scheduled_time"`
	Cron          string `json:"cron"`
}

func PostJobs(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		defer r.Body.Close()

		var req CreateJobRequest

		r.Body=http.MaxBytesReader(w,r.Body,1<<20)

		body, err := io.ReadAll(r.Body)
		if err != nil {
			var maxBytesReader *http.MaxBytesError
			if errors.As(err,&maxBytesReader){
				response.Error(w, http.StatusRequestEntityTooLarge, "Request Body too large")
				return
			}
			response.Error(w, http.StatusBadRequest, "Unable to read request body")
			return
		}

		err = json.Unmarshal(body, &req)
		if err != nil {
			response.Error(w, http.StatusBadRequest, "Invalid JSON Body")
			return
		}

		if strings.TrimSpace(req.Name) == "" ||
			strings.TrimSpace(req.Type) == "" ||
			strings.TrimSpace(req.Kind) == "" {
			response.Error(w, http.StatusBadRequest, "name, type and kind are required")
			return
		}

		req.Name = strings.TrimSpace(req.Name)
		req.Type = strings.TrimSpace(req.Type)
		req.Kind = strings.TrimSpace(req.Kind)

		if req.Type != "shell" && req.Type != "http" {
			response.Error(w, http.StatusBadRequest, "type must be shell or http")
			return
		}

		if req.Kind != "one_off" && req.Kind != "recurring" {
			response.Error(w, http.StatusBadRequest, "kind must be one_off or recurring")
			return
		}

		if req.Kind == "one_off" {
			if req.ScheduledTime == "" || req.Cron != "" {
				response.Error(w, http.StatusBadRequest, "one_off jobs require scheduled_time and must not have cron")
				return
			}
		}

		if req.Kind == "recurring" {
			if req.Cron == "" || req.ScheduledTime != "" {
				response.Error(w, http.StatusBadRequest, "recurring jobs require cron and must not have scheduled_time")
				return
			}
		}
		var runAt *time.Time
		var cron *string

		if req.Kind == "one_off" {
			t, err := time.Parse(time.RFC3339, req.ScheduledTime)
			if err != nil {
				response.Error(w, http.StatusBadRequest, "scheduled_time must be RFC3339 format")
				return
			}
			runAt = &t
		}

		if req.Kind == "recurring" {
			cron = &req.Cron
		}

		query := `
			INSERT INTO jobs (name, type, payload, kind, run_at, cron)
			VALUES ($1, $2, $3, $4, $5, $6)
			RETURNING id
		`

		payload := json.RawMessage(`{}`)

		var jobID string

		err = db.QueryRowContext(
			r.Context(),
			query,
			req.Name,
			req.Type,
			payload,
			req.Kind,
			runAt,
			cron,
		).Scan(&jobID)

		if err != nil {
			response.Error(w, http.StatusInternalServerError, "Failed to create job")
			return
		}

		response.JSON(w, http.StatusCreated, map[string]any{
			"status": "created",
			"data": map[string]string{
				"id": jobID,
			},
		})

	}
}
