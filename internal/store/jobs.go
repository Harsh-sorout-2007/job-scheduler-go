package store

import (
	"context"
	"database/sql"
	"errors"
	"job-scheduler/internal/models"
)

func (s *Store) CreateJob(
	ctx context.Context,
	job models.Job,
) (string, bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", false, err
	}
	defer tx.Rollback()
	query := `
		INSERT INTO jobs (
			name, type, payload, kind, run_at,
			cron, timezone, next_run_at, priority,
			max_attempts, timeout_seconds,
			backoff_base_seconds, backoff_max_seconds,
			misfire_policy, allow_overlap,idempotency_key
		)
		VALUES (
			$1, $2, $3, $4, $5,
			$6, $7, $8, $9, $10,
			$11, $12, $13, $14, $15,$16
		)

		ON CONFLICT (idempotency_key)
		WHERE idempotency_key IS NOT NULL
		DO NOTHING
		RETURNING id
	`

	var jobID string

	err = tx.QueryRowContext(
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
		job.IdempotencyKey,
	).Scan(&jobID)

	if errors.Is(err, sql.ErrNoRows) && job.IdempotencyKey != nil {
		err = tx.QueryRowContext(
			ctx,
			`SELECT id FROM jobs WHERE idempotency_key = $1`,
			*job.IdempotencyKey,
		).Scan(&jobID)

		if err != nil {
			return "", false, err
		}

		if err := tx.Commit(); err != nil {
			return "", false, err
		}

		return jobID, false, nil
	}

	if err != nil {
		return "", false, err
	}

	if err != nil {
		return "", false, err
	}

	if job.Kind == "one_off" {
		runQuery := `
		INSERT INTO runs (
			job_id,
			scheduled_for,
			available_at,
			priority
		)
		VALUES ($1, $2, $3, $4)
	`

		_, err = tx.ExecContext(
			ctx,
			runQuery,
			jobID,
			job.RunAt,
			job.RunAt,
			job.Priority,
		)
		if err != nil {
			return "", false, err
		}
	}

	if err := tx.Commit(); err != nil {
		return "", false, err
	}

	return jobID, true, nil
}
