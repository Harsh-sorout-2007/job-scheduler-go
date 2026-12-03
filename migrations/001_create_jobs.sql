-- +goose Up

CREATE TABLE jobs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name VARCHAR(255) NOT NULL,
    type VARCHAR(20) NOT NULL CHECK (type IN ('shell', 'http')),
    payload JSONB NOT NULL,
    kind VARCHAR(20) NOT NULL CHECK (kind IN ('one_off', 'recurring')),
    run_at TIMESTAMPTZ,
    cron TEXT,
    timezone VARCHAR(100) NOT NULL DEFAULT 'UTC',
    next_run_at TIMESTAMPTZ,
    priority SMALLINT NOT NULL DEFAULT 5 CHECK (priority BETWEEN 0 AND 9),
    max_attempts SMALLINT NOT NULL DEFAULT 3 CHECK (max_attempts BETWEEN 1 AND 20),
    timeout_seconds INTEGER NOT NULL DEFAULT 60 CHECK (timeout_seconds BETWEEN 1 AND 3600),
    backoff_base_seconds INTEGER NOT NULL DEFAULT 5,
    backoff_max_seconds INTEGER NOT NULL DEFAULT 3600,
    misfire_policy VARCHAR(20) NOT NULL DEFAULT 'run_once'
        CHECK (misfire_policy IN ('run_once', 'skip')),
    allow_overlap BOOLEAN NOT NULL DEFAULT FALSE,
    status VARCHAR(20) NOT NULL DEFAULT 'ACTIVE'
        CHECK (status IN ('ACTIVE', 'PAUSED', 'COMPLETED', 'CANCELLED')),
    idempotency_key VARCHAR(200),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CHECK (
        (kind = 'one_off' AND run_at IS NOT NULL AND cron IS NULL)
        OR
        (kind = 'recurring' AND cron IS NOT NULL AND run_at IS NULL)
    ),
    CHECK (backoff_base_seconds > 0),
    CHECK (backoff_max_seconds >= backoff_base_seconds)
);

CREATE UNIQUE INDEX idx_jobs_idempotency_key
ON jobs (idempotency_key)
WHERE idempotency_key IS NOT NULL;

CREATE INDEX idx_jobs_status_next_run
ON jobs (status, next_run_at);


-- +goose Down

DROP TABLE IF EXISTS jobs;