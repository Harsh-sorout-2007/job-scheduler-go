package handlers

import (
	"database/sql/driver"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
)

type futureTime struct{}

func (futureTime) Match(v driver.Value) bool {
	t, ok := v.(time.Time)
	return ok && t.After(time.Now()) &&
		t.Location() == time.UTC
}

func TestPostJobs_BodyTooLarge(t *testing.T) {
	body := `{"name":"` + strings.Repeat("a", 1<<20) + `"}`

	req := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/jobs",
		strings.NewReader(body),
	)
	req.Header.Set("Content-Type", "application/json")

	rec := httptest.NewRecorder()
	PostJobs(nil, nil).ServeHTTP(rec, req)

	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("expected 413, got %d", rec.Code)
	}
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

			PostJobs(nil, []string{"whoami"}).
				ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Errorf(
					"expected %d, got %d: %s",
					tt.wantStatus,
					rec.Code,
					rec.Body.String(),
				)
			}
		})
	}
}

func TestPostJobs_Success(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	runAt := time.Date(
		2027, 1, 1, 10, 0, 0, 0,
		time.UTC,
	)

	mock.ExpectBegin()

	mock.ExpectQuery(`(?s)INSERT INTO jobs .*RETURNING id`).
		WithArgs(
			"test-job",
			"shell",
			[]byte(`{"command":"whoami"}`),
			"one_off",
			runAt,
			nil,
			"UTC",
			nil,
			5, 3, 60, 5, 3600, "run_once", false,
			nil,
		).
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

	req := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/jobs",
		strings.NewReader(body),
	)
	req.Header.Set("Content-Type", "application/json")

	rec := httptest.NewRecorder()
	PostJobs(db, []string{"whoami"}).ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Errorf(
			"expected 201, got %d: %s",
			rec.Code,
			rec.Body.String(),
		)
	}

	if !strings.Contains(rec.Body.String(), `"id":"job-123"`) {
		t.Errorf("missing job ID: %s", rec.Body.String())
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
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
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()

			mock.ExpectBegin()

			mock.ExpectQuery(`(?s)INSERT INTO jobs .*RETURNING id`).
				WithArgs(
					"recurring-job",
					"http",
					[]byte(`{"method":"GET","url":"https://example.com"}`),
					"recurring",
					nil,
					"0 9 * * *",
					tt.wantZone,
					futureTime{},
					5, 3, 60, 5, 3600, "run_once", false,
					nil,
				).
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

			if rec.Code != http.StatusCreated {
				t.Errorf(
					"expected 201, got %d: %s",
					rec.Code,
					rec.Body.String(),
				)
			}

			if !strings.Contains(rec.Body.String(), `"id":"job-456"`) {
				t.Errorf("missing job ID: %s", rec.Body.String())
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Error(err)
			}
		})
	}
}

func TestPostJobs_DatabaseError(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	runAt := time.Date(
		2027, 1, 1, 10, 0, 0, 0,
		time.UTC,
	)

	mock.ExpectBegin()

	mock.ExpectQuery(`(?s)INSERT INTO jobs .*RETURNING id`).
		WithArgs(
			"test-job",
			"shell",
			[]byte(`{"command":"whoami"}`),
			"one_off",
			runAt,
			nil,
			"UTC",
			nil,
			5, 3, 60, 5, 3600, "run_once", false,
			nil,
		).
		WillReturnError(errors.New("database insertion failed"))

	mock.ExpectRollback()

	body := `{
		"name":"test-job",
		"type":"shell",
		"kind":"one_off",
		"scheduled_time":"2027-01-01T10:00:00Z",
		"payload":{"command":"whoami"}
	}`

	req := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/jobs",
		strings.NewReader(body),
	)
	req.Header.Set("Content-Type", "application/json")

	rec := httptest.NewRecorder()
	PostJobs(db, []string{"whoami"}).ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Errorf(
			"expected 500, got %d: %s",
			rec.Code,
			rec.Body.String(),
		)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestPostJobs_NoReturnedID(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	runAt := time.Date(
		2027, 1, 1, 10, 0, 0, 0,
		time.UTC,
	)

	mock.ExpectBegin()

	mock.ExpectQuery(`(?s)INSERT INTO jobs .*RETURNING id`).
		WithArgs(
			"test-job",
			"shell",
			[]byte(`{"command":"whoami"}`),
			"one_off",
			runAt,
			nil,
			"UTC",
			nil,
			5, 3, 60, 5, 3600, "run_once", false,
			nil,
		).
		WillReturnRows(sqlmock.NewRows([]string{"id"}))

	mock.ExpectRollback()

	body := `{
		"name":"test-job",
		"type":"shell",
		"kind":"one_off",
		"scheduled_time":"2027-01-01T10:00:00Z",
		"payload":{"command":"whoami"}
	}`

	req := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/jobs",
		strings.NewReader(body),
	)
	req.Header.Set("Content-Type", "application/json")

	rec := httptest.NewRecorder()
	PostJobs(db, []string{"whoami"}).ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Errorf(
			"expected 500, got %d: %s",
			rec.Code,
			rec.Body.String(),
		)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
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
			req := httptest.NewRequest(
				http.MethodPost,
				"/api/v1/jobs",
				strings.NewReader(base+tt.fields),
			)
			req.Header.Set("Content-Type", "application/json")

			rec := httptest.NewRecorder()
			PostJobs(nil, nil).ServeHTTP(rec, req)

			if rec.Code != http.StatusBadRequest {
				t.Fatalf(
					"expected 400, got %d: %s",
					rec.Code,
					rec.Body.String(),
				)
			}
		})
	}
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
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()

			now := time.Now()
			matcher := &delayTime{
				earliest: now.Add(tt.delay),
				latest:   now.Add(tt.delay + 5*time.Second),
			}

			mock.ExpectBegin()

			mock.ExpectQuery(`(?s)INSERT INTO jobs .*RETURNING id`).
				WithArgs(
					"delay-job",
					"http",
					[]byte(`{"method":"GET","url":"https://example.com"}`),
					"one_off",
					matcher,
					nil,
					"UTC",
					nil,
					tt.priority, 3, 60, 5, 3600, "run_once", false,
					nil,
				).
				WillReturnRows(
					sqlmock.NewRows([]string{"id"}).AddRow("job-delay"),
				)

			mock.ExpectExec(`INSERT INTO runs`).
				WithArgs("job-delay", matcher, matcher, tt.priority).
				WillReturnResult(sqlmock.NewResult(0, 1))

			mock.ExpectCommit()

			req := httptest.NewRequest(
				http.MethodPost,
				"/api/v1/jobs",
				strings.NewReader(tt.body),
			)
			req.Header.Set("Content-Type", "application/json")

			rec := httptest.NewRecorder()
			PostJobs(db, nil).ServeHTTP(rec, req)

			if rec.Code != http.StatusCreated {
				t.Fatalf(
					"expected 201, got %d: %s",
					rec.Code,
					rec.Body.String(),
				)
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestPostJobs_CustomSettings(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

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

	req := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/jobs",
		strings.NewReader(body),
	)
	req.Header.Set("Content-Type", "application/json")

	rec := httptest.NewRecorder()
	PostJobs(db, nil).ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf(
			"expected 201, got %d: %s",
			rec.Code,
			rec.Body.String(),
		)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestPostJobs_TransactionErrors(t *testing.T) {
	tests := []struct {
		name  string
		stage string
	}{
		{"cannot begin transaction", "begin"},
		{"run insertion fails", "run"},
		{"commit fails", "commit"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()

			failure := errors.New("internal database failure")
			runAt := time.Date(
				2027, 1, 1, 10, 0, 0, 0,
				time.UTC,
			)

			if tt.stage == "begin" {
				mock.ExpectBegin().WillReturnError(failure)
			} else {
				mock.ExpectBegin()

				mock.ExpectQuery(`(?s)INSERT INTO jobs .*RETURNING id`).
					WithArgs(
						"transaction-test",
						"shell",
						[]byte(`{"command":"whoami"}`),
						"one_off",
						runAt,
						nil,
						"UTC",
						nil,
						5, 3, 60, 5, 3600, "run_once", false,
						nil,
					).
					WillReturnRows(
						sqlmock.NewRows([]string{"id"}).AddRow("job-tx"),
					)

				runInsert := mock.ExpectExec(`INSERT INTO runs`).
					WithArgs("job-tx", runAt, runAt, 5)

				if tt.stage == "run" {
					runInsert.WillReturnError(failure)
					mock.ExpectRollback()
				} else {
					runInsert.WillReturnResult(sqlmock.NewResult(0, 1))
					mock.ExpectCommit().WillReturnError(failure)

					// After Commit is called, database/sql marks
					// the transaction done. Deferred Rollback
					// does not call the driver again.
				}
			}

			body := `{
				"name":"transaction-test",
				"type":"shell",
				"kind":"one_off",
				"scheduled_time":"2027-01-01T10:00:00Z",
				"payload":{"command":"whoami"}
			}`

			req := httptest.NewRequest(
				http.MethodPost,
				"/api/v1/jobs",
				strings.NewReader(body),
			)
			req.Header.Set("Content-Type", "application/json")

			rec := httptest.NewRecorder()
			PostJobs(db, []string{"whoami"}).ServeHTTP(rec, req)

			if rec.Code != http.StatusInternalServerError {
				t.Errorf(
					"expected 500, got %d: %s",
					rec.Code,
					rec.Body.String(),
				)
			}

			if !strings.Contains(rec.Body.String(), "Failed to create job") {
				t.Errorf(
					"expected generic creation error, got %s",
					rec.Body.String(),
				)
			}

			if strings.Contains(rec.Body.String(), failure.Error()) {
				t.Error("response exposed internal database error")
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Error(err)
			}
		})
	}
}
