package cron

import (
	"testing"
	"time"
)

func TestNextRun(t *testing.T) {
	from := time.Date(
		2027, time.January, 1,
		2, 3, 0, 0,
		time.UTC,
	)

	tests := []struct {
		name       string
		expression string
		timezone   string
		want       time.Time
	}{
		{
			name:       "every five minutes",
			expression: "*/5 * * * *",
			timezone:   "UTC",
			want: time.Date(
				2027, 1, 1, 2, 5, 0, 0,
				time.UTC,
			),
		},
		{
			name:       "daily in UTC",
			expression: "0 9 * * *",
			timezone:   "UTC",
			want: time.Date(
				2027, 1, 1, 9, 0, 0, 0,
				time.UTC,
			),
		},
		{
			name:       "daily in India",
			expression: "0 9 * * *",
			timezone:   "Asia/Kolkata",
			want: time.Date(
				2027, 1, 1, 3, 30, 0, 0,
				time.UTC,
			),
		},
		{
			name:       "default timezone",
			expression: "0 9 * * *",
			timezone:   "",
			want: time.Date(
				2027, 1, 1, 9, 0, 0, 0,
				time.UTC,
			),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := NextRun(
				tt.expression,
				tt.timezone,
				from,
			)

			if err != nil {
				t.Fatal(err)
			}

			if !got.Equal(tt.want) {
				t.Errorf(
					"expected %v, got %v",
					tt.want, got,
				)
			}

			if got.Location() != time.UTC {
				t.Error("expected UTC result")
			}
		})
	}
}

func TestNextRun_InvalidInput(t *testing.T) {
	tests := []struct {
		name       string
		expression string
		timezone   string
	}{
		{"empty cron", "", "UTC"},
		{"invalid cron", "hello", "UTC"},
		{"invalid minute", "70 * * * *", "UTC"},
		{"invalid hour", "0 25 * * *", "UTC"},
		{"invalid month", "0 9 * 13 *", "UTC"},
		{"six fields", "0 0 9 * * *", "UTC"},
		{"invalid timezone", "0 9 * * *", "Asia/Fake"},
		{"local timezone", "0 9 * * *", "Local"},
		{"impossible date", "0 9 31 2 *", "UTC"},
		{"cron descriptor", "@daily", "UTC"},
		{"inline timezone", "CRON_TZ=UTC 0 9 * * *", "UTC"},
		{"malformed timezone prefix with tabs", "TZ=UTC\t0\t9\t*\t*", "UTC"},
		{"malformed cron timezone prefix with tabs", "CRON_TZ=UTC\t0\t9\t*\t*", "UTC"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := NextRun(
				tt.expression,
				tt.timezone,
				time.Now(),
			)

			if err == nil {
				t.Error("expected an error")
			}
		})
	}
}

func TestNextRun_DaylightSaving(t *testing.T) {
	tests := []struct {
		name string
		from time.Time
		want time.Time
	}{
		{
			name: "winter",
			from: time.Date(
				2027, 1, 1, 0, 0, 0, 0,
				time.UTC,
			),
			want: time.Date(
				2027, 1, 1, 14, 0, 0, 0,
				time.UTC,
			),
		},
		{
			name: "summer",
			from: time.Date(
				2027, 7, 1, 0, 0, 0, 0,
				time.UTC,
			),
			want: time.Date(
				2027, 7, 1, 13, 0, 0, 0,
				time.UTC,
			),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := NextRun(
				"0 9 * * *",
				"America/New_York",
				tt.from,
			)

			if err != nil {
				t.Fatal(err)
			}

			if !got.Equal(tt.want) {
				t.Errorf(
					"expected %v, got %v",
					tt.want, got,
				)
			}
		})
	}
}

func TestNextRun_StrictlyAfter(t *testing.T) {
	from := time.Date(
		2027, 1, 1, 10, 5, 0, 0,
		time.UTC,
	)

	want := from.Add(5 * time.Minute)

	got, err := NextRun(
		"*/5 * * * *",
		"UTC",
		from,
	)

	if err != nil {
		t.Fatal(err)
	}

	if !got.Equal(want) {
		t.Errorf("expected %v, got %v", want, got)
	}
}
