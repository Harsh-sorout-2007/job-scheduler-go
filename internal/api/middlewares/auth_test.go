
package middlewares

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAuth(t *testing.T) {
	apiKey := "secret-key"

	tests := []struct {
		name           string
		providedKey    string
		expectedStatus int
	}{
		{
			name:           "missing API key",
			providedKey:    "",
			expectedStatus: http.StatusUnauthorized,
		},
		{
			name:           "incorrect API key",
			providedKey:    "wrong-key",
			expectedStatus: http.StatusUnauthorized,
		},
		{
			name:           "correct API key",
			providedKey:    "secret-key",
			expectedStatus: http.StatusOK,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			nextCalled := false

			next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				nextCalled = true
				w.WriteHeader(http.StatusOK)
			})

			handler := Auth(apiKey, next)

			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.Header.Set("X-API-Key", tt.providedKey)

			rec := httptest.NewRecorder()

			handler.ServeHTTP(rec, req)

			if rec.Code != tt.expectedStatus {
				t.Errorf("expected status %d, got %d",
					tt.expectedStatus, rec.Code)
			}

			if tt.expectedStatus == http.StatusOK && !nextCalled {
				t.Error("expected next handler to be called")
			}

			if tt.expectedStatus == http.StatusUnauthorized && nextCalled {
				t.Error("next handler should not be called")
			}
		})
	}
}
