package router

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHealthRouteRejectsPost(t *testing.T) {
	handler := New(nil, "test-key", nil)

	req := httptest.NewRequest(http.MethodPost, "/healthz", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("expected status %d, got %d",
			http.StatusMethodNotAllowed, rec.Code)
	}
}
