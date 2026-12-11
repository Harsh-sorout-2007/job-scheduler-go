package middlewares

import (
	"log"
	"net/http"
	"time"
)

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func Logging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		recorder := &statusRecorder{
			ResponseWriter: w,
			status:         http.StatusOK,
		}

		next.ServeHTTP(recorder, r)
		requestID, _ := r.Context().Value(RequestIDKey).(string)
		log.Printf(
			"Request ID: %s | %s %s | Status: %d | Duration: %v",
			requestID,
			r.Method,
			r.URL.Path,
			recorder.status,
			time.Since(start),
		)

	})
}
