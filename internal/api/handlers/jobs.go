package handlers

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"job-scheduler/internal/api/response"
	"mime"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	jobcron "job-scheduler/internal/cron"
)

type CreateJobRequest struct {
	Name          string          `json:"name"`
	Type          string          `json:"type"`
	Kind          string          `json:"kind"`
	ScheduledTime string          `json:"scheduled_time"`
	Cron          string          `json:"cron"`
	Timezone      string          `json:"timezone"`
	Payload       json.RawMessage `json:"payload"`
}

func PostJobs(db *sql.DB, allowlist []string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		defer r.Body.Close()

		mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))

		if err != nil || mediaType != "application/json" {
			response.Error(w, http.StatusUnsupportedMediaType, "Content-Type must be application/json")
			return
		}

		var req CreateJobRequest

		r.Body = http.MaxBytesReader(w, r.Body, 1<<20)

		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()

		if err := decoder.Decode(&req); err != nil {
			var maxBytesError *http.MaxBytesError

			if errors.As(err, &maxBytesError) {
				response.Error(
					w,
					http.StatusRequestEntityTooLarge,
					"Request body too large",
				)
				return
			}

			response.Error(
				w,
				http.StatusBadRequest,
				"Invalid JSON body",
			)
			return
		}

		if err := decoder.Decode(&struct{}{}); err != io.EOF {
			var maxBytesError *http.MaxBytesError

			if errors.As(err, &maxBytesError) {
				response.Error(
					w,
					http.StatusRequestEntityTooLarge,
					"Request body too large",
				)
				return
			}

			response.Error(
				w,
				http.StatusBadRequest,
				"Request must contain a single JSON object",
			)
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

		if utf8.RuneCountInString(req.Name) > 255 {
			response.Error(
				w,
				http.StatusBadRequest,
				"Name must not exceed 255 characters",
			)
			return
		}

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

		if err := validatePayload(
			req.Type,
			req.Payload,
			allowlist,
		); err != nil {
			response.Error(
				w,
				http.StatusBadRequest,
				err.Error(),
			)
			return
		}
		var runAt *time.Time
		var cron *string
		var nextRunAt *time.Time

		timezone := strings.TrimSpace(req.Timezone)

		if timezone == "" {
			timezone = "UTC"
		}

		if req.Kind == "one_off" {
			if strings.TrimSpace(req.Timezone) != "" {
				response.Error(
					w,
					http.StatusBadRequest,
					"timezone is only supported for recurring jobs",
				)
				return
			}

			t, err := time.Parse(
				time.RFC3339,
				req.ScheduledTime,
			)

			if err != nil {
				response.Error(
					w,
					http.StatusBadRequest,
					"scheduled_time must be RFC3339 format",
				)
				return
			}

			t = t.UTC()
			runAt = &t
		}

		if req.Kind == "recurring" {
			req.Cron = strings.TrimSpace(req.Cron)

			next, err := jobcron.NextRun(
				req.Cron,
				timezone,
				time.Now(),
			)

			if err != nil {
				response.Error(
					w,
					http.StatusBadRequest,
					err.Error(),
				)
				return
			}

			cron = &req.Cron
			nextRunAt = &next
		}
		query := `INSERT INTO jobs (name,type,payload,kind,run_at,cron,timezone,next_run_at)
				  VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
				  RETURNING id`

		var jobID string

		err = db.QueryRowContext(
			r.Context(),
			query,
			req.Name,
			req.Type,
			req.Payload,
			req.Kind,
			runAt,
			cron,
			timezone,
			nextRunAt,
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
