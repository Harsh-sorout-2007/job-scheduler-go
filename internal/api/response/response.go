package response

import (
    "encoding/json"
    "net/http"
)

type ErrorResponse struct {
    Status  string `json:"status"`
    Message string `json:"message"`
}

func JSON(w http.ResponseWriter, statusCode int, data any) {
    w.Header().Set("Content-Type", "application/json")
    w.WriteHeader(statusCode)

    if err := json.NewEncoder(w).Encode(data); err != nil {
        return
    }
}

func Error(w http.ResponseWriter, statusCode int, message string) {
    JSON(w, statusCode, ErrorResponse{
        Status:  "error",
        Message: message,
    })
}