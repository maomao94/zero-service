package tsdbx

import (
	"strings"
	"testing"
)

func TestBuildSQLRaw(t *testing.T) {
	reader := &tdengineReader{dbName: "iec104"}

	stmt, err := reader.buildSQL(Query{
		Table: "mf_10_10_1_1_2404_1_1001",
		Start: 1700000000000000,
		End:   1700000001000000,
		Limit: 10,
		Desc:  true,
	})
	if err != nil {
		t.Fatalf("buildSQL() error = %v", err)
	}

	want := "SELECT * FROM iec104.mf_10_10_1_1_2404_1_1001" +
		" WHERE ts >= '2023-11-15 06:13:20' AND ts <= '2023-11-15 06:13:21'" +
		" ORDER BY ts DESC LIMIT 10"
	if stmt != want {
		t.Fatalf("buildSQL() = %q, want %q", stmt, want)
	}
}

func TestBuildSQLRawOpenRange(t *testing.T) {
	reader := &tdengineReader{dbName: "iec104"}

	stmt, err := reader.buildSQL(Query{Table: "sp_s1_1_1", Limit: 1})
	if err != nil {
		t.Fatalf("buildSQL() error = %v", err)
	}

	want := "SELECT * FROM iec104.sp_s1_1_1 ORDER BY ts ASC LIMIT 1"
	if stmt != want {
		t.Fatalf("buildSQL() = %q, want %q", stmt, want)
	}
}

func TestBuildSQLAggregate(t *testing.T) {
	reader := &tdengineReader{dbName: "iec104"}

	stmt, err := reader.buildSQL(Query{
		Table: "mf_1_1_1001",
		Start: 1700000000000000,
		End:   1700000060000000,
		Limit: 100,
		Agg: &Aggregate{
			Interval:    60000000,
			Func:        AggAvg,
			ValueColumn: "ioa_value",
		},
	})
	if err != nil {
		t.Fatalf("buildSQL() error = %v", err)
	}

	want := "SELECT _wstart AS ts, avg(ioa_value) AS agg_value FROM iec104.mf_1_1_1001" +
		" WHERE ts >= '2023-11-15 06:13:20' AND ts <= '2023-11-15 06:14:20'" +
		" INTERVAL(60000000u) ORDER BY ts ASC LIMIT 100"
	if stmt != want {
		t.Fatalf("buildSQL() = %q, want %q", stmt, want)
	}
}

func TestBuildSQLDefaultLimit(t *testing.T) {
	reader := &tdengineReader{dbName: "iec104"}

	stmt, err := reader.buildSQL(Query{Table: "sp_s1_1_1"})
	if err != nil {
		t.Fatalf("buildSQL() error = %v", err)
	}
	if !strings.HasSuffix(stmt, "LIMIT 1000") {
		t.Fatalf("buildSQL() = %q, want default limit 1000", stmt)
	}
}

func TestBuildSQLRejectsInvalidInput(t *testing.T) {
	reader := &tdengineReader{dbName: "iec104"}

	cases := []struct {
		name  string
		query Query
	}{
		{"empty table", Query{Table: ""}},
		{"injected table", Query{Table: "sp_1;DROP"}},
		{"zero interval", Query{Table: "sp_1", Agg: &Aggregate{Interval: 0, Func: AggAvg, ValueColumn: "ioa_value"}}},
		{"unknown func", Query{Table: "sp_1", Agg: &Aggregate{Interval: 1000, Func: "sleep", ValueColumn: "ioa_value"}}},
		{"invalid column", Query{Table: "sp_1", Agg: &Aggregate{Interval: 1000, Func: AggAvg, ValueColumn: "ioa_value;DROP"}}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if _, err := reader.buildSQL(c.query); err == nil {
				t.Fatalf("buildSQL(%+v) error = nil, want error", c.query)
			}
		})
	}
}

func TestNewReaderRejectsUnsupportedType(t *testing.T) {
	if _, err := NewReader(Config{Type: "influxdb"}); err == nil {
		t.Fatal("NewReader() error = nil, want unsupported type error")
	}
}

func TestBuildSQLFilters(t *testing.T) {
	reader := &tdengineReader{dbName: "iec104"}

	stmt, err := reader.buildSQL(Query{
		Table: "iec_measured_float",
		Filters: []Filter{
			{Column: "tag_station", Value: "330KV"},
			{Column: "tag_coa", Value: int64(1)},
			{Column: "tag_ioa", Value: int64(2001)},
		},
		Limit: 5,
	})
	if err != nil {
		t.Fatalf("buildSQL() error = %v", err)
	}

	want := "SELECT * FROM iec104.iec_measured_float" +
		" WHERE tag_station = '330KV' AND tag_coa = 1 AND tag_ioa = 2001" +
		" ORDER BY ts ASC LIMIT 5"
	if stmt != want {
		t.Fatalf("buildSQL() = %q, want %q", stmt, want)
	}
}

func TestBuildSQLFilterEscapesAndRejectsInvalid(t *testing.T) {
	reader := &tdengineReader{dbName: "iec104"}

	stmt, err := reader.buildSQL(Query{
		Table:   "iec_measured_float",
		Filters: []Filter{{Column: "tag_station", Value: "a'b"}},
	})
	if err != nil {
		t.Fatalf("buildSQL() error = %v", err)
	}
	if !strings.Contains(stmt, "tag_station = 'a''b'") {
		t.Fatalf("buildSQL() = %q, want escaped quote", stmt)
	}

	stmt, err = reader.buildSQL(Query{
		Table:   "iec_measured_float",
		Filters: []Filter{{Column: "tag_station", Value: `a\b`}},
	})
	if err != nil {
		t.Fatalf("buildSQL() error = %v", err)
	}
	if !strings.Contains(stmt, `tag_station = 'a\\b'`) {
		t.Fatalf("buildSQL() = %q, want escaped backslash", stmt)
	}

	if _, err := reader.buildSQL(Query{
		Table:   "iec_measured_float",
		Filters: []Filter{{Column: "tag_ioa;DROP", Value: int64(1)}},
	}); err == nil {
		t.Fatal("buildSQL() error = nil, want invalid filter column error")
	}
	if _, err := reader.buildSQL(Query{
		Table:   "iec_measured_float",
		Filters: []Filter{{Column: "tag_ioa", Value: struct{}{}}},
	}); err == nil {
		t.Fatal("buildSQL() error = nil, want unsupported value error")
	}
}
