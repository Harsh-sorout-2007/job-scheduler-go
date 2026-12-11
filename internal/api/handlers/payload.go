package handlers

import (
	"bytes"
	"encoding/json"
	"fmt"
	"job-scheduler/internal/models"
	"net/http"
	"net/url"
	"strings"
)

func validatePayload(jobType string, raw json.RawMessage, allowList []string) error {
	if len(raw) == 0 || string(raw) == "null" {
		return fmt.Errorf("Payload is required")
	}

	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()

	switch jobType {
	case "shell":
		var payload models.ShellPayload

		if err := decoder.Decode(&payload); err != nil {
			return fmt.Errorf("invalid shell payload %w", err)
		}

		if strings.TrimSpace(payload.Command) == "" {
			return fmt.Errorf("command is required")
		}

		allowed := false

		for _, command := range allowList {
			if command == payload.Command {
				allowed = true
				break
			}
		}

		if !allowed {
			return fmt.Errorf("Command is not allowed")
		}

	case "http":
		var payload models.HTTPPayload

		if err := decoder.Decode(&payload); err != nil {
			return fmt.Errorf("invalid HTTP payload: %w", err)
		}

		switch payload.Method {
		case http.MethodGet,
			http.MethodPost,
			http.MethodPut,
			http.MethodPatch,
			http.MethodDelete,
			http.MethodHead,
			http.MethodOptions:
		default:
			return fmt.Errorf("invalid HTTP method")
		}

		parsedURL, err := url.Parse(payload.URL)

		if err != nil ||
			parsedURL.Hostname() == "" ||
			(parsedURL.Scheme != "http" &&
				parsedURL.Scheme != "https") {
			return fmt.Errorf("a valid HTTP or HTTPS URL is required")
		}

		if parsedURL.User != nil {
			return fmt.Errorf("URL must not contain credentials")
		}
	default:
		return fmt.Errorf("unsupported job type")
	}

	return nil
}
