package tsdbx

import (
	"context"
	"database/sql"
	"math"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

func testSchema() Schema {
	return Schema{
		Stable: "raw_point_data",
		Columns: []Column{
			{Name: "ts", Kind: KindTimestamp},
			{Name: "msg_id", Kind: KindString},
			{Name: "value", Kind: KindInt},
		},
		Tags: []Column{
			{Name: "tag_station", Kind: KindString},
			{Name: "tag_coa", Kind: KindInt},
			{Name: "tag_ioa", Kind: KindInt},
		},
	}
}

func testPoint(table string, ioa int, ts time.Time) Point {
	return Point{
		Table: table,
		Tags:  []any{"S1", 1, ioa},
		Values: []any{
			ts,
			"msg-1",
			ioa * 10,
		},
	}
}

func newTestWriter(maxRows, maxSQLBytes int) *tdengineWriter {
	return &tdengineWriter{
		dbName:      "iec104",
		schemas:     map[string]Schema{"raw_point_data": testSchema()},
		maxRows:     maxRows,
		maxSQLBytes: maxSQLBytes,
		concurrency: 1,
	}
}

func TestRenderLiteral(t *testing.T) {
	ts := time.Date(2026, 12, 1, 10, 20, 30, 456000000, time.Local)
	cases := []struct {
		name string
		kind ColumnKind
		in   any
		want string
	}{
		{name: "time", kind: KindTimestamp, in: ts, want: "'2026-12-01 10:20:30.456'"},
		{name: "time string", kind: KindTimestamp, in: "2026-12-01 10:20:30.456789", want: "'2026-12-01 10:20:30.456789'"},
		{name: "int", kind: KindInt, in: uint32(7), want: "7"},
		{name: "string quote", kind: KindString, in: "a'b", want: "'a''b'"},
		{name: "string backslash", kind: KindString, in: `C:\tmp\new`, want: `'C:\\tmp\\new'`},
		{name: "string trailing backslash", kind: KindString, in: `a\`, want: `'a\\'`},
		{name: "string quote and backslash", kind: KindString, in: `a\'b`, want: `'a\\''b'`},
		{name: "string nul", kind: KindString, in: "a\x00b", want: "'ab'"},
		{name: "nil string", kind: KindString, in: nil, want: "NULL"},
		{name: "bool true", kind: KindBool, in: true, want: "true"},
		{name: "bool false", kind: KindBool, in: false, want: "false"},
		{name: "bool from int", kind: KindBool, in: 1, want: "true"},
		{name: "float", kind: KindFloat, in: 220.5, want: "220.5"},
		{name: "float from string", kind: KindFloat, in: "220.5", want: "220.5"},
		{name: "nil int", kind: KindInt, in: nil, want: "NULL"},
	}

	for _, c := range cases {
		got, err := renderLiteral(c.kind, c.in)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if got != c.want {
			t.Fatalf("%s: got %s, want %s", c.name, got, c.want)
		}
	}
}

func TestRenderLiteralRejectsNonFiniteFloat(t *testing.T) {
	for _, in := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
		if _, err := renderLiteral(KindFloat, in); err == nil {
			t.Fatalf("renderLiteral(KindFloat, %v) error = nil, want finite value error", in)
		}
	}
}

func TestInsertPrefixRejectsInvalidIdentifier(t *testing.T) {
	w := newTestWriter(800, 1<<20)
	ts := time.Date(2026, 12, 1, 10, 0, 0, 0, time.Local)

	bad := &pointGroup{
		table:  "raw_S1_1_3;DROP",
		tags:   []any{"S1", 1, 3},
		schema: testSchema(),
		rows:   []Point{testPoint("raw_S1_1_3;DROP", 3, ts)},
	}
	if _, err := w.buildStatements(bad); err == nil {
		t.Fatal("buildStatements() error = nil, want invalid identifier error")
	}

	badDB := newTestWriter(800, 1<<20)
	badDB.dbName = "iec104;DROP"
	if _, err := badDB.buildStatements(&pointGroup{
		table:  "raw_S1_1_3",
		tags:   []any{"S1", 1, 3},
		schema: testSchema(),
		rows:   []Point{testPoint("raw_S1_1_3", 3, ts)},
	}); err == nil {
		t.Fatal("buildStatements() error = nil, want invalid database error")
	}
}

func TestBuildStatementsSplitsByRows(t *testing.T) {
	w := newTestWriter(2, 1<<20)
	ts := time.Date(2026, 12, 1, 10, 0, 0, 0, time.Local)
	g := &pointGroup{
		table:  "raw_S1_1_3",
		tags:   []any{"S1", 1, 3},
		schema: testSchema(),
		rows: []Point{
			testPoint("raw_S1_1_3", 3, ts),
			testPoint("raw_S1_1_3", 3, ts.Add(time.Second)),
			testPoint("raw_S1_1_3", 3, ts.Add(2*time.Second)),
		},
	}

	statements, err := w.buildStatements(g)
	if err != nil {
		t.Fatal(err)
	}
	if len(statements) != 2 {
		t.Fatalf("got %d statements, want 2", len(statements))
	}
	if statements[0].rows != 2 || statements[1].rows != 1 {
		t.Fatalf("unexpected rows split: %d, %d", statements[0].rows, statements[1].rows)
	}

	wantPrefix := "INSERT INTO iec104.raw_S1_1_3 (ts, msg_id, value) USING iec104.raw_point_data TAGS ('S1', 1, 3) VALUES "
	if !strings.HasPrefix(statements[0].sql, wantPrefix) {
		t.Fatalf("unexpected prefix:\n%s", statements[0].sql)
	}
	if strings.Count(statements[0].sql, "),(") != 1 {
		t.Fatalf("expected 2 row tuples joined by ',(':\n%s", statements[0].sql)
	}
}

func TestBuildStatementsSplitsByBytes(t *testing.T) {
	w := newTestWriter(1000, 260)
	ts := time.Date(2026, 12, 1, 10, 0, 0, 0, time.Local)
	g := &pointGroup{
		table:  "raw_S1_1_3",
		tags:   []any{"S1", 1, 3},
		schema: testSchema(),
		rows:   []Point{},
	}
	for i := 0; i < 10; i++ {
		p := testPoint("raw_S1_1_3", 3, ts.Add(time.Duration(i)*time.Second))
		p.Values[1] = strings.Repeat("m", 40)
		g.rows = append(g.rows, p)
	}

	statements, err := w.buildStatements(g)
	if err != nil {
		t.Fatal(err)
	}
	if len(statements) < 2 {
		t.Fatalf("expected byte-based split, got %d statements", len(statements))
	}
	total := 0
	for _, s := range statements {
		total += s.rows
		if len(s.sql) > w.maxSQLBytes {
			t.Fatalf("statement exceeds max bytes: %d > %d", len(s.sql), w.maxSQLBytes)
		}
	}
	if total != len(g.rows) {
		t.Fatalf("rows lost: got %d, want %d", total, len(g.rows))
	}
}

func TestGroupPreservesOrderAndSeparatesTables(t *testing.T) {
	w := newTestWriter(800, 1<<20)
	ts := time.Date(2026, 12, 1, 10, 0, 0, 0, time.Local)

	groups, err := w.group([]Point{
		testPoint("raw_S1_1_1", 1, ts),
		testPoint("raw_S1_1_2", 2, ts),
		testPoint("raw_S1_1_1", 1, ts.Add(time.Second)),
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(groups) != 2 {
		t.Fatalf("got %d groups, want 2", len(groups))
	}
	if groups[0].table != "raw_S1_1_1" || len(groups[0].rows) != 2 {
		t.Fatalf("unexpected first group: %s rows=%d", groups[0].table, len(groups[0].rows))
	}
	if groups[1].table != "raw_S1_1_2" || len(groups[1].rows) != 1 {
		t.Fatalf("unexpected second group: %s rows=%d", groups[1].table, len(groups[1].rows))
	}
}

func TestGroupRejectsMismatchedShape(t *testing.T) {
	w := newTestWriter(800, 1<<20)
	ts := time.Date(2026, 12, 1, 10, 0, 0, 0, time.Local)

	bad := testPoint("raw_S1_1_1", 1, ts)
	bad.Tags = bad.Tags[:2]
	if _, err := w.group([]Point{bad}); err == nil {
		t.Fatal("expected tag count error")
	}

	bad = testPoint("raw_S1_1_1", 1, ts)
	bad.Values = bad.Values[:1]
	if _, err := w.group([]Point{bad}); err == nil {
		t.Fatal("expected value count error")
	}
}

func TestNewRejectsUnsupportedType(t *testing.T) {
	_, err := New(Config{Type: "influx"}, testSchema())
	if err == nil || !strings.Contains(err.Error(), "unsupported tsdb type") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestNewRejectsInvalidSchema(t *testing.T) {
	schema := testSchema()
	schema.Columns[0].Kind = KindString
	_, err := New(Config{Type: "tdengine"}, schema)
	if err == nil || !strings.Contains(err.Error(), "must be timestamp") {
		t.Fatalf("unexpected error: %v", err)
	}
}

// recordingConn 记录每个子表的并发数与执行次数，用于验证同子表串行。
type recordingConn struct {
	sqlx.SqlConn

	mu         sync.Mutex
	active     map[string]int
	violations int
	executed   map[string]int
	queries    []string
	delay      time.Duration
}

func (c *recordingConn) ExecCtx(_ context.Context, query string, _ ...any) (sql.Result, error) {
	table := extractTable(query)
	c.mu.Lock()
	c.queries = append(c.queries, query)
	c.active[table]++
	if c.active[table] > 1 {
		c.violations++
	}
	c.mu.Unlock()

	time.Sleep(c.delay)

	c.mu.Lock()
	c.active[table]--
	c.executed[table]++
	c.mu.Unlock()
	return nil, nil
}

func extractTable(query string) string {
	rest := strings.TrimPrefix(query, "INSERT INTO ")
	if i := strings.IndexByte(rest, ' '); i >= 0 {
		rest = rest[:i]
	}
	if i := strings.LastIndexByte(rest, '.'); i >= 0 {
		return rest[i+1:]
	}
	return rest
}

func TestWriteKeepsSameTableSerialAcrossTablesParallel(t *testing.T) {
	conn := &recordingConn{
		active:   map[string]int{},
		executed: map[string]int{},
		delay:    15 * time.Millisecond,
	}
	w := &tdengineWriter{
		conn:        conn,
		dbName:      "iec104",
		schemas:     map[string]Schema{"raw_point_data": testSchema()},
		maxRows:     1,
		maxSQLBytes: 1 << 20,
		concurrency: 4,
	}

	ts := time.Date(2026, 12, 1, 10, 0, 0, 0, time.Local)
	tables := []string{"raw_S1_1_1", "raw_S1_1_2", "raw_S1_1_3"}
	points := make([]Point, 0, len(tables)*3)
	for _, table := range tables {
		for i := 0; i < 3; i++ {
			points = append(points, testPoint(table, 1, ts.Add(time.Duration(i)*time.Second)))
		}
	}

	inserted, err := w.Write(context.Background(), points)
	if err != nil {
		t.Fatal(err)
	}
	if inserted != len(points) {
		t.Fatalf("inserted %d, want %d", inserted, len(points))
	}
	if conn.violations != 0 {
		t.Fatalf("same table executed concurrently %d times", conn.violations)
	}
	for _, table := range tables {
		if conn.executed[table] != 3 {
			t.Fatalf("table %s executed %d times, want 3", table, conn.executed[table])
		}
	}
}

func testSchemaWith(stable, valueColumn string) Schema {
	return Schema{
		Stable: stable,
		Columns: []Column{
			{Name: "ts", Kind: KindTimestamp},
			{Name: "msg_id", Kind: KindString},
			{Name: valueColumn, Kind: KindInt},
		},
		Tags: []Column{
			{Name: "tag_station", Kind: KindString},
			{Name: "tag_coa", Kind: KindInt},
			{Name: "tag_ioa", Kind: KindInt},
		},
	}
}

// TestWriteSkipsTagsAfterTableCreated 验证子表首次写入带 USING/TAGS 建表，
// 成功后再写入同一子表时省略该前缀，减少每批重复的标签开销。
func TestWriteSkipsTagsAfterTableCreated(t *testing.T) {
	conn := &recordingConn{
		active:   map[string]int{},
		executed: map[string]int{},
	}
	w := &tdengineWriter{
		conn:        conn,
		dbName:      "iec104",
		schemas:     map[string]Schema{"raw_point_data": testSchema()},
		maxRows:     10,
		maxSQLBytes: 1 << 20,
		concurrency: 1,
	}
	ts := time.Date(2026, 12, 1, 10, 0, 0, 0, time.Local)

	if _, err := w.Write(context.Background(), []Point{testPoint("raw_S1_1_3", 3, ts)}); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(context.Background(), []Point{testPoint("raw_S1_1_3", 3, ts.Add(time.Second))}); err != nil {
		t.Fatal(err)
	}

	if len(conn.queries) != 2 {
		t.Fatalf("got %d queries, want 2", len(conn.queries))
	}
	if !strings.Contains(conn.queries[0], "USING iec104.raw_point_data TAGS") {
		t.Fatalf("first insert should create subtable with tags: %s", conn.queries[0])
	}
	if strings.Contains(conn.queries[1], "USING") || strings.Contains(conn.queries[1], "TAGS") {
		t.Fatalf("second insert should omit USING/TAGS: %s", conn.queries[1])
	}
}

func TestWriteRoutesMultipleStables(t *testing.T) {
	conn := &recordingConn{
		active:   map[string]int{},
		executed: map[string]int{},
	}
	w := &tdengineWriter{
		conn:   conn,
		dbName: "iec104",
		schemas: map[string]Schema{
			"raw_single_point": testSchemaWith("raw_single_point", "ioa_value"),
			"raw_counter":      testSchemaWith("raw_counter", "counter_reading"),
		},
		maxRows:     10,
		maxSQLBytes: 1 << 20,
		concurrency: 1,
	}

	ts := time.Date(2026, 12, 1, 10, 0, 0, 0, time.Local)
	points := []Point{
		{Stable: "raw_single_point", Table: "sp_S1_1_1", Tags: []any{"S1", 1, 1}, Values: []any{ts, "m1", 1}},
		{Stable: "raw_counter", Table: "ctr_S1_1_2", Tags: []any{"S1", 1, 2}, Values: []any{ts, "m2", 1000}},
	}

	inserted, err := w.Write(context.Background(), points)
	if err != nil {
		t.Fatal(err)
	}
	if inserted != 2 {
		t.Fatalf("inserted %d, want 2", inserted)
	}
	if !strings.Contains(conn.queries[0], "USING iec104.raw_single_point") {
		t.Fatalf("first statement should target raw_single_point: %s", conn.queries[0])
	}
	if !strings.Contains(conn.queries[1], "USING iec104.raw_counter") {
		t.Fatalf("second statement should target raw_counter: %s", conn.queries[1])
	}
}

func TestWriteRejectsMissingStableWithMultipleSchemas(t *testing.T) {
	w := &tdengineWriter{
		dbName: "iec104",
		schemas: map[string]Schema{
			"raw_single_point": testSchemaWith("raw_single_point", "ioa_value"),
			"raw_counter":      testSchemaWith("raw_counter", "counter_reading"),
		},
		maxRows:     10,
		maxSQLBytes: 1 << 20,
		concurrency: 1,
	}
	_, err := w.group([]Point{{
		Table:  "sp_S1_1_1",
		Tags:   []any{"S1", 1, 1},
		Values: []any{time.Now(), "m1", 1},
	}})
	if err == nil || !strings.Contains(err.Error(), "stable is required") {
		t.Fatalf("unexpected error: %v", err)
	}
}
