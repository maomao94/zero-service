package tsdbx

import (
	"context"
	"testing"
)

// TestDBDropTsma 校验删除 TSMA 的 SQL 构造与非法名称拦截。
func TestDBDropTsma(t *testing.T) {
	fake := &adminFakeDB{affected: 1}
	db := newAdminTestDB(fake)
	if err := db.DropTsma(context.Background(), "tsma_count_1d"); err != nil {
		t.Fatalf("DropTsma: %v", err)
	}
	want := "DROP TSMA `iec104`.`tsma_count_1d`"
	if len(fake.queries) != 1 || fake.queries[0] != want {
		t.Fatalf("queries = %#v, want %q", fake.queries, want)
	}

	fake.queries = nil
	for _, name := range []string{"", "tsma;drop", "tsma-name"} {
		if err := db.DropTsma(context.Background(), name); err == nil {
			t.Fatalf("invalid tsma %q should be rejected", name)
		}
	}
	if len(fake.queries) != 0 {
		t.Fatalf("invalid DropTsma executed SQL: %#v", fake.queries)
	}
}

// TestDBStreamLifecycle 校验流启动/停止/删除命令使用 IF EXISTS 且名称经过白名单校验。
func TestDBStreamLifecycle(t *testing.T) {
	tests := []struct {
		name    string
		call    func(*DB) error
		wantSQL string
	}{
		{
			name:    "stop",
			call:    func(db *DB) error { return db.StopStream(context.Background(), "stat_stream") },
			wantSQL: "STOP STREAM IF EXISTS `iec104`.`stat_stream`",
		},
		{
			name:    "start",
			call:    func(db *DB) error { return db.StartStream(context.Background(), "stat_stream") },
			wantSQL: "START STREAM IF EXISTS `iec104`.`stat_stream`",
		},
		{
			name:    "drop",
			call:    func(db *DB) error { return db.DropStream(context.Background(), "stat_stream") },
			wantSQL: "DROP STREAM IF EXISTS `iec104`.`stat_stream`",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := &adminFakeDB{affected: 1}
			db := newAdminTestDB(fake)
			if err := tt.call(db); err != nil {
				t.Fatalf("%s: %v", tt.name, err)
			}
			if len(fake.queries) != 1 || fake.queries[0] != tt.wantSQL {
				t.Fatalf("queries = %#v, want %q", fake.queries, tt.wantSQL)
			}
		})
	}

	if _, err := buildStreamCommandSQL("bad-db", "STOP STREAM", "s1"); err == nil {
		t.Fatal("invalid database should be rejected")
	}
	if _, err := buildStreamCommandSQL("iec104", "ALTER STREAM", "s1"); err == nil {
		t.Fatal("unsupported command should be rejected")
	}
	if _, err := buildStreamCommandSQL("iec104", "STOP STREAM", "s1;drop"); err == nil {
		t.Fatal("invalid stream should be rejected")
	}
}

// TestDBListMetadataRejectsInvalid 校验元数据存在性查询在访问数据库前拦截非法名称。
func TestDBListMetadataRejectsInvalid(t *testing.T) {
	if _, err := (&DB{}).TsmaExists(context.Background(), "bad-name"); err == nil {
		t.Fatal("invalid tsma should be rejected")
	}
	if _, err := (&DB{}).StreamExists(context.Background(), "bad-name"); err == nil {
		t.Fatal("invalid stream should be rejected")
	}
}
