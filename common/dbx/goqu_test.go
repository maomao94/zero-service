package dbx

import (
	"context"
	"testing"
	"time"

	"github.com/doug-martin/goqu/v9"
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

func TestGoquDialectForGorm(t *testing.T) {
	if got := GoquDialectForGorm(nil); got != "default" {
		t.Fatalf("GoquDialectForGorm(nil) = %q, want default", got)
	}
	cases := map[string]string{
		"mysql":    string(DatabaseTypeMySQL),
		"sqlite":   string(DatabaseTypeSQLite),
		"postgres": "default",
		"dm":       "default",
		"kingbase": "default",
		"unknown":  "default",
	}
	for dialectorName, want := range cases {
		if got := goquDialectForGormDialectorName(dialectorName); got != want {
			t.Fatalf("dialect %q = %q, want %q", dialectorName, got, want)
		}
	}
}

func TestGoquExpressionSQLUsesQuestionPlaceholders(t *testing.T) {
	expr := goqu.Case().Value(goqu.C("id")).When("id1", "v1").Else(goqu.C("name"))
	sql, args, err := GoquExpressionSQL(nil, expr)
	if err != nil {
		t.Fatalf("GoquExpressionSQL error: %v", err)
	}
	wantSQL := `CASE "id" WHEN ? THEN ? ELSE "name" END`
	if sql != wantSQL {
		t.Fatalf("sql = %q, want %q", sql, wantSQL)
	}
	if len(args) != 2 || args[0] != "id1" || args[1] != "v1" {
		t.Fatalf("args = %#v", args)
	}
}
