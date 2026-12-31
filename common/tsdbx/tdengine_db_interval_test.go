package tsdbx

import (
	"testing"
	"time"
)

func TestIntervalClause(t *testing.T) {
	cases := []struct {
		name     string
		interval time.Duration
		want     string
	}{
		{name: "1 minute", interval: time.Minute, want: "INTERVAL(60000000u)"},
		{name: "1 hour", interval: time.Hour, want: "INTERVAL(3600000000u)"},
		{name: "24 hours", interval: 24 * time.Hour, want: "INTERVAL(86400000000u)"},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := IntervalClause(c.interval)
			if got != c.want {
				t.Fatalf("IntervalClause(%v) = %q, want %q", c.interval, got, c.want)
			}
		})
	}
}

func TestIntervalClauseWithOffset(t *testing.T) {
	cases := []struct {
		name     string
		interval time.Duration
		tzOffset time.Duration
		want     string
	}{
		{name: "1 minute", interval: time.Minute, tzOffset: 8 * time.Hour, want: "INTERVAL(60000000u)"},
		{name: "1 hour", interval: time.Hour, tzOffset: 8 * time.Hour, want: "INTERVAL(3600000000u)"},
		{name: "6 hours", interval: 6 * time.Hour, tzOffset: 8 * time.Hour, want: "INTERVAL(21600000000u, 14400000000u)"},
		{name: "12 hours", interval: 12 * time.Hour, tzOffset: 8 * time.Hour, want: "INTERVAL(43200000000u, 14400000000u)"},
		{name: "45 minutes", interval: 45 * time.Minute, tzOffset: 8 * time.Hour, want: "INTERVAL(2700000000u, 900000000u)"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := IntervalClauseWithOffset(c.interval, c.tzOffset); got != c.want {
				t.Fatalf("IntervalClauseWithOffset(%v, %v) = %q, want %q", c.interval, c.tzOffset, got, c.want)
			}
		})
	}
}

func TestDayIntervalClause(t *testing.T) {
	got := DayIntervalClause()
	want := "INTERVAL(1d)"
	if got != want {
		t.Fatalf("DayIntervalClause() = %q, want %q", got, want)
	}
}
