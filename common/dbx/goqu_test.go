package dbx

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/doug-martin/goqu/v9"
	"github.com/zeromicro/go-zero/core/logx"
)

func TestWithoutSQLTrace(t *testing.T) {
	if isSQLTraceDisabled(context.Background()) {
		t.Fatal("empty context should not disable SQL trace")
	}
	if !isSQLTraceDisabled(WithoutSQLTrace(context.Background())) {
		t.Fatal("WithoutSQLTrace should disable successful SQL log")
	}
}

func TestTraceSQLDatabaseLogAddsDriverField(t *testing.T) {
	var buf bytes.Buffer
	logx.SetWriter(logx.NewWriter(&buf))
	defer logx.Reset()

	d := &traceSQLDatabase{fields: []logx.LogField{logx.Field("driver", "tdengine")}}
	d.log(context.Background(), "query", "SELECT 1", nil, time.Now(), nil)

	output := buf.String()
	if !strings.Contains(output, `"driver":"tdengine"`) {
		t.Fatalf("output missing driver field: %s", output)
	}
	if !strings.Contains(output, "sql query: SELECT 1") {
		t.Fatalf("output missing sql text: %s", output)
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

func TestTaosDialectLikeWithoutBinary(t *testing.T) {
	ds := goqu.Dialect(string(DatabaseTypeTAOS)).
		From("information_schema.ins_tables").
		Where(goqu.C("table_name").Like(`%\_h1\_1\_100\_%`))
	sql, _, err := ds.ToSQL()
	if err != nil {
		t.Fatalf("ToSQL error: %v", err)
	}
	if strings.Contains(sql, "BINARY") {
		t.Fatalf("tdengine sql should not contain BINARY: %s", sql)
	}
	if !strings.Contains(sql, "LIKE '%") {
		t.Fatalf("tdengine sql should use LIKE: %s", sql)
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
