package store

import (
	"context"
	"job-scheduler/internal/models"
)

func (s *Store) CreateJob(
	ctx context.Context,
	job models.Job,
) (string, error) {
	query := `
		INSERT INTO jobs (
			name, type, payload, kind, run_at,
			cron, timezone, next_run_at, priority,
			max_attempts, timeout_seconds,
			backoff_base_seconds, backoff_max_seconds,
			misfire_policy, allow_overlap
		)
		VALUES (
			$1, $2, $3, $4, $5,
			$6, $7, $8, $9, $10,
			$11, $12, $13, $14, $15
		)
		RETURNING id
	`

	var jobID string

	err := s.db.QueryRowContext(
		ctx,
		query,
		job.Name,
		job.Type,
		job.Payload,
		job.Kind,
		job.RunAt,
		job.Cron,
		job.Timezone,
		job.NextRunAt,
		job.Priority,
		job.MaxAttempts,
		job.TimeoutSeconds,
		job.BackoffBaseSeconds,
		job.BackoffMaxSeconds,
		job.MisfirePolicy,
		job.AllowOverlap,
	).Scan(&jobID)

	if err != nil {
		return "", err
	}

	return jobID, nil
}
