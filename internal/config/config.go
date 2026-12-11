package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

type Config struct {
	DatabaseURL       string
	APIKey            string
	HTTPAddr          string
	WorkerConcurrency int
	Role              string
	MaxOutputBytes    int
	RetentionDays     int
	PollInterval      time.Duration
	LeaseDuration     time.Duration
	HeartbeatInterval time.Duration
	ReaperInterval    time.Duration
	ShutdownTimeout   time.Duration
	ShellAllowlist    []string
}

func Load() (Config, error) {
	_ = godotenv.Load()
	databaseURL := os.Getenv("DATABASE_URL")
	apiKey := os.Getenv("API_KEY")
	if databaseURL == "" {
		return Config{}, errors.New("DATABASE_URL is required")
	}

	if apiKey == "" {
		return Config{}, errors.New("API_KEY is required")
	}

	//HTTP_ADDR
	httpAddr := os.Getenv("HTTP_ADDR")
	if httpAddr == "" {
		httpAddr = ":8080"
	}

	//ROLE
	role := os.Getenv("ROLE")
	if role == "" {
		role = "all"
	}

	if role != "all" && role != "api" && role != "scheduler" && role != "worker" {
		return Config{}, fmt.Errorf("invalid ROLE: %s", role)
	}

	//WORKER_CONCURRENCY
	workerConcurrency := os.Getenv("WORKER_CONCURRENCY")
	if workerConcurrency == "" {
		workerConcurrency = "4"
	}
	workerConcurrencyInt, err := strconv.Atoi(workerConcurrency)
	if err != nil {
		return Config{}, fmt.Errorf("invalid WORKER_CONCURRENCY: %w", err)
	}

	if workerConcurrencyInt <= 0 {
		return Config{}, fmt.Errorf("WORKER_CONCURRENCY must be greater than 0")
	}

	//MAX_OUTPUT_BYTES
	maxOutputBytes := os.Getenv("MAX_OUTPUT_BYTES")
	if maxOutputBytes == "" {
		maxOutputBytes = "65536"
	}

	maxOutputBytesInt, err := strconv.Atoi(maxOutputBytes)
	if err != nil {
		return Config{}, fmt.Errorf("invalid MAX_OUTPUT_BYTES: %w", err)
	}
	if maxOutputBytesInt <= 0 {
		return Config{}, fmt.Errorf("MAX_OUTPUT_BYTES must be greater than 0")
	}

	//RETENTION_DAYS
	retentionDays := os.Getenv("RETENTION_DAYS")
	if retentionDays == "" {
		retentionDays = "30"
	}

	retentionDaysInt, err := strconv.Atoi(retentionDays)
	if err != nil {
		return Config{}, fmt.Errorf("invalid RETENTION_DAYS: %w", err)
	}

	if retentionDaysInt <= 0 {
		return Config{}, fmt.Errorf("RETENTION_DAYS must be greater than 0")
	}

	//POLL_INTERVAL
	pollInterval := os.Getenv("POLL_INTERVAL")
	if pollInterval == "" {
		pollInterval = "1s"
	}

	pollIntervalDuration, err := time.ParseDuration(pollInterval)
	if err != nil {
		return Config{}, fmt.Errorf("invalid POLL_INTERVAL: %w", err)
	}

	if pollIntervalDuration <= 0 {
		return Config{}, fmt.Errorf("POLL_INTERVAL must be greater than 0")
	}

	// LEASE_DURATION
	leaseDuration := os.Getenv("LEASE_DURATION")
	if leaseDuration == "" {
		leaseDuration = "30s"
	}

	leaseDurationValue, err := time.ParseDuration(leaseDuration)
	if err != nil {
		return Config{}, fmt.Errorf("invalid LEASE_DURATION: %w", err)
	}
	if leaseDurationValue <= 0 {
		return Config{}, fmt.Errorf("LEASE_DURATION must be greater than 0")
	}

	// HEARTBEAT_INTERVAL
	heartbeatInterval := os.Getenv("HEARTBEAT_INTERVAL")
	if heartbeatInterval == "" {
		heartbeatInterval = "10s"
	}

	heartbeatIntervalValue, err := time.ParseDuration(heartbeatInterval)
	if err != nil {
		return Config{}, fmt.Errorf("invalid HEARTBEAT_INTERVAL: %w", err)
	}
	if heartbeatIntervalValue <= 0 {
		return Config{}, fmt.Errorf("HEARTBEAT_INTERVAL must be greater than 0")
	}

	// REAPER_INTERVAL
	reaperInterval := os.Getenv("REAPER_INTERVAL")
	if reaperInterval == "" {
		reaperInterval = "10s"
	}

	reaperIntervalValue, err := time.ParseDuration(reaperInterval)
	if err != nil {
		return Config{}, fmt.Errorf("invalid REAPER_INTERVAL: %w", err)
	}
	if reaperIntervalValue <= 0 {
		return Config{}, fmt.Errorf("REAPER_INTERVAL must be greater than 0")
	}

	// SHUTDOWN_TIMEOUT
	shutdownTimeout := os.Getenv("SHUTDOWN_TIMEOUT")
	if shutdownTimeout == "" {
		shutdownTimeout = "30s"
	}

	shutdownTimeoutValue, err := time.ParseDuration(shutdownTimeout)
	if err != nil {
		return Config{}, fmt.Errorf("invalid SHUTDOWN_TIMEOUT: %w", err)
	}
	if shutdownTimeoutValue <= 0 {
		return Config{}, fmt.Errorf("SHUTDOWN_TIMEOUT must be greater than 0")
	}

	if heartbeatIntervalValue >= leaseDurationValue {
		return Config{}, fmt.Errorf("HEARTBEAT_INTERVAL must be less than LEASE_DURATION")
	}

	shellAllowlist := os.Getenv("SHELL_ALLOWLIST")
	var allowedCommands []string

	if shellAllowlist != "" {
		commands := strings.Split(shellAllowlist, ",")

		for _, command := range commands {
			command = strings.TrimSpace(command)
			if command != "" {
				allowedCommands = append(allowedCommands, command)
			}
		}
	}
	return Config{
		DatabaseURL:       databaseURL,
		APIKey:            apiKey,
		HTTPAddr:          httpAddr,
		Role:              role,
		WorkerConcurrency: workerConcurrencyInt,
		MaxOutputBytes:    maxOutputBytesInt,
		RetentionDays:     retentionDaysInt,
		PollInterval:      pollIntervalDuration,
		LeaseDuration:     leaseDurationValue,
		HeartbeatInterval: heartbeatIntervalValue,
		ReaperInterval:    reaperIntervalValue,
		ShutdownTimeout:   shutdownTimeoutValue,
		ShellAllowlist:    allowedCommands,
	}, nil
}
