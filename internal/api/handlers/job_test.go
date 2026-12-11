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

	PostJobs(nil).ServeHTTP(rec, req)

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
		{
			name:        "missing content type",
			contentType: "",
			body:        `{}`,
			wantStatus:  http.StatusUnsupportedMediaType,
		},
		{
			name:        "invalid content type",
			contentType: "text/plain",
			body:        `{}`,
			wantStatus:  http.StatusUnsupportedMediaType,
		},
		{
			name:        "invalid JSON",
			contentType: "application/json",
			body:        `{"name":"test", invalid}`,
			wantStatus:  http.StatusBadRequest,
		},
		{
			name:        "empty body",
			contentType: "application/json",
			body:        "",
			wantStatus:  http.StatusBadRequest,
		},
		{
			name:        "unknown JSON field",
			contentType: "application/json",
			body: `{
				"name":"test",
				"type":"shell",
				"kind":"recurring",
				"cron":"*/5 * * * *",
				"unknown":123
			}`,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:        "multiple JSON objects",
			contentType: "application/json",
			body:        `{"name":"job1"} {"name":"job2"}`,
			wantStatus:  http.StatusBadRequest,
		},
		{
			name:        "trailing invalid data",
			contentType: "application/json",
			body:        `{"name":"job1"} invalid`,
			wantStatus:  http.StatusBadRequest,
		},
		{
			name:        "missing name",
			contentType: "application/json",
			body: `{
				"type":"shell",
				"kind":"one_off",
				"scheduled_time":"2027-01-01T10:00:00Z"
			}`,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:        "whitespace name",
			contentType: "application/json",
			body: `{
				"name":"   ",
				"type":"shell",
				"kind":"recurring",
				"cron":"*/5 * * * *"
			}`,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:        "name too long",
			contentType: "application/json",
			body: `{"name":"` + strings.Repeat("a", 256) +
				`","type":"shell","kind":"recurring",
				"cron":"*/5 * * * *"}`,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:        "missing type",
			contentType: "application/json",
			body: `{
				"name":"test",
				"kind":"one_off",
				"scheduled_time":"2027-01-01T10:00:00Z"
			}`,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:        "missing kind",
			contentType: "application/json",
			body: `{
				"name":"test",
				"type":"shell",
				"scheduled_time":"2027-01-01T10:00:00Z"
			}`,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:        "invalid type",
			contentType: "application/json",
			body: `{
				"name":"test",
				"type":"python",
				"kind":"one_off",
				"scheduled_time":"2027-01-01T10:00:00Z"
			}`,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:        "invalid kind",
			contentType: "application/json",
			body: `{
				"name":"test",
				"type":"shell",
				"kind":"daily"
			}`,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:        "one_off without scheduled_time",
			contentType: "application/json",
			body: `{
				"name":"test",
				"type":"shell",
				"kind":"one_off"
			}`,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:        "one_off with cron",
			contentType: "application/json",
			body: `{
				"name":"test",
				"type":"shell",
				"kind":"one_off",
				"scheduled_time":"2027-01-01T10:00:00Z",
				"cron":"*/5 * * * *"
			}`,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:        "recurring without cron",
			contentType: "application/json",
			body: `{
				"name":"test",
				"type":"shell",
				"kind":"recurring"
			}`,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:        "recurring with scheduled_time",
			contentType: "application/json",
			body: `{
				"name":"test",
				"type":"shell",
				"kind":"recurring",
				"cron":"*/5 * * * *",
				"scheduled_time":"2027-01-01T10:00:00Z"
			}`,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:        "invalid scheduled_time",
			contentType: "application/json",
			body: `{
				"name":"test",
				"type":"shell",
				"kind":"one_off",
				"scheduled_time":"tomorrow"
			}`,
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

			if tt.contentType != "" {
				req.Header.Set("Content-Type", tt.contentType)
			}

			rec := httptest.NewRecorder()

			PostJobs(nil).ServeHTTP(rec, req)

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
		t.Fatalf("failed to create mock database: %v", err)
	}
	defer db.Close()

	scheduledTime := "2027-01-01T10:00:00Z"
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
		"name":"test-job",
		"type":"shell",
		"kind":"one_off",
		"scheduled_time":"2027-01-01T10:00:00Z"
	}`

	req := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/jobs",
		strings.NewReader(body),
	)

	req.Header.Set("Content-Type", "application/json")

	rec := httptest.NewRecorder()

	PostJobs(db).ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Errorf("expected status 201, got %d. Body: %s",
			rec.Code, rec.Body.String())
	}

	if !strings.Contains(rec.Body.String(), `"id":"job-123"`) {
		t.Errorf("expected job ID in response, got %s",
			rec.Body.String())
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
		"name":"recurring-job",
		"type":"shell",
		"kind":"recurring",
		"cron":"*/5 * * * *"
	}`

	req := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/jobs",
		strings.NewReader(body),
	)

	req.Header.Set("Content-Type", "application/json; charset=utf-8")

	rec := httptest.NewRecorder()

	PostJobs(db).ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Errorf("expected status 201, got %d. Body: %s",
			rec.Code, rec.Body.String())
	}

	if !strings.Contains(rec.Body.String(), `"id":"job-456"`) {
		t.Errorf("expected job ID in response, got %s",
			rec.Body.String())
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
		"2027-01-01T10:00:00Z",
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
		"name":"test-job",
		"type":"shell",
		"kind":"one_off",
		"scheduled_time":"2027-01-01T10:00:00Z"
	}`

	req := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/jobs",
		strings.NewReader(body),
	)

	req.Header.Set("Content-Type", "application/json")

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

func TestPostJobs_NoReturnedID(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create mock database: %v", err)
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
			sqlmock.AnyArg(),
			"one_off",
			runAt,
			nil,
		).
		WillReturnRows(
			sqlmock.NewRows([]string{"id"}),
		)

	body := `{
		"name":"test-job",
		"type":"shell",
		"kind":"one_off",
		"scheduled_time":"2027-01-01T10:00:00Z"
	}`

	req := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/jobs",
		strings.NewReader(body),
	)

	req.Header.Set("Content-Type", "application/json")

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
