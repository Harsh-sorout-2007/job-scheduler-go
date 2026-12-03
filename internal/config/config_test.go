package config

import (
	"testing"
	"time"
)

func TestLoadMissingDatabaseURL(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	t.Setenv("API_KEY", "test-secret")

	_, err := Load()

	if err == nil {
		t.Error("expected error when DATABASE_URL is missing")
	}
}

func TestLoadMissingAPIKey(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://test")
	t.Setenv("API_KEY", "")

	_, err := Load()

	if err == nil {
		t.Error("expected error when API_KEY is missing")
	}
}

func TestLoadDefaults(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://test")
	t.Setenv("API_KEY", "test-secret")

	for _, key := range []string{
		"HTTP_ADDR", "ROLE", "WORKER_CONCURRENCY",
		"MAX_OUTPUT_BYTES", "RETENTION_DAYS",
		"POLL_INTERVAL", "LEASE_DURATION",
		"HEARTBEAT_INTERVAL", "REAPER_INTERVAL",
		"SHUTDOWN_TIMEOUT", "SHELL_ALLOWLIST",
	} {
		t.Setenv(key, "")
	}

	cfg, err := Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if cfg.HTTPAddr != ":8080" ||
		cfg.Role != "all" ||
		cfg.WorkerConcurrency != 4 ||
		cfg.MaxOutputBytes != 65536 ||
		cfg.RetentionDays != 30 ||
		cfg.PollInterval != time.Second ||
		cfg.LeaseDuration != 30*time.Second ||
		cfg.HeartbeatInterval != 10*time.Second ||
		cfg.ReaperInterval != 10*time.Second ||
		cfg.ShutdownTimeout != 30*time.Second {
		t.Errorf("unexpected defaults: %+v", cfg)
	}
}

func TestLoadInvalidWorkerConcurrency(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://test")
	t.Setenv("API_KEY", "test-secret")
	t.Setenv("WORKER_CONCURRENCY", "-2")

	_, err := Load()
	if err == nil {
		t.Error("expected error for invalid WORKER_CONCURRENCY")
	}
}

func TestLoadInvalidMaxOutputBytes(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://test")
	t.Setenv("API_KEY", "test-secret")
	t.Setenv("MAX_OUTPUT_BYTES", "abc")

	_, err := Load()
	if err == nil {
		t.Error("expected error for invalid MAX_OUTPUT_BYTES")
	}
}

func TestLoadInvalidRetentionDays(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://test")
	t.Setenv("API_KEY", "test-secret")
	t.Setenv("RETENTION_DAYS", "0")

	_, err := Load()
	if err == nil {
		t.Error("expected error for invalid RETENTION_DAYS")
	}
}

func TestLoadInvalidPollInterval(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://test")
	t.Setenv("API_KEY", "test-secret")
	t.Setenv("POLL_INTERVAL", "abc")

	_, err := Load()
	if err == nil {
		t.Error("expected error for invalid POLL_INTERVAL")
	}
}

func TestLoadInvalidRole(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://test")
	t.Setenv("API_KEY", "test-secret")
	t.Setenv("ROLE", "unknown")

	_, err := Load()
	if err == nil {
		t.Error("expected error for invalid ROLE")
	}
}

func TestLoadHeartbeatMustBeLessThanLease(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://test")
	t.Setenv("API_KEY", "test-secret")
	t.Setenv("LEASE_DURATION", "10s")
	t.Setenv("HEARTBEAT_INTERVAL", "10s")

	_, err := Load()
	if err == nil {
		t.Error("expected error when heartbeat equals lease duration")
	}
}

func TestLoadShellAllowlist(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://test")
	t.Setenv("API_KEY", "test-secret")
	t.Setenv("SHELL_ALLOWLIST", "echo, python, go")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	expected := []string{"echo", "python", "go"}

	if len(cfg.ShellAllowlist) != len(expected) {
		t.Fatalf("expected %d commands, got %d", len(expected), len(cfg.ShellAllowlist))
	}

	for i, command := range expected {
		if cfg.ShellAllowlist[i] != command {
			t.Errorf("expected %q, got %q", command, cfg.ShellAllowlist[i])
		}
	}
}
