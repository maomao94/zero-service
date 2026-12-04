package dbx

import (
	"context"
	"testing"
	"time"
)

func TestWithoutSQLTrace(t *testing.T) {
	if isSQLTraceDisabled(context.Background()) {
		t.Fatal("empty context should not disable SQL trace")
	}
	if !isSQLTraceDisabled(WithoutSQLTrace(context.Background())) {
		t.Fatal("WithoutSQLTrace should disable successful SQL log")
	}
}

func TestFormatSQL(t *testing.T) {
	tests := []struct {
		name  string
		query string
		args  []any
		want  string
	}{
		{
			name:  "no args",
			query: "SELECT * FROM t WHERE a = 1",
			want:  "SELECT * FROM t WHERE a = 1",
		},
		{
			name:  "string and number",
			query: "SELECT * FROM t WHERE a = ? AND b = ?",
			args:  []any{"x", int64(3)},
			want:  "SELECT * FROM t WHERE a = 'x' AND b = 3",
		},
		{
			name:  "nil and bool",
			query: "SELECT * FROM t WHERE a = ? AND b = ?",
			args:  []any{nil, true},
			want:  "SELECT * FROM t WHERE a = NULL AND b = 1",
		},
		{
			name:  "escaped string",
			query: "SELECT * FROM t WHERE a = ?",
			args:  []any{"x'y\n"},
			want:  `SELECT * FROM t WHERE a = 'x\'y\n'`,
		},
		{
			name:  "time",
			query: "SELECT * FROM t WHERE ts > ?",
			args:  []any{time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)},
			want:  "SELECT * FROM t WHERE ts > '2026-01-02 03:04:05 +0000 UTC'",
		},
		{
			name:  "placeholder inside literal is untouched",
			query: "SELECT * FROM t WHERE a = '?' AND b = ?",
			args:  []any{"x"},
			want:  "SELECT * FROM t WHERE a = '?' AND b = 'x'",
		},
		{
			name:  "missing args leaves rest unchanged",
			query: "SELECT * FROM t WHERE a = ? AND b = ?",
			args:  []any{"x"},
			want:  "SELECT * FROM t WHERE a = 'x' AND b = ?",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := formatSQL(tt.query, tt.args); got != tt.want {
				t.Fatalf("formatSQL() = %q, want %q", got, tt.want)
			}
		})
	}
}
