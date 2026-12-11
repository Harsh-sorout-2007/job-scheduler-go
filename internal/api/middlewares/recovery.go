package middlewares

import (
	"job-scheduler/internal/api/response"
	"log"
	"net/http"
)

func Recovery(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if err := recover(); err != nil {
				log.Printf("Panic Recovered: %v", err)
				response.Error(w, http.StatusInternalServerError, "Internal server Error")
			}
		}()
		next.ServeHTTP(w, r)
	})
}
