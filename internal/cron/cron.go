package cron

import (
	"fmt"
	"strings"
	"time"

	_ "time/tzdata"

	robcron "github.com/robfig/cron/v3"
)

func NextRun(expression string, timeZone string, from time.Time) (time.Time, error) {
	expression = strings.TrimSpace(expression)

	if len(strings.Fields(expression)) != 5 {
		return time.Time{}, fmt.Errorf("cron must contain exactly five field")
	}

	if strings.HasPrefix(expression, "TZ=") ||
		strings.HasPrefix(expression, "CRON_TZ=") {
		return time.Time{}, fmt.Errorf("timezone must be provided separately")
	}

	if timeZone == "" {
		timeZone = "UTC"
	}

	if timeZone == "Local" {
		return time.Time{}, fmt.Errorf("use an explicit timezone instead of local")
	}

	location, err := time.LoadLocation(timeZone)
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid timezone: %w", err)
	}

	schedule, err := robcron.ParseStandard(expression)
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid cron expression: %w", err)
	}

	next := schedule.Next(from.In(location))

	if next.IsZero() {
		return time.Time{}, fmt.Errorf("no upcoming execution time found")
	}

	return next.UTC(), nil
}
