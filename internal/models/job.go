
package models

import (
	"encoding/json"
	"time"
)

type Job struct {
	ID                 string          `json:"id" db:"id"`
	Name               string          `json:"name" db:"name"`
	Type               string          `json:"type" db:"type"`
	Payload            json.RawMessage `json:"payload" db:"payload"`
	Kind               string          `json:"kind" db:"kind"`
	RunAt              *time.Time      `json:"run_at,omitempty" db:"run_at"`
	Cron               *string         `json:"cron,omitempty" db:"cron"`
	Timezone           string          `json:"timezone" db:"timezone"`
	NextRunAt          *time.Time      `json:"next_run_at,omitempty" db:"next_run_at"`
	Priority           int16           `json:"priority" db:"priority"`
	MaxAttempts        int16           `json:"max_attempts" db:"max_attempts"`
	TimeoutSeconds     int             `json:"timeout_seconds" db:"timeout_seconds"`
	BackoffBaseSeconds int             `json:"backoff_base_seconds" db:"backoff_base_seconds"`
	BackoffMaxSeconds  int             `json:"backoff_max_seconds" db:"backoff_max_seconds"`
	MisfirePolicy      string          `json:"misfire_policy" db:"misfire_policy"`
	AllowOverlap       bool            `json:"allow_overlap" db:"allow_overlap"`
	Status             string          `json:"status" db:"status"`
	IdempotencyKey     *string         `json:"idempotency_key,omitempty" db:"idempotency_key"`
	CreatedAt          time.Time       `json:"created_at" db:"created_at"`
	UpdatedAt          time.Time       `json:"updated_at" db:"updated_at"`
}
