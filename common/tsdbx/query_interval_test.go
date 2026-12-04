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

func TestIntervalClauseAligned(t *testing.T) {
	shanghai, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		t.Fatalf("load Shanghai: %v", err)
	}
	utc := time.UTC

	cases := []struct {
		name     string
		interval time.Duration
		loc      *time.Location
		want     string
		wantErr  bool
	}{
		{
			name:     "24h UTC (no offset)",
			interval: 24 * time.Hour,
			loc:      utc,
			want:     "INTERVAL(1d, 0u)",
			wantErr:  false,
		},
		{
			name:     "24h Shanghai (UTC+8, 16h offset)",
			interval: 24 * time.Hour,
			loc:      shanghai,
			want:     "INTERVAL(1d, 57600000000u)", // 16 hours in microseconds = 57600000000µs
			wantErr:  false,
		},
		{
			name:     "24h nil location defaults to UTC",
			interval: 24 * time.Hour,
			loc:      nil,
			want:     "INTERVAL(1d, 0u)",
			wantErr:  false,
		},
		{
			name:     "1h not supported",
			interval: time.Hour,
			loc:      shanghai,
			want:     "",
			wantErr:  true,
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := IntervalClauseAligned(c.interval, c.loc)
			if c.wantErr {
				if err == nil {
					t.Fatalf("IntervalClauseAligned(%v, %v) error = nil, want error", c.interval, c.loc)
				}
				return
			}
			if err != nil {
				t.Fatalf("IntervalClauseAligned(%v, %v) error = %v, want nil", c.interval, c.loc, err)
			}
			if got != c.want {
				t.Fatalf("IntervalClauseAligned(%v, %v) = %q, want %q", c.interval, c.loc, got, c.want)
			}
		})
	}
}

func TestDayIntervalClause(t *testing.T) {
	got := DayIntervalClause()
	want := "INTERVAL(1d, 16h)"
	if got != want {
		t.Fatalf("DayIntervalClause() = %q, want %q", got, want)
	}
}
