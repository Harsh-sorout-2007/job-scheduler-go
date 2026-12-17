package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
)

func TestPostJobs_Idempotency(t *testing.T) {
	tests := []struct {
		name       string
		existing   bool
		lookupFail bool
		commitFail bool
		wantStatus int
		wantLabel  string
	}{
		{
			name:       "new key creates job and run",
			wantStatus: http.StatusCreated,
			wantLabel:  "created",
		},
		{
			name:       "existing key returns original job without new run",
			existing:   true,
			wantStatus: http.StatusOK,
			wantLabel:  "existing",
		},
		{
			name:       "existing job lookup fails",
			existing:   true,
			lookupFail: true,
			wantStatus: http.StatusInternalServerError,
		},
		{
			name:       "existing job transaction commit fails",
			existing:   true,
			commitFail: true,
			wantStatus: http.StatusInternalServerError,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()

			const key = "report-request-001"
			const jobID = "original-job-id"

			runAt := time.Date(
				2027, 1, 1, 10, 0, 0, 0,
				time.UTC,
			)

			mock.ExpectBegin()

			insert := mock.ExpectQuery(
				`(?s)INSERT INTO jobs .*ON CONFLICT.*DO NOTHING.*RETURNING id`,
			).WithArgs(
				"idem-test",
				"http",
				[]byte(`{"method":"GET","url":"https://example.com"}`),
				"one_off",
				runAt,
				nil,
				"UTC",
				nil,
				5, 3, 60, 5, 3600, "run_once", false,
				key,
			)

			if tt.existing {
				// DO NOTHING means INSERT returns no row.
				insert.WillReturnRows(
					sqlmock.NewRows([]string{"id"}),
				)

				lookup := mock.ExpectQuery(
					`SELECT id FROM jobs WHERE idempotency_key = \$1`,
				).WithArgs(key)

				if tt.lookupFail {
					lookup.WillReturnError(
						errors.New("database lookup failed"),
					)
					mock.ExpectRollback()
				} else {
					lookup.WillReturnRows(
						sqlmock.NewRows([]string{"id"}).
							AddRow(jobID),
					)

					if tt.commitFail {
						mock.ExpectCommit().WillReturnError(
							errors.New("commit failed"),
						)
					} else {
						mock.ExpectCommit()
					}
				}

				// No run INSERT is expected for an existing key.
			} else {
				insert.WillReturnRows(
					sqlmock.NewRows([]string{"id"}).
						AddRow(jobID),
				)

				mock.ExpectExec(`INSERT INTO runs`).
					WithArgs(jobID, runAt, runAt, 5).
					WillReturnResult(sqlmock.NewResult(0, 1))

				mock.ExpectCommit()
			}

			body := `{
				"name":"idem-test",
				"type":"http",
				"kind":"one_off",
				"scheduled_time":"2027-01-01T10:00:00Z",
				"payload":{"method":"GET","url":"https://example.com"}
			}`

			req := httptest.NewRequest(
				http.MethodPost,
				"/api/v1/jobs",
				strings.NewReader(body),
			)
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Idempotency-Key", key)

			rec := httptest.NewRecorder()
			PostJobs(db, nil).ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Errorf(
					"expected %d, got %d: %s",
					tt.wantStatus,
					rec.Code,
					rec.Body.String(),
				)
			}

			if tt.wantLabel != "" {
				var result struct {
					Status string `json:"status"`
					Data   struct {
						ID string `json:"id"`
					} `json:"data"`
				}

				if err := json.Unmarshal(
					rec.Body.Bytes(),
					&result,
				); err != nil {
					t.Fatal(err)
				}

				if result.Status != tt.wantLabel {
					t.Errorf(
						"expected status %q, got %q",
						tt.wantLabel,
						result.Status,
					)
				}

				if result.Data.ID != jobID {
					t.Errorf(
						"expected job ID %q, got %q",
						jobID,
						result.Data.ID,
					)
				}
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Error(err)
			}
		})
	}
}

func TestPostJobs_IdempotencyKeyTooLong(t *testing.T) {
	body := `{
		"name":"key-validation-test",
		"type":"http",
		"kind":"one_off",
		"delay_seconds":0,
		"payload":{"method":"GET","url":"https://example.com"}
	}`

	req := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/jobs",
		strings.NewReader(body),
	)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(
		"Idempotency-Key",
		strings.Repeat("a", 201),
	)

	rec := httptest.NewRecorder()

	// A nil database is intentional: invalid input must be
	// rejected before any database operation is attempted.
	PostJobs(nil, nil).ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf(
			"expected 400, got %d: %s",
			rec.Code,
			rec.Body.String(),
		)
	}
}
