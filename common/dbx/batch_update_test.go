package dbx

import (
	"reflect"
	"strings"
	"testing"
)

type testBatchUpdateRow struct {
	ID    string
	Name  string
	Count int
}

func testBatchUpdateRows() []testBatchUpdateRow {
	return []testBatchUpdateRow{
		{ID: "id1", Name: "n1", Count: 1},
		{ID: "id2", Name: "n2", Count: 2},
	}
}

func testBatchUpdateColumns() []BatchUpdateColumn[testBatchUpdateRow] {
	return []BatchUpdateColumn[testBatchUpdateRow]{
		{Name: "name", Value: func(row testBatchUpdateRow) any { return row.Name }},
		{Name: "count", Value: func(row testBatchUpdateRow) any { return row.Count }},
	}
}

func testBatchUpdateFixed() []BatchUpdateSet {
	return []BatchUpdateSet{{Name: "update_time", Value: "now"}}
}

func testBatchUpdateColumnType(column string) string {
	switch column {
	case "id", "name":
		return "varchar(64)"
	case "count":
		return "bigint"
	default:
		return ""
	}
}

func TestBatchUpdateDialectFromName(t *testing.T) {
	cases := map[string]batchUpdateDialect{
		"postgres": batchUpdateDialectPostgres,
		"kingbase": batchUpdateDialectPostgres,
		"mysql":    batchUpdateDialectMySQL,
		"sqlite":   batchUpdateDialectSQLite,
		"dm":       batchUpdateDialectDM,
	}
	for name, want := range cases {
		got, err := batchUpdateDialectFromName(name)
		if err != nil {
			t.Fatalf("batchUpdateDialectFromName(%q) error: %v", name, err)
		}
		if got != want {
			t.Fatalf("batchUpdateDialectFromName(%q) = %q, want %q", name, got, want)
		}
	}
	if _, err := batchUpdateDialectFromName("taos"); err == nil {
		t.Fatal("batchUpdateDialectFromName(taos) want error")
	}
}

func TestBuildBatchUpdateByIDSQLForDialects(t *testing.T) {
	rows := testBatchUpdateRows()
	columns := testBatchUpdateColumns()
	fixed := testBatchUpdateFixed()
	idOf := func(row testBatchUpdateRow) string { return row.ID }

	tests := []struct {
		name    string
		dialect batchUpdateDialect
		wantSQL string
		wantArg []any
	}{
		{
			name:    "postgres",
			dialect: batchUpdateDialectPostgres,
			wantSQL: `UPDATE "demo" AS "t" SET "name" = "v"."name", "count" = "v"."count", "update_time" = ? ` +
				`FROM (VALUES (CAST(? AS varchar(64)), CAST(? AS varchar(64)), CAST(? AS bigint)), (?, ?, ?)) ` +
				`AS "v" ("id", "name", "count") WHERE "t"."id" = "v"."id"`,
			wantArg: []any{"now", "id1", "n1", 1, "id2", "n2", 2},
		},
		{
			name:    "sqlite",
			dialect: batchUpdateDialectSQLite,
			wantSQL: `UPDATE "demo" AS "t" SET "name" = "v"."name", "count" = "v"."count", "update_time" = ? ` +
				`FROM (SELECT ? AS "id", ? AS "name", ? AS "count" UNION ALL SELECT ?, ?, ?) AS "v" ` +
				`WHERE "t"."id" = "v"."id"`,
			wantArg: []any{"now", "id1", "n1", 1, "id2", "n2", 2},
		},
		{
			name:    "mysql",
			dialect: batchUpdateDialectMySQL,
			wantSQL: "UPDATE `demo` AS `t` JOIN (SELECT ? AS `id`, ? AS `name`, ? AS `count` " +
				"UNION ALL SELECT ?, ?, ?) AS `v` ON `t`.`id` = `v`.`id` " +
				"SET `t`.`name` = `v`.`name`, `t`.`count` = `v`.`count`, `t`.`update_time` = ?",
			wantArg: []any{"id1", "n1", 1, "id2", "n2", 2, "now"},
		},
		{
			name:    "dm",
			dialect: batchUpdateDialectDM,
			wantSQL: `MERGE INTO "demo" "t" USING (SELECT ? AS "id", ? AS "name", ? AS "count" FROM DUAL ` +
				`UNION ALL SELECT ?, ?, ? FROM DUAL) "v" ON ("t"."id" = "v"."id") ` +
				`WHEN MATCHED THEN UPDATE SET "name" = "v"."name", "count" = "v"."count", "update_time" = ?`,
			wantArg: []any{"id1", "n1", 1, "id2", "n2", 2, "now"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotSQL, gotArgs, err := buildBatchUpdateByIDSQL(
				tt.dialect, "demo", rows, idOf, columns, fixed, testBatchUpdateColumnType,
			)
			if err != nil {
				t.Fatalf("buildBatchUpdateByIDSQL error: %v", err)
			}
			if gotSQL != tt.wantSQL {
				t.Fatalf("sql = %q, want %q", gotSQL, tt.wantSQL)
			}
			if !reflect.DeepEqual(gotArgs, tt.wantArg) {
				t.Fatalf("args = %#v, want %#v", gotArgs, tt.wantArg)
			}
		})
	}
}

func TestBuildBatchUpdateByIDSQLPostgresQuotesTableSchema(t *testing.T) {
	sqlText, _, err := buildBatchUpdateByIDSQL(
		batchUpdateDialectPostgres,
		"public.demo",
		testBatchUpdateRows(),
		func(row testBatchUpdateRow) string { return row.ID },
		nil,
		nil,
		nil,
	)
	if err != nil {
		t.Fatalf("buildBatchUpdateByIDSQL error: %v", err)
	}
	if !strings.Contains(sqlText, `UPDATE "public"."demo" AS "t"`) {
		t.Fatalf("sql = %q, want quoted schema table", sqlText)
	}
	if strings.Contains(sqlText, "CAST(") {
		t.Fatalf("sql = %q, want no casts when column type is empty", sqlText)
	}
}

func TestBuildBatchUpdateByIDSQLRejectsInvalidInput(t *testing.T) {
	row := testBatchUpdateRow{ID: "id1"}
	if _, _, err := buildBatchUpdateByIDSQL(
		batchUpdateDialectPostgres, "demo", []testBatchUpdateRow{row}, nil, nil, nil, nil,
	); err == nil {
		t.Fatal("nil idOf want error")
	}
	if _, _, err := buildBatchUpdateByIDSQL(
		batchUpdateDialectPostgres, "demo", []testBatchUpdateRow{row},
		func(row testBatchUpdateRow) string { return row.ID },
		[]BatchUpdateColumn[testBatchUpdateRow]{{Name: "name"}},
		nil, nil,
	); err == nil {
		t.Fatal("nil column value func want error")
	}
	if _, _, err := buildBatchUpdateByIDSQL(
		batchUpdateDialect("unknown"), "demo", []testBatchUpdateRow{row},
		func(row testBatchUpdateRow) string { return row.ID },
		nil, nil, nil,
	); err == nil {
		t.Fatal("unsupported dialect want error")
	}
}
