package handlers

import (
	"encoding/json"
	"testing"
)

func TestValidatePayload(t *testing.T) {
	allowlist := []string{"git", "whoami"}

	tests := []struct {
		name    string
		jobType string
		payload string
		wantErr bool
	}{
		{"missing payload", "shell", "", true},
		{"null payload", "shell", `null`, true},
		{"empty shell payload", "shell", `{}`, true},
		{"allowed command", "shell",
			`{"command":"whoami"}`, false},
		{"command with args", "shell",
			`{"command":"git","args":["status"]}`, false},
		{"disallowed command", "shell",
			`{"command":"powershell"}`, true},
		{"unknown shell field", "shell",
			`{"command":"git","unknown":1}`, true},
		{"invalid args", "shell",
			`{"command":"git","args":"status"}`, true},
		{"valid environment", "shell",
			`{"command":"git","env":{"APP_MODE":"test"}}`, false},
		{"valid HTTP GET", "http",
			`{"method":"GET","url":"https://example.com"}`, false},
		{"valid HTTP POST", "http",
			`{"method":"POST","url":"https://example.com","body":"hello"}`, false},
		{"missing method", "http",
			`{"url":"https://example.com"}`, true},
		{"invalid method", "http",
			`{"method":"HELLO","url":"https://example.com"}`, true},
		{"missing URL", "http",
			`{"method":"GET"}`, true},
		{"relative URL", "http",
			`{"method":"GET","url":"hello"}`, true},
		{"invalid scheme", "http",
			`{"method":"GET","url":"ftp://example.com"}`, true},
		{"missing host", "http",
			`{"method":"GET","url":"https://"}`, true},
		{"URL credentials", "http",
			`{"method":"GET","url":"https://user:pass@example.com"}`, true},
		{"unknown HTTP field", "http",
			`{"method":"GET","url":"https://example.com","command":"git"}`, true},
		{"invalid headers", "http",
			`{"method":"GET","url":"https://example.com","headers":{"test":123}}`, true},
		{"wrong payload type", "shell",
			`["git"]`, true},
		{"unsupported job type", "python",
			`{}`, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validatePayload(
				tt.jobType,
				json.RawMessage(tt.payload),
				allowlist,
			)

			if (err != nil) != tt.wantErr {
				t.Errorf(
					"wantErr = %v, got error = %v",
					tt.wantErr,
					err,
				)
			}
		})
	}
}

func TestValidatePayload_EmptyAllowlist(t *testing.T) {
	err := validatePayload(
		"shell",
		json.RawMessage(`{"command":"whoami"}`),
		nil,
	)

	if err == nil {
		t.Error("expected command to be rejected")
	}
}
