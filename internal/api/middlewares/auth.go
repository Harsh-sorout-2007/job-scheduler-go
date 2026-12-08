package middlewares

import (
	"crypto/subtle"
	"job-scheduler/internal/api/response"
	"net/http"
)

func Auth(apiKey string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		providedKey := r.Header.Get("X-API-Key")

		if subtle.ConstantTimeCompare(
			[]byte(providedKey),
			[]byte(apiKey),
		) != 1 {
			response.Error(w, http.StatusUnauthorized, "Unauthorized")
			return
		}

		next.ServeHTTP(w, r)
	})
}
