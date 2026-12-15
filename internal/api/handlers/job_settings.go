package handlers

import "errors"

func validateJobSettings(req CreateJobRequest) error {
	if req.Priority < 0 || req.Priority > 9 {
		return errors.New("priority must be between 0 and 9")
	}

	if req.MaxAttempts < 1 || req.MaxAttempts > 20 {
		return errors.New("max_attempts must be between 1 and 20")
	}

	if req.TimeoutSeconds < 1 || req.TimeoutSeconds > 3600 {
		return errors.New("timeout seconds must be between 1 and 3600")
	}

	if req.BackoffBaseSeconds < 1 || req.BackoffBaseSeconds > 3600 {
		return errors.New("backoff_base_seconds must be between 1 and 3600")
	}

	if req.BackoffMaxSeconds < req.BackoffBaseSeconds {
		return errors.New("backoff_max_seconds must be at least backoff_base_seconds")
	}

	if req.MisfirePolicy != "run_once" && req.MisfirePolicy != "skip" {
		return errors.New("misfire_policy must be run_once or skip")
	}

	return nil
}
