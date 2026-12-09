# Job Scheduler

A job-scheduling service built with Go and PostgreSQL. The project is being developed as a distributed scheduler, with a database model for jobs, scheduled runs, execution attempts, and workers.

> **Project status:** Work in progress. The current codebase provides the HTTP API foundation and job-creation endpoint. Scheduling, worker execution, retries, and distributed coordination are not implemented yet.

## Tech stack

- **Go** — HTTP server and application code
- **PostgreSQL** — persistent storage
- **pgx** — PostgreSQL driver through `database/sql`
- **Docker Compose** — local PostgreSQL instance

## Current functionality

- `GET /healthz` — checks whether the HTTP server is responding.
- `GET /readyz` — checks whether the application can reach PostgreSQL.
- `POST /api/v1/jobs` — creates a job. This route requires an API key in the `X-API-Key` request header.
- Request validation for job type (`shell` or `http`) and schedule kind (`one_off` or `recurring`).
- PostgreSQL migrations defining jobs, runs, attempts, and workers.

### Create a job

One-off job:

```bash
curl -X POST http://localhost:8080/api/v1/jobs \
  -H "Content-Type: application/json" \
  -H "X-API-Key: your-api-key" \
  -d '{
    "name": "example-one-off-job",
    "type": "http",
    "kind": "one_off",
    "scheduled_time": "2027-01-01T10:00:00Z"
  }'
```

Recurring job:

```bash
curl -X POST http://localhost:8080/api/v1/jobs \
  -H "Content-Type: application/json" \
  -H "X-API-Key: your-api-key" \
  -d '{
    "name": "example-recurring-job",
    "type": "http",
    "kind": "recurring",
    "cron": "*/5 * * * *"
  }'
```

The `scheduled_time` value must use RFC3339 format. A one-off job requires `scheduled_time` and must not include `cron`; a recurring job requires `cron` and must not include `scheduled_time`.

## Getting started

### Prerequisites

- Go version **1.27.4** or later
- Docker and Docker Compose
- [Goose](https://github.com/pressly/goose) CLI for applying the SQL migrations

### 1. Start PostgreSQL

The repository includes a Compose service for PostgreSQL:

```bash
docker compose up -d postgres
```

PostgreSQL is exposed on port `5433` on your machine and uses the following local development database settings from `docker-compose.yml`:

- Database: `job_scheduler`
- User: `scheduler`
- Password: `scheduler123`

These credentials are for local development only.

### 2. Configure environment variables

Set the required variables before starting the server:

```bash
export DATABASE_URL="postgres://scheduler:scheduler123@localhost:5433/job_scheduler?sslmode=disable"
export API_KEY="replace-this-with-a-local-api-key"
```

On Windows PowerShell, use:

```powershell
$env:DATABASE_URL = "postgres://scheduler:scheduler123@localhost:5433/job_scheduler?sslmode=disable"
$env:API_KEY = "replace-this-with-a-local-api-key"
```

The HTTP server listens on `:8080` by default. Override this with `HTTP_ADDR` if needed.

### 3. Apply database migrations

Run the migrations in order using Goose:

```bash
goose -dir migrations postgres "$DATABASE_URL" up
```

### 4. Start the API server

From the repository root:

```bash
go run ./cmd/server
```

The server should now be available at `http://localhost:8080`.

### 5. Check the server

```bash
curl http://localhost:8080/healthz
curl http://localhost:8080/readyz
```

The readiness endpoint returns an unavailable response if PostgreSQL cannot be reached.

## Database structure

The SQL migrations currently define four tables:

| Table | Purpose |
| --- | --- |
| `jobs` | Job definitions, schedule details, execution settings, and status |
| `runs` | Individual scheduled executions of a job |
| `attempts` | Execution attempt history and outcomes |
| `workers` | Worker identity and heartbeat timestamps |

The schema includes fields and constraints for one-off and recurring schedules, priorities, attempt limits, timeouts, backoff settings, misfire handling, overlap control, and idempotency keys. These are database foundations; the corresponding runtime behavior is still under development.

## Project layout

```text
.
├── cmd/
│   ├── jobctl/          # CLI entry point (not implemented yet)
│   └── server/          # HTTP server entry point
├── internal/
│   ├── api/
│   │   ├── handlers/    # Health, readiness, and job handlers
│   │   ├── middlewares/ # API-key authentication
│   │   ├── response/    # HTTP response helpers
│   │   └── router/      # HTTP route registration
│   ├── config/          # Environment-based configuration
│   ├── models/          # Job model
│   └── store/           # PostgreSQL connection
├── migrations/          # Ordered PostgreSQL schema migrations
├── docker-compose.yml
├── Dockerfile
└── go.mod
```

## Development

Run the existing tests with:

```bash
go test ./...
```

The repository also includes an Air configuration file for live reloading during development.

## License

This project is licensed under the MIT License. See [LICENSE](LICENSE).
