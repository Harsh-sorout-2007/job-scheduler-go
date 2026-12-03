-- +goose Up

CREATE TABLE attempts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    run_id UUID NOT NULL REFERENCES runs(id) ON DELETE CASCADE,
    attempt_number INTEGER NOT NULL,
    worker_id UUID,
    started_at TIMESTAMPTZ NOT NULL,
    finished_at TIMESTAMPTZ,
    outcome VARCHAR(20) NOT NULL
        CHECK (outcome IN ('SUCCESS', 'FAILED', 'TIMEOUT', 'LOST', 'CANCELLED', 'INTERRUPTED')),
    exit_code INTEGER,
    http_status INTEGER,
    error TEXT,
    output TEXT,

    UNIQUE (run_id, attempt_number)
);


-- +goose Down

DROP TABLE IF EXISTS attempts;