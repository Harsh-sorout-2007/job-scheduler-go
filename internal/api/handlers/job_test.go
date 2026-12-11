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
	// Create a request body larger than 1 MiB.
	body := strings.NewReader(strings.Repeat("a", (1<<20)+1))

	req := httptest.NewRequest(http.MethodPost, "/api/v1/jobs", body)
	rec := httptest.NewRecorder()

	handler := PostJobs(nil)
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Errorf(
			"expected status %d, got %d",
			http.StatusRequestEntityTooLarge,
			rec.Code,
		)
	}
}

func TestPostJobs_InvalidJSON(t *testing.T) {
	body := strings.NewReader(`{"name": "test", invalid}`)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/jobs", body)
	rec := httptest.NewRecorder()

	handler := PostJobs(nil)
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected status %d, got %d",
			http.StatusBadRequest, rec.Code)
	}
}

func TestPostJobs_Validation(t *testing.T) {
	tests := []struct {
		name       string
		body       string
		wantStatus int
	}{
		{
			name:       "missing name",
			body:       `{"type":"shell","kind":"one_off","scheduled_time":"2026-12-12T10:00:00Z"}`,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "missing type",
			body:       `{"name":"test","kind":"one_off","scheduled_time":"2026-12-12T10:00:00Z"}`,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "missing kind",
			body:       `{"name":"test","type":"shell","scheduled_time":"2026-12-12T10:00:00Z"}`,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "invalid type",
			body:       `{"name":"test","type":"python","kind":"one_off","scheduled_time":"2026-12-12T10:00:00Z"}`,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "invalid kind",
			body:       `{"name":"test","type":"shell","kind":"daily"}`,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "one_off without scheduled_time",
			body:       `{"name":"test","type":"shell","kind":"one_off"}`,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "recurring without cron",
			body:       `{"name":"test","type":"shell","kind":"recurring"}`,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "invalid scheduled_time",
			body:       `{"name":"test","type":"shell","kind":"one_off","scheduled_time":"tomorrow"}`,
			wantStatus: http.StatusBadRequest,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(
				http.MethodPost,
				"/api/v1/jobs",
				strings.NewReader(tt.body),
			)
			rec := httptest.NewRecorder()

			handler := PostJobs(nil)
			handler.ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Errorf("expected status %d, got %d",
					tt.wantStatus, rec.Code)
			}
		})
	}
}

func TestPostJobs_Success(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create mock database: %v", err)
	}
	defer db.Close()

	scheduledTime := "2026-12-12T10:00:00Z"
	runAt, _ := time.Parse(time.RFC3339, scheduledTime)

	mock.ExpectQuery(`(?s)INSERT INTO jobs .*RETURNING id`).
		WithArgs(
			"test-job",
			"shell",
			sqlmock.AnyArg(),
			"one_off",
			runAt,
			nil,
		).
		WillReturnRows(
			sqlmock.NewRows([]string{"id"}).AddRow("job-123"),
		)

	body := `{
		"name": "test-job",
		"type": "shell",
		"kind": "one_off",
		"scheduled_time": "2026-12-12T10:00:00Z"
	}`

	req := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/jobs",
		strings.NewReader(body),
	)
	rec := httptest.NewRecorder()

	PostJobs(db).ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Errorf("expected status 201, got %d. Body: %s",
			rec.Code, rec.Body.String())
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unfulfilled expectations: %v", err)
	}
}

func TestPostJobs_DatabaseError(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create mock database: %v", err)
	}
	defer db.Close()

	runAt, _ := time.Parse(
		time.RFC3339,
		"2026-12-12T10:00:00Z",
	)

	mock.ExpectQuery(`(?s)INSERT INTO jobs .*RETURNING id`).
		WithArgs(
			"test-job",
			"shell",
			sqlmock.AnyArg(),
			"one_off",
			runAt,
			nil,
		).
		WillReturnError(errors.New("database insertion failed"))

	body := `{
		"name": "test-job",
		"type": "shell",
		"kind": "one_off",
		"scheduled_time": "2026-12-12T10:00:00Z"
	}`

	req := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/jobs",
		strings.NewReader(body),
	)
	rec := httptest.NewRecorder()

	PostJobs(db).ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("expected status 500, got %d. Body: %s",
			rec.Code, rec.Body.String())
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unfulfilled expectations: %v", err)
	}
}

func TestPostJobs_RecurringSuccess(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create mock database: %v", err)
	}
	defer db.Close()

	cron := "*/5 * * * *"

	mock.ExpectQuery(`(?s)INSERT INTO jobs .*RETURNING id`).
		WithArgs(
			"recurring-job",
			"shell",
			sqlmock.AnyArg(),
			"recurring",
			nil,
			cron,
		).
		WillReturnRows(
			sqlmock.NewRows([]string{"id"}).AddRow("job-456"),
		)

	body := `{
		"name": "recurring-job",
		"type": "shell",
		"kind": "recurring",
		"cron": "*/5 * * * *"
	}`

	req := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/jobs",
		strings.NewReader(body),
	)
	rec := httptest.NewRecorder()

	PostJobs(db).ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Errorf("expected status 201, got %d. Body: %s",
			rec.Code, rec.Body.String())
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unfulfilled expectations: %v", err)
	}
}

func TestPostJobs_NoReturnedID(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create mock database: %v", err)
	}
	defer db.Close()

	runAt, _ := time.Parse(
		time.RFC3339,
		"2026-12-12T10:00:00Z",
	)

	mock.ExpectQuery(`(?s)INSERT INTO jobs .*RETURNING id`).
		WithArgs(
			"test-job",
			"shell",
			sqlmock.AnyArg(),
			"one_off",
			runAt,
			nil,
		).
		WillReturnRows(
			sqlmock.NewRows([]string{"id"}),
		)

	body := `{
		"name": "test-job",
		"type": "shell",
		"kind": "one_off",
		"scheduled_time": "2026-12-12T10:00:00Z"
	}`

	req := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/jobs",
		strings.NewReader(body),
	)
	rec := httptest.NewRecorder()

	PostJobs(db).ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("expected status 500, got %d. Body: %s",
			http.StatusInternalServerError, rec.Body.String())
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unfulfilled expectations: %v", err)
	}
}
