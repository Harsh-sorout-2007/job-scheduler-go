package handlers

import (
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"job-scheduler/internal/models"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
)

// Shared test helpers.

func newJobTestDB(t *testing.T) (*sql.DB, sqlmock.Sqlmock) {
	t.Helper()

	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
		db.Close()
	})

	return db, mock
}

func serveJobTestRequest(
	handler http.HandlerFunc,
	method string,
	path string,
	body string,
	id string,
) *httptest.ResponseRecorder {
	req := httptest.NewRequest(
		method,
		path,
		strings.NewReader(body),
	)

	req.Header.Set("Content-Type", "application/json")

	if id != "" {
		req.SetPathValue("id", id)
	}

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	return rec
}

func assertJobTestStatus(
	t *testing.T,
	rec *httptest.ResponseRecorder,
	want int,
) {
	t.Helper()

	if rec.Code != want {
		t.Fatalf(
			"expected status %d, got %d: %s",
			want,
			rec.Code,
			rec.Body.String(),
		)
	}
}

func jobTestDefaultArgs(
	name string,
	jobType string,
	payload string,
	kind string,
	runAt driver.Value,
	cron driver.Value,
	timezone string,
	nextRunAt driver.Value,
) []driver.Value {
	return []driver.Value{
		name,
		jobType,
		[]byte(payload),
		kind,
		runAt,
		cron,
		timezone,
		nextRunAt,
		5,
		3,
		60,
		5,
		3600,
		"run_once",
		false,
		nil,
	}
}

type futureTime struct{}

func (futureTime) Match(v driver.Value) bool {
	got, ok := v.(time.Time)

	return ok &&
		got.After(time.Now()) &&
		got.Location() == time.UTC
}

type delayTime struct {
	earliest time.Time
	latest   time.Time
	captured time.Time
}

func (d *delayTime) Match(v driver.Value) bool {
	got, ok := v.(time.Time)

	if !ok || got.Location() != time.UTC {
		return false
	}

	if !d.captured.IsZero() {
		return got.Equal(d.captured)
	}

	if got.Before(d.earliest) || got.After(d.latest) {
		return false
	}

	d.captured = got
	return true
}

// POST /api/v1/jobs tests.

func TestPostJobs_BodyTooLarge(t *testing.T) {
	body := `{"name":"` + strings.Repeat("a", 1<<20) + `"}`

	rec := serveJobTestRequest(
		PostJobs(nil, nil),
		http.MethodPost,
		"/api/v1/jobs",
		body,
		"",
	)

	assertJobTestStatus(t, rec, http.StatusRequestEntityTooLarge)
}

func TestPostJobs_Validation(t *testing.T) {
	tests := []struct {
		name        string
		contentType string
		body        string
		wantStatus  int
	}{
		{"missing content type", "", `{}`, 415},
		{"invalid content type", "text/plain", `{}`, 415},
		{"invalid JSON", "application/json", `{"name":invalid}`, 400},
		{"empty body", "application/json", "", 400},
		{"unknown field", "application/json", `{"unknown":123}`, 400},
		{"multiple objects", "application/json", `{} {}`, 400},
		{"trailing data", "application/json", `{} invalid`, 400},

		{"missing name", "application/json",
			`{"type":"shell","kind":"one_off","scheduled_time":"2027-01-01T10:00:00Z","payload":{"command":"whoami"}}`, 400},

		{"whitespace name", "application/json",
			`{"name":"   ","type":"shell","kind":"recurring","cron":"*/5 * * * *","payload":{"command":"whoami"}}`, 400},

		{"name too long", "application/json",
			`{"name":"` + strings.Repeat("a", 256) + `","type":"shell","kind":"recurring","cron":"*/5 * * * *","payload":{"command":"whoami"}}`, 400},

		{"missing type", "application/json",
			`{"name":"test","kind":"one_off","scheduled_time":"2027-01-01T10:00:00Z"}`, 400},

		{"missing kind", "application/json",
			`{"name":"test","type":"shell","payload":{"command":"whoami"}}`, 400},

		{"invalid type", "application/json",
			`{"name":"test","type":"python","kind":"one_off","scheduled_time":"2027-01-01T10:00:00Z"}`, 400},

		{"invalid kind", "application/json",
			`{"name":"test","type":"shell","kind":"daily","payload":{"command":"whoami"}}`, 400},

		{"missing scheduled time", "application/json",
			`{"name":"test","type":"shell","kind":"one_off","payload":{"command":"whoami"}}`, 400},

		{"one_off with cron", "application/json",
			`{"name":"test","type":"shell","kind":"one_off","scheduled_time":"2027-01-01T10:00:00Z","cron":"*/5 * * * *","payload":{"command":"whoami"}}`, 400},

		{"missing cron", "application/json",
			`{"name":"test","type":"shell","kind":"recurring","payload":{"command":"whoami"}}`, 400},

		{"recurring with scheduled time", "application/json",
			`{"name":"test","type":"shell","kind":"recurring","cron":"*/5 * * * *","scheduled_time":"2027-01-01T10:00:00Z","payload":{"command":"whoami"}}`, 400},

		{"invalid scheduled time", "application/json",
			`{"name":"test","type":"shell","kind":"one_off","scheduled_time":"tomorrow","payload":{"command":"whoami"}}`, 400},

		{"missing payload", "application/json",
			`{"name":"test","type":"shell","kind":"recurring","cron":"*/5 * * * *"}`, 400},

		{"disallowed command", "application/json",
			`{"name":"test","type":"shell","kind":"recurring","cron":"*/5 * * * *","payload":{"command":"powershell"}}`, 400},

		{"invalid HTTP URL", "application/json",
			`{"name":"test","type":"http","kind":"recurring","cron":"*/5 * * * *","payload":{"method":"GET","url":"hello"}}`, 400},

		{"invalid cron expression", "application/json",
			`{"name":"test","type":"shell","kind":"recurring","cron":"70 * * * *","payload":{"command":"whoami"}}`, 400},

		{"invalid timezone", "application/json",
			`{"name":"test","type":"shell","kind":"recurring","cron":"0 9 * * *","timezone":"Asia/Fake","payload":{"command":"whoami"}}`, 400},

		{"one_off with timezone", "application/json",
			`{"name":"test","type":"shell","kind":"one_off","scheduled_time":"2027-01-01T10:00:00Z","timezone":"Asia/Kolkata","payload":{"command":"whoami"}}`, 400},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(
				http.MethodPost,
				"/api/v1/jobs",
				strings.NewReader(tt.body),
			)

			if tt.contentType != "" {
				req.Header.Set("Content-Type", tt.contentType)
			}

			rec := httptest.NewRecorder()
			PostJobs(nil, []string{"whoami"}).ServeHTTP(rec, req)

			assertJobTestStatus(t, rec, tt.wantStatus)
		})
	}
}

func TestPostJobs_Success(t *testing.T) {
	db, mock := newJobTestDB(t)

	runAt := time.Date(
		2027, 1, 1, 10, 0, 0, 0,
		time.UTC,
	)

	args := jobTestDefaultArgs(
		"test-job",
		"shell",
		`{"command":"whoami"}`,
		"one_off",
		runAt,
		nil,
		"UTC",
		nil,
	)

	mock.ExpectBegin()

	mock.ExpectQuery(`(?s)INSERT INTO jobs .*RETURNING id`).
		WithArgs(args...).
		WillReturnRows(
			sqlmock.NewRows([]string{"id"}).AddRow("job-123"),
		)

	mock.ExpectExec(`INSERT INTO runs`).
		WithArgs("job-123", runAt, runAt, 5).
		WillReturnResult(sqlmock.NewResult(0, 1))

	mock.ExpectCommit()

	body := `{
		"name":"test-job",
		"type":"shell",
		"kind":"one_off",
		"scheduled_time":"2027-01-01T15:30:00+05:30",
		"payload":{"command":"whoami"}
	}`

	rec := serveJobTestRequest(
		PostJobs(db, []string{"whoami"}),
		http.MethodPost,
		"/api/v1/jobs",
		body,
		"",
	)

	assertJobTestStatus(t, rec, http.StatusCreated)

	if !strings.Contains(rec.Body.String(), `"id":"job-123"`) {
		t.Errorf("missing job ID: %s", rec.Body.String())
	}
}

func TestPostJobs_RecurringSuccess(t *testing.T) {
	tests := []struct {
		name     string
		timezone string
		wantZone string
	}{
		{"default timezone", "", "UTC"},
		{"India timezone", "Asia/Kolkata", "Asia/Kolkata"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, mock := newJobTestDB(t)

			args := jobTestDefaultArgs(
				"recurring-job",
				"http",
				`{"method":"GET","url":"https://example.com"}`,
				"recurring",
				nil,
				"0 9 * * *",
				tt.wantZone,
				futureTime{},
			)

			mock.ExpectBegin()

			mock.ExpectQuery(`(?s)INSERT INTO jobs .*RETURNING id`).
				WithArgs(args...).
				WillReturnRows(
					sqlmock.NewRows([]string{"id"}).AddRow("job-456"),
				)

			mock.ExpectCommit()

			body := `{
				"name":"recurring-job",
				"type":"http",
				"kind":"recurring",
				"cron":"0 9 * * *",
				"timezone":"` + tt.timezone + `",
				"payload":{"method":"GET","url":"https://example.com"}
			}`

			req := httptest.NewRequest(
				http.MethodPost,
				"/api/v1/jobs",
				strings.NewReader(body),
			)
			req.Header.Set(
				"Content-Type",
				"application/json; charset=utf-8",
			)

			rec := httptest.NewRecorder()
			PostJobs(db, nil).ServeHTTP(rec, req)

			assertJobTestStatus(t, rec, http.StatusCreated)

			if !strings.Contains(rec.Body.String(), `"id":"job-456"`) {
				t.Errorf("missing job ID: %s", rec.Body.String())
			}
		})
	}
}

func TestPostJobs_SettingsAndDelayValidation(t *testing.T) {
	const base = `{"name":"settings-test","type":"http","payload":{"method":"GET","url":"https://example.com"}`

	tests := []struct {
		name   string
		fields string
	}{
		{"priority below zero", `,"kind":"one_off","delay_seconds":0,"priority":-1}`},
		{"priority above nine", `,"kind":"one_off","delay_seconds":0,"priority":10}`},
		{"zero attempts", `,"kind":"one_off","delay_seconds":0,"max_attempts":0}`},
		{"too many attempts", `,"kind":"one_off","delay_seconds":0,"max_attempts":21}`},
		{"zero timeout", `,"kind":"one_off","delay_seconds":0,"timeout_seconds":0}`},
		{"timeout too large", `,"kind":"one_off","delay_seconds":0,"timeout_seconds":3601}`},
		{"zero backoff base", `,"kind":"one_off","delay_seconds":0,"backoff_base_seconds":0}`},
		{"backoff base too large", `,"kind":"one_off","delay_seconds":0,"backoff_base_seconds":3601,"backoff_max_seconds":4000}`},
		{"max backoff below base", `,"kind":"one_off","delay_seconds":0,"backoff_base_seconds":5,"backoff_max_seconds":4}`},
		{"max exceeds postgres integer", `,"kind":"one_off","delay_seconds":0,"backoff_max_seconds":2147483648}`},
		{"invalid misfire", `,"kind":"recurring","cron":"0 9 * * *","misfire_policy":"catch_up"}`},
		{"negative delay", `,"kind":"one_off","delay_seconds":-1}`},
		{"delay overflows duration", `,"kind":"one_off","delay_seconds":9223372037}`},
		{"delay with scheduled time", `,"kind":"one_off","delay_seconds":0,"scheduled_time":"2027-01-01T10:00:00Z"}`},
		{"delay with recurring", `,"kind":"recurring","cron":"0 9 * * *","delay_seconds":0}`},
		{"delay with cron", `,"kind":"one_off","delay_seconds":30,"cron":"0 9 * * *"}`},
		{"delay with timezone", `,"kind":"one_off","delay_seconds":30,"timezone":"Asia/Kolkata"}`},
		{"fractional delay", `,"kind":"one_off","delay_seconds":1.5}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := serveJobTestRequest(
				PostJobs(nil, nil),
				http.MethodPost,
				"/api/v1/jobs",
				base+tt.fields,
				"",
			)

			assertJobTestStatus(t, rec, http.StatusBadRequest)
		})
	}
}

func TestPostJobs_DelaySuccess(t *testing.T) {
	tests := []struct {
		name     string
		body     string
		delay    time.Duration
		priority int
	}{
		{
			name:     "immediate",
			body:     `{"name":"delay-job","type":"http","kind":"one_off","delay_seconds":0,"priority":0,"payload":{"method":"GET","url":"https://example.com"}}`,
			delay:    0,
			priority: 0,
		},
		{
			name:     "delayed",
			body:     `{"name":"delay-job","type":"http","kind":"one_off","delay_seconds":30,"payload":{"method":"GET","url":"https://example.com"}}`,
			delay:    30 * time.Second,
			priority: 5,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, mock := newJobTestDB(t)

			now := time.Now()
			matcher := &delayTime{
				earliest: now.Add(tt.delay),
				latest:   now.Add(tt.delay + 5*time.Second),
			}

			args := jobTestDefaultArgs(
				"delay-job",
				"http",
				`{"method":"GET","url":"https://example.com"}`,
				"one_off",
				matcher,
				nil,
				"UTC",
				nil,
			)
			args[8] = tt.priority

			mock.ExpectBegin()

			mock.ExpectQuery(`(?s)INSERT INTO jobs .*RETURNING id`).
				WithArgs(args...).
				WillReturnRows(
					sqlmock.NewRows([]string{"id"}).AddRow("job-delay"),
				)

			mock.ExpectExec(`INSERT INTO runs`).
				WithArgs("job-delay", matcher, matcher, tt.priority).
				WillReturnResult(sqlmock.NewResult(0, 1))

			mock.ExpectCommit()

			rec := serveJobTestRequest(
				PostJobs(db, nil),
				http.MethodPost,
				"/api/v1/jobs",
				tt.body,
				"",
			)

			assertJobTestStatus(t, rec, http.StatusCreated)
		})
	}
}

func TestPostJobs_CustomSettings(t *testing.T) {
	db, mock := newJobTestDB(t)

	mock.ExpectBegin()

	mock.ExpectQuery(`(?s)INSERT INTO jobs .*RETURNING id`).
		WithArgs(
			"custom-job",
			"http",
			[]byte(`{"method":"GET","url":"https://example.com"}`),
			"recurring",
			nil,
			"0 9 * * *",
			"Asia/Kolkata",
			futureTime{},
			9, 20, 3600, 3600, 7200, "skip", true,
			nil,
		).
		WillReturnRows(
			sqlmock.NewRows([]string{"id"}).AddRow("job-custom"),
		)

	mock.ExpectCommit()

	body := `{
		"name":"custom-job",
		"type":"http",
		"kind":"recurring",
		"cron":"0 9 * * *",
		"timezone":"Asia/Kolkata",
		"payload":{"method":"GET","url":"https://example.com"},
		"priority":9,
		"max_attempts":20,
		"timeout_seconds":3600,
		"backoff_base_seconds":3600,
		"backoff_max_seconds":7200,
		"misfire_policy":"skip",
		"allow_overlap":true
	}`

	rec := serveJobTestRequest(
		PostJobs(db, nil),
		http.MethodPost,
		"/api/v1/jobs",
		body,
		"",
	)

	assertJobTestStatus(t, rec, http.StatusCreated)
}

func TestPostJobs_TransactionErrors(t *testing.T) {
	tests := []struct {
		name  string
		stage string
	}{
		{"cannot begin transaction", "begin"},
		{"job insertion fails", "job"},
		{"job insertion returns no ID", "no_id"},
		{"run insertion fails", "run"},
		{"commit fails", "commit"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, mock := newJobTestDB(t)

			failure := errors.New("internal database failure")
			runAt := time.Date(
				2027, 1, 1, 10, 0, 0, 0,
				time.UTC,
			)

			if tt.stage == "begin" {
				mock.ExpectBegin().WillReturnError(failure)
			} else {
				mock.ExpectBegin()

				args := jobTestDefaultArgs(
					"transaction-test",
					"shell",
					`{"command":"whoami"}`,
					"one_off",
					runAt,
					nil,
					"UTC",
					nil,
				)

				insert := mock.ExpectQuery(
					`(?s)INSERT INTO jobs .*RETURNING id`,
				).WithArgs(args...)

				switch tt.stage {
				case "job":
					insert.WillReturnError(failure)
					mock.ExpectRollback()

				case "no_id":
					insert.WillReturnRows(
						sqlmock.NewRows([]string{"id"}),
					)
					mock.ExpectRollback()

				default:
					insert.WillReturnRows(
						sqlmock.NewRows([]string{"id"}).
							AddRow("job-tx"),
					)

					runInsert := mock.ExpectExec(`INSERT INTO runs`).
						WithArgs("job-tx", runAt, runAt, 5)

					if tt.stage == "run" {
						runInsert.WillReturnError(failure)
						mock.ExpectRollback()
					} else {
						runInsert.WillReturnResult(
							sqlmock.NewResult(0, 1),
						)
						mock.ExpectCommit().WillReturnError(failure)
					}
				}
			}

			body := `{
				"name":"transaction-test",
				"type":"shell",
				"kind":"one_off",
				"scheduled_time":"2027-01-01T10:00:00Z",
				"payload":{"command":"whoami"}
			}`

			rec := serveJobTestRequest(
				PostJobs(db, []string{"whoami"}),
				http.MethodPost,
				"/api/v1/jobs",
				body,
				"",
			)

			assertJobTestStatus(
				t,
				rec,
				http.StatusInternalServerError,
			)

			if !strings.Contains(
				rec.Body.String(),
				"Failed to create job",
			) {
				t.Errorf(
					"expected generic creation error, got %s",
					rec.Body.String(),
				)
			}

			if strings.Contains(rec.Body.String(), failure.Error()) {
				t.Error("response exposed internal database error")
			}
		})
	}
}

// GET /api/v1/jobs/{id} tests.

func TestGetJob_InvalidID(t *testing.T) {
	tests := []struct {
		name string
		id   string
	}{
		{"missing ID", ""},
		{"invalid UUID", "hello"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := serveJobTestRequest(
				GetJob(nil),
				http.MethodGet,
				"/api/v1/jobs/"+tt.id,
				"",
				tt.id,
			)

			assertJobTestStatus(t, rec, http.StatusBadRequest)
		})
	}
}

func TestGetJob_Success(t *testing.T) {
	const jobID = "10d27e9a-be76-4203-b040-5a4973d4754b"

	tests := []struct {
		name string
		kind string
	}{
		{"one-off job", "one_off"},
		{"recurring job", "recurring"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, mock := newJobTestDB(t)

			scheduled := time.Date(
				2027, 1, 1, 10, 0, 0, 0,
				time.UTC,
			)
			created := scheduled.Add(-time.Hour)
			payload := `{"method":"GET","url":"https://example.com"}`

			var runAt driver.Value
			var cron driver.Value
			var nextRunAt driver.Value

			if tt.kind == "one_off" {
				runAt = scheduled
			} else {
				cron = "0 10 * * *"
				nextRunAt = scheduled
			}

			rows := sqlmock.NewRows([]string{
				"id",
				"name",
				"type",
				"payload",
				"kind",
				"run_at",
				"cron",
				"timezone",
				"next_run_at",
				"priority",
				"max_attempts",
				"timeout_seconds",
				"backoff_base_seconds",
				"backoff_max_seconds",
				"misfire_policy",
				"allow_overlap",
				"status",
				"idempotency_key",
				"created_at",
				"updated_at",
			}).AddRow(
				jobID,
				"Get job test",
				"http",
				[]byte(payload),
				tt.kind,
				runAt,
				cron,
				"UTC",
				nextRunAt,
				5,
				3,
				60,
				5,
				3600,
				"run_once",
				false,
				"ACTIVE",
				nil,
				created,
				created,
			)

			mock.ExpectQuery(
				`(?s)SELECT .*FROM jobs WHERE id\s*=\s*\$1`,
			).
				WithArgs(jobID).
				WillReturnRows(rows)

			rec := serveJobTestRequest(
				GetJob(db),
				http.MethodGet,
				"/api/v1/jobs/"+jobID,
				"",
				jobID,
			)

			assertJobTestStatus(t, rec, http.StatusOK)

			var result struct {
				Status string     `json:"status"`
				Data   models.Job `json:"data"`
			}

			if err := json.Unmarshal(
				rec.Body.Bytes(),
				&result,
			); err != nil {
				t.Fatal(err)
			}

			if result.Status != "success" {
				t.Errorf(
					"expected status success, got %q",
					result.Status,
				)
			}

			job := result.Data

			if job.ID != jobID ||
				job.Name != "Get job test" ||
				job.Type != "http" ||
				job.Kind != tt.kind ||
				job.Timezone != "UTC" ||
				job.Status != "ACTIVE" {
				t.Errorf("unexpected job details: %+v", job)
			}

			if job.Priority != 5 ||
				job.MaxAttempts != 3 ||
				job.TimeoutSeconds != 60 ||
				job.BackoffBaseSeconds != 5 ||
				job.BackoffMaxSeconds != 3600 ||
				job.MisfirePolicy != "run_once" ||
				job.AllowOverlap {
				t.Errorf("unexpected settings: %+v", job)
			}

			if job.IdempotencyKey != nil {
				t.Error("expected nil idempotency key")
			}

			if !job.CreatedAt.Equal(created) ||
				!job.UpdatedAt.Equal(created) {
				t.Error("unexpected creation or update time")
			}

			var gotPayload map[string]string

			if err := json.Unmarshal(
				job.Payload,
				&gotPayload,
			); err != nil {
				t.Fatal(err)
			}

			if gotPayload["method"] != "GET" ||
				gotPayload["url"] != "https://example.com" {
				t.Errorf("unexpected payload: %v", gotPayload)
			}

			if tt.kind == "one_off" {
				if job.RunAt == nil ||
					!job.RunAt.Equal(scheduled) {
					t.Error("expected the one-off execution time")
				}

				if job.Cron != nil || job.NextRunAt != nil {
					t.Error(
						"one-off job must not have cron or next_run_at",
					)
				}
			} else {
				if job.RunAt != nil {
					t.Error("recurring job must not have run_at")
				}

				if job.Cron == nil ||
					*job.Cron != "0 10 * * *" {
					t.Error("unexpected cron expression")
				}

				if job.NextRunAt == nil ||
					!job.NextRunAt.Equal(scheduled) {
					t.Error("unexpected next execution time")
				}
			}
		})
	}
}

func TestGetJob_Errors(t *testing.T) {
	const jobID = "10d27e9a-be76-4203-b040-5a4973d4754b"

	tests := []struct {
		name        string
		dbError     error
		wantStatus  int
		wantMessage string
	}{
		{
			name:        "job not found",
			dbError:     sql.ErrNoRows,
			wantStatus:  http.StatusNotFound,
			wantMessage: "job not found",
		},
		{
			name:        "database failure",
			dbError:     errors.New("private database error"),
			wantStatus:  http.StatusInternalServerError,
			wantMessage: "failed to get job",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, mock := newJobTestDB(t)

			mock.ExpectQuery(
				`(?s)SELECT .*FROM jobs WHERE id\s*=\s*\$1`,
			).
				WithArgs(jobID).
				WillReturnError(tt.dbError)

			rec := serveJobTestRequest(
				GetJob(db),
				http.MethodGet,
				"/api/v1/jobs/"+jobID,
				"",
				jobID,
			)

			assertJobTestStatus(t, rec, tt.wantStatus)

			var result struct {
				Status  string `json:"status"`
				Message string `json:"message"`
			}

			if err := json.Unmarshal(
				rec.Body.Bytes(),
				&result,
			); err != nil {
				t.Fatal(err)
			}

			if result.Status != "error" ||
				result.Message != tt.wantMessage {
				t.Errorf(
					"unexpected error response: %+v",
					result,
				)
			}
		})
	}
}

var listJobsTestColumns = []string{
	"id",
	"name",
	"type",
	"payload",
	"kind",
	"run_at",
	"cron",
	"timezone",
	"next_run_at",
	"priority",
	"max_attempts",
	"timeout_seconds",
	"backoff_base_seconds",
	"backoff_max_seconds",
	"misfire_policy",
	"allow_overlap",
	"status",
	"idempotency_key",
	"created_at",
	"updated_at",
}

func listJobsTestRow(
	id string,
	created time.Time,
) []driver.Value {
	return []driver.Value{
		id,
		"List test job",
		"http",
		[]byte(`{"method":"GET","url":"https://example.com"}`),
		"one_off",
		created.Add(time.Hour),
		nil,
		"UTC",
		nil,
		5,
		3,
		60,
		5,
		3600,
		"run_once",
		false,
		"ACTIVE",
		nil,
		created,
		created,
	}
}

func TestListJobs_InvalidParameters(t *testing.T) {
	tests := []struct {
		name  string
		query string
	}{
		{"invalid status", "?status=INVALID"},
		{"invalid type", "?type=python"},
		{"zero limit", "?limit=0"},
		{"negative limit", "?limit=-1"},
		{"limit above maximum", "?limit=101"},
		{"non-numeric limit", "?limit=hello"},
		{"fractional limit", "?limit=1.5"},
		{"overflowing limit", "?limit=999999999999999999999999"},
		{"negative offset", "?offset=-1"},
		{"non-numeric offset", "?offset=hello"},
		{"fractional offset", "?offset=1.5"},
		{"overflowing offset", "?offset=999999999999999999999999"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Invalid parameters must be rejected before
			// attempting to access a database.
			rec := serveJobTestRequest(
				ListJobs(nil),
				http.MethodGet,
				"/api/v1/jobs"+tt.query,
				"",
				"",
			)

			assertJobTestStatus(t, rec, http.StatusBadRequest)
		})
	}
}

func TestListJobs_Success(t *testing.T) {
	tests := []struct {
		name       string
		query      string
		wantStatus string
		wantType   string
		wantLimit  int
		wantOffset int
		rowCount   int
	}{
		{
			name:      "default pagination",
			wantLimit: 20,
			rowCount:  2,
		},
		{
			name:       "status filter",
			query:      "?status=ACTIVE",
			wantStatus: "ACTIVE",
			wantLimit:  20,
			rowCount:   1,
		},
		{
			name:      "type filter",
			query:     "?type=http",
			wantType:  "http",
			wantLimit: 20,
			rowCount:  1,
		},
		{
			name:       "combined filters and pagination",
			query:      "?status=ACTIVE&type=http&limit=2&offset=4",
			wantStatus: "ACTIVE",
			wantType:   "http",
			wantLimit:  2,
			wantOffset: 4,
			rowCount:   2,
		},
		{
			name:      "minimum limit",
			query:     "?limit=1",
			wantLimit: 1,
			rowCount:  1,
		},
		{
			name:      "maximum limit",
			query:     "?limit=100",
			wantLimit: 100,
			rowCount:  1,
		},
		{
			name:      "empty result",
			wantLimit: 20,
			rowCount:  0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, mock := newJobTestDB(t)

			created := time.Date(
				2027, 1, 1, 10, 0, 0, 0,
				time.UTC,
			)

			ids := []string{
				"10d27e9a-be76-4203-b040-5a4973d4754b",
				"20d27e9a-be76-4203-b040-5a4973d4754b",
			}

			rows := sqlmock.NewRows(listJobsTestColumns)

			for i := 0; i < tt.rowCount; i++ {
				row := listJobsTestRow(
					ids[i],
					created.Add(-time.Duration(i)*time.Hour),
				)
				rows.AddRow(row...)
			}

			mock.ExpectQuery(
				`(?s)SELECT .*FROM jobs.*LIMIT\s+\$3\s+OFFSET\s+\$4`,
			).
				WithArgs(
					tt.wantStatus,
					tt.wantType,
					tt.wantLimit,
					tt.wantOffset,
				).
				WillReturnRows(rows).
				RowsWillBeClosed()

			rec := serveJobTestRequest(
				ListJobs(db),
				http.MethodGet,
				"/api/v1/jobs"+tt.query,
				"",
				"",
			)

			assertJobTestStatus(t, rec, http.StatusOK)

			var result struct {
				Status     string       `json:"status"`
				Data       []models.Job `json:"data"`
				Pagination struct {
					Limit  int `json:"limit"`
					Offset int `json:"offset"`
				} `json:"pagination"`
			}

			if err := json.Unmarshal(
				rec.Body.Bytes(),
				&result,
			); err != nil {
				t.Fatal(err)
			}

			if result.Status != "success" {
				t.Errorf(
					"expected status success, got %q",
					result.Status,
				)
			}

			if result.Data == nil {
				t.Fatal("expected a JSON array, not null or missing data")
			}

			if len(result.Data) != tt.rowCount {
				t.Fatalf(
					"expected %d jobs, got %d",
					tt.rowCount,
					len(result.Data),
				)
			}

			if result.Pagination.Limit != tt.wantLimit ||
				result.Pagination.Offset != tt.wantOffset {
				t.Errorf(
					"unexpected pagination: %+v",
					result.Pagination,
				)
			}

			for i, job := range result.Data {
				if job.ID != ids[i] {
					t.Errorf(
						"job %d: expected ID %q, got %q",
						i,
						ids[i],
						job.ID,
					)
				}

				if job.Name != "List test job" ||
					job.Type != "http" ||
					job.Kind != "one_off" ||
					job.Status != "ACTIVE" {
					t.Errorf(
						"unexpected job details: %+v",
						job,
					)
				}

				wantCreated := created.Add(
					-time.Duration(i) * time.Hour,
				)

				if !job.CreatedAt.Equal(wantCreated) ||
					!job.UpdatedAt.Equal(wantCreated) {
					t.Errorf("job %d: unexpected timestamps", i)
				}

				if job.RunAt == nil ||
					!job.RunAt.Equal(wantCreated.Add(time.Hour)) {
					t.Errorf("job %d: unexpected run_at", i)
				}

				if job.Cron != nil ||
					job.NextRunAt != nil ||
					job.IdempotencyKey != nil {
					t.Errorf(
						"job %d: expected nullable fields to be nil",
						i,
					)
				}

				if job.Priority != 5 ||
					job.MaxAttempts != 3 ||
					job.TimeoutSeconds != 60 ||
					job.BackoffBaseSeconds != 5 ||
					job.BackoffMaxSeconds != 3600 ||
					job.MisfirePolicy != "run_once" ||
					job.AllowOverlap ||
					job.Timezone != "UTC" {
					t.Errorf(
						"job %d: unexpected settings: %+v",
						i,
						job,
					)
				}

				var payload map[string]string

				if err := json.Unmarshal(
					job.Payload,
					&payload,
				); err != nil {
					t.Fatal(err)
				}

				if payload["method"] != "GET" ||
					payload["url"] != "https://example.com" {
					t.Errorf(
						"job %d: unexpected payload: %v",
						i,
						payload,
					)
				}
			}
		})
	}
}

func TestListJobs_Errors(t *testing.T) {
	tests := []struct {
		name  string
		stage string
	}{
		{"query fails", "query"},
		{"row scanning fails", "scan"},
		{"reading later row fails", "iteration"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, mock := newJobTestDB(t)

			failure := errors.New("private database failure")

			expected := mock.ExpectQuery(
				`(?s)SELECT .*FROM jobs.*LIMIT\s+\$3\s+OFFSET\s+\$4`,
			).WithArgs("", "", 20, 0)

			if tt.stage == "query" {
				expected.WillReturnError(failure)
			} else {
				created := time.Date(
					2027, 1, 1, 10, 0, 0, 0,
					time.UTC,
				)

				row := listJobsTestRow("job-1", created)
				rows := sqlmock.NewRows(listJobsTestColumns)

				if tt.stage == "scan" {
					// Priority must be numeric. This forces
					// Scan to fail when filling the Job.
					row[9] = "not-a-number"
					rows.AddRow(row...)
				} else {
					rows.AddRow(row...)
					rows.AddRow(
						listJobsTestRow("job-2", created)...,
					)

					// The first row succeeds, but reading
					// the second row fails.
					rows.RowError(1, failure)
				}

				expected.
					WillReturnRows(rows).
					RowsWillBeClosed()
			}

			rec := serveJobTestRequest(
				ListJobs(db),
				http.MethodGet,
				"/api/v1/jobs",
				"",
				"",
			)

			assertJobTestStatus(
				t,
				rec,
				http.StatusInternalServerError,
			)

			var result struct {
				Status  string          `json:"status"`
				Message string          `json:"message"`
				Data    json.RawMessage `json:"data"`
			}

			if err := json.Unmarshal(
				rec.Body.Bytes(),
				&result,
			); err != nil {
				t.Fatal(err)
			}

			if result.Status != "error" ||
				result.Message != "failed to list jobs" {
				t.Errorf(
					"unexpected error response: %+v",
					result,
				)
			}

			if len(result.Data) != 0 {
				t.Error("error response must not return partial job data")
			}

			if strings.Contains(rec.Body.String(), failure.Error()) {
				t.Error("response exposed an internal database error")
			}
		})
	}
}
