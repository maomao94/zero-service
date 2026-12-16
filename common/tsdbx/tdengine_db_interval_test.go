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

func TestDayIntervalClause(t *testing.T) {
	got := DayIntervalClause()
	want := "INTERVAL(1d)"
	if got != want {
		t.Fatalf("DayIntervalClause() = %q, want %q", got, want)
	}
}
