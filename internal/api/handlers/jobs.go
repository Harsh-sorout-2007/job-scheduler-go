package handlers

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"job-scheduler/internal/api/response"
	"log/slog"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
	"uuid"

	jobcron "job-scheduler/internal/cron"
	"job-scheduler/internal/models"
	"job-scheduler/internal/store"
)

type CreateJobRequest struct {
	Name               string          `json:"name"`
	Type               string          `json:"type"`
	Kind               string          `json:"kind"`
	ScheduledTime      string          `json:"scheduled_time"`
	Cron               string          `json:"cron"`
	Timezone           string          `json:"timezone"`
	Payload            json.RawMessage `json:"payload"`
	DelaySeconds       *int64          `json:"delay_seconds"`
	Priority           int16           `json:"priority"`
	MaxAttempts        int16           `json:"max_attempts"`
	TimeoutSeconds     int             `json:"timeout_seconds"`
	BackoffBaseSeconds int32           `json:"backoff_base_seconds"`
	BackoffMaxSeconds  int32           `json:"backoff_max_seconds"`
	MisfirePolicy      string          `json:"misfire_policy"`
	AllowOverlap       bool            `json:"allow_overlap"`
}

func PostJobs(db *sql.DB, allowlist []string) http.HandlerFunc {
	jobStore := store.New(db)
	return func(w http.ResponseWriter, r *http.Request) {
		defer r.Body.Close()

		mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))

		if err != nil || mediaType != "application/json" {
			response.Error(w, http.StatusUnsupportedMediaType, "Content-Type must be application/json")
			return
		}

		key := strings.TrimSpace(r.Header.Get("Idempotency-Key"))

		if utf8.RuneCountInString(key) > 200 {
			response.Error(
				w,
				http.StatusBadRequest,
				"Idempotency-Key must not exceed 200 characters",
			)
			return
		}

		var idempotencyKey *string

		if key != "" {
			idempotencyKey = &key
		}

		req := CreateJobRequest{
			Priority:           5,
			MaxAttempts:        3,
			TimeoutSeconds:     60,
			BackoffBaseSeconds: 5,
			BackoffMaxSeconds:  3600,
			MisfirePolicy:      "run_once",
			AllowOverlap:       false,
		}

		r.Body = http.MaxBytesReader(w, r.Body, 1<<20)

		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()

		if err := decoder.Decode(&req); err != nil {
			var maxBytesError *http.MaxBytesError

			if errors.As(err, &maxBytesError) {
				response.Error(w, http.StatusRequestEntityTooLarge, "Request body too large")
				return
			}
			response.Error(w, http.StatusBadRequest, "Invalid JSON body")
			return
		}

		if err := decoder.Decode(&struct{}{}); err != io.EOF {
			var maxBytesError *http.MaxBytesError

			if errors.As(err, &maxBytesError) {
				response.Error(w, http.StatusRequestEntityTooLarge, "Request body too large")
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

		req.ScheduledTime = strings.TrimSpace(req.ScheduledTime)
		req.Cron = strings.TrimSpace(req.Cron)

		if req.Kind == "one_off" {
			hasScheduledTime := req.ScheduledTime != ""
			hasDelay := req.DelaySeconds != nil

			if hasScheduledTime == hasDelay || req.Cron != "" {
				response.Error(
					w,
					http.StatusBadRequest,
					"one_off jobs require either scheduled_time or delay_seconds and must not have cron",
				)
				return
			}
		}

		if req.Kind == "recurring" {
			if req.Cron == "" ||
				req.ScheduledTime != "" ||
				req.DelaySeconds != nil {

				response.Error(
					w,
					http.StatusBadRequest,
					"recurring jobs require cron and must not have scheduled_time or delay_seconds",
				)
				return
			}
		}

		if err := validatePayload(req.Type, req.Payload, allowlist); err != nil {
			response.Error(w, http.StatusBadRequest, err.Error())
			return
		}

		if err := validateJobSettings(req); err != nil {
			response.Error(w, http.StatusBadRequest, err.Error())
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

			if req.DelaySeconds != nil {

				const maxDelaySeconds = int64(1<<63-1) / int64(time.Second)

				if *req.DelaySeconds < 0 ||
					*req.DelaySeconds > maxDelaySeconds {
					response.Error(
						w,
						http.StatusBadRequest,
						"delay_seconds is out of range",
					)
					return
				}

				t := time.Now().UTC().Add(
					time.Duration(*req.DelaySeconds) * time.Second,
				)

				runAt = &t

			} else {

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
		}

		if req.Kind == "recurring" {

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
		job := models.Job{
			Name:               req.Name,
			Type:               req.Type,
			Payload:            req.Payload,
			Kind:               req.Kind,
			RunAt:              runAt,
			Cron:               cron,
			Timezone:           timezone,
			NextRunAt:          nextRunAt,
			Priority:           req.Priority,
			MaxAttempts:        req.MaxAttempts,
			TimeoutSeconds:     req.TimeoutSeconds,
			BackoffBaseSeconds: int(req.BackoffBaseSeconds),
			BackoffMaxSeconds:  int(req.BackoffMaxSeconds),
			MisfirePolicy:      req.MisfirePolicy,
			AllowOverlap:       req.AllowOverlap,
			IdempotencyKey:     idempotencyKey,
		}

		jobID, created, err := jobStore.CreateJob(r.Context(), job)

		if err != nil {
			response.Error(w, http.StatusInternalServerError, "Failed to create job")
			return
		}

		statusCode := http.StatusCreated
		status := "created"

		if !created {
			statusCode = http.StatusOK
			status = "existing"
		}

		response.JSON(w, statusCode, map[string]any{
			"status": status,
			"data": map[string]string{
				"id": jobID,
			},
		})

	}
}

func GetJob(db *sql.DB) http.HandlerFunc {
	jobStore := store.New(db)
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := uuid.Parse(r.PathValue("id"))
		if err != nil {
			response.Error(w, http.StatusBadRequest, "id must be a valid uuid")
			return
		}
		job, err := jobStore.GetJob(r.Context(), id.String())
		if errors.Is(err, sql.ErrNoRows) {
			response.Error(w, http.StatusNotFound, "job not found")
			return
		}

		if err != nil {
			response.Error(w, http.StatusInternalServerError, "failed to get job")
			return
		}

		response.JSON(w, http.StatusOK, map[string]any{
			"status": "success",
			"data":   job,
		})
	}
}

func ListJobs(db *sql.DB) http.HandlerFunc {
	jobStore := store.New(db)

	return func(w http.ResponseWriter, r *http.Request) {
		params := r.URL.Query()

		statusFilter := strings.TrimSpace(params.Get("status"))
		typeFilter := strings.TrimSpace(params.Get("type"))

		switch statusFilter {
		case "", "ACTIVE", "PAUSED", "COMPLETED", "CANCELLED":
		default:
			response.Error(
				w,
				http.StatusBadRequest,
				"invalid status filter",
			)
			return
		}

		switch typeFilter {
		case "", "shell", "http":
		default:
			response.Error(
				w,
				http.StatusBadRequest,
				"type must be shell or http",
			)
			return
		}

		limit := 20
		offset := 0

		if value := strings.TrimSpace(params.Get("limit")); value != "" {
			parsed, err := strconv.Atoi(value)
			if err != nil || parsed < 1 || parsed > 100 {
				response.Error(
					w,
					http.StatusBadRequest,
					"limit must be an integer between 1 and 100",
				)
				return
			}

			limit = parsed
		}

		if value := strings.TrimSpace(params.Get("offset")); value != "" {
			parsed, err := strconv.Atoi(value)
			if err != nil || parsed < 0 {
				response.Error(
					w,
					http.StatusBadRequest,
					"offset must be a non-negative integer",
				)
				return
			}

			offset = parsed
		}

		jobs, err := jobStore.ListJobs(
			r.Context(),
			statusFilter,
			typeFilter,
			limit,
			offset,
		)
		if err != nil {
			slog.Error("Failed to list jobs", "error", err)

			response.Error(
				w,
				http.StatusInternalServerError,
				"failed to list jobs",
			)
			return
		}
		response.JSON(w, http.StatusOK, map[string]any{
			"status": "success",
			"data":   jobs,
			"pagination": map[string]int{
				"limit":  limit,
				"offset": offset,
			},
		})
	}
}
