package handlers

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
)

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
		t.Errorf("expected status 413, got %d", rec.Code)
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
			`{"type":"shell","kind":"one_off","scheduled_time":"2027-01-01T10:00:00Z"}`, 400},
		{"whitespace name", "application/json",
			`{"name":"   ","type":"shell","kind":"recurring","cron":"*/5 * * * *"}`, 400},
		{"name too long", "application/json",
			`{"name":"` + strings.Repeat("a", 256) + `","type":"shell","kind":"recurring","cron":"*/5 * * * *"}`, 400},
		{"missing type", "application/json",
			`{"name":"test","kind":"one_off","scheduled_time":"2027-01-01T10:00:00Z"}`, 400},
		{"missing kind", "application/json",
			`{"name":"test","type":"shell"}`, 400},
		{"invalid type", "application/json",
			`{"name":"test","type":"python","kind":"one_off","scheduled_time":"2027-01-01T10:00:00Z"}`, 400},
		{"invalid kind", "application/json",
			`{"name":"test","type":"shell","kind":"daily"}`, 400},
		{"missing scheduled time", "application/json",
			`{"name":"test","type":"shell","kind":"one_off"}`, 400},
		{"one_off with cron", "application/json",
			`{"name":"test","type":"shell","kind":"one_off","scheduled_time":"2027-01-01T10:00:00Z","cron":"*/5 * * * *"}`, 400},
		{"missing cron", "application/json",
			`{"name":"test","type":"shell","kind":"recurring"}`, 400},
		{"recurring with scheduled time", "application/json",
			`{"name":"test","type":"shell","kind":"recurring","cron":"*/5 * * * *","scheduled_time":"2027-01-01T10:00:00Z"}`, 400},
		{"invalid scheduled time", "application/json",
			`{"name":"test","type":"shell","kind":"one_off","scheduled_time":"tomorrow"}`, 400},
		{"missing payload", "application/json",
			`{"name":"test","type":"shell","kind":"recurring","cron":"*/5 * * * *"}`, 400},
		{"disallowed command", "application/json",
			`{"name":"test","type":"shell","kind":"recurring","cron":"*/5 * * * *","payload":{"command":"powershell"}}`, 400},
		{"invalid HTTP URL", "application/json",
			`{"name":"test","type":"http","kind":"recurring","cron":"*/5 * * * *","payload":{"method":"GET","url":"hello"}}`, 400},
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

			PostJobs(nil, []string{"git", "whoami"}).
				ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Errorf(
					"expected status %d, got %d. Body: %s",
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

	runAt, _ := time.Parse(
		time.RFC3339,
		"2027-01-01T10:00:00Z",
	)

	mock.ExpectQuery(`(?s)INSERT INTO jobs .*RETURNING id`).
		WithArgs(
			"test-job",
			"shell",
			[]byte(`{"command":"whoami"}`),
			"one_off",
			runAt,
			nil,
		).
		WillReturnRows(
			sqlmock.NewRows([]string{"id"}).AddRow("job-123"),
		)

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

	if rec.Code != http.StatusCreated {
		t.Errorf("expected 201, got %d: %s",
			rec.Code, rec.Body.String())
	}

	if !strings.Contains(rec.Body.String(), `"id":"job-123"`) {
		t.Errorf("missing job ID: %s", rec.Body.String())
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestPostJobs_RecurringSuccess(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	mock.ExpectQuery(`(?s)INSERT INTO jobs .*RETURNING id`).
		WithArgs(
			"recurring-job",
			"http",
			[]byte(`{"method":"GET","url":"https://example.com"}`),
			"recurring",
			nil,
			"*/5 * * * *",
		).
		WillReturnRows(
			sqlmock.NewRows([]string{"id"}).AddRow("job-456"),
		)

	body := `{
		"name":"recurring-job",
		"type":"http",
		"kind":"recurring",
		"cron":"*/5 * * * *",
		"payload":{"method":"GET","url":"https://example.com"}
	}`

	req := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/jobs",
		strings.NewReader(body),
	)

	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	rec := httptest.NewRecorder()

	PostJobs(db, nil).ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Errorf("expected 201, got %d: %s",
			rec.Code, rec.Body.String())
	}

	if !strings.Contains(rec.Body.String(), `"id":"job-456"`) {
		t.Errorf("missing job ID: %s", rec.Body.String())
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestPostJobs_DatabaseError(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	runAt, _ := time.Parse(
		time.RFC3339,
		"2027-01-01T10:00:00Z",
	)

	mock.ExpectQuery(`(?s)INSERT INTO jobs .*RETURNING id`).
		WithArgs(
			"test-job",
			"shell",
			[]byte(`{"command":"whoami"}`),
			"one_off",
			runAt,
			nil,
		).
		WillReturnError(errors.New("database insertion failed"))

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
		t.Errorf("expected 500, got %d: %s",
			rec.Code, rec.Body.String())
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

	runAt, _ := time.Parse(
		time.RFC3339,
		"2027-01-01T10:00:00Z",
	)

	mock.ExpectQuery(`(?s)INSERT INTO jobs .*RETURNING id`).
		WithArgs(
			"test-job",
			"shell",
			[]byte(`{"command":"whoami"}`),
			"one_off",
			runAt,
			nil,
		).
		WillReturnRows(sqlmock.NewRows([]string{"id"}))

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
		t.Errorf("expected 500, got %d: %s",
			rec.Code, rec.Body.String())
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}
