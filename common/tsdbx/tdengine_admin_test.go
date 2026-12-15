package tsdbx

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/doug-martin/goqu/v9"
)

type adminFakeResult struct {
	affected int64
}

func (r adminFakeResult) LastInsertId() (int64, error) { return 0, nil }
func (r adminFakeResult) RowsAffected() (int64, error) { return r.affected, nil }

type adminFakeDB struct {
	queries  []string
	affected int64
	err      error
}

func (f *adminFakeDB) Begin() (*sql.Tx, error) { return nil, errors.New("not implemented") }
func (f *adminFakeDB) BeginTx(context.Context, *sql.TxOptions) (*sql.Tx, error) {
	return nil, errors.New("not implemented")
}
func (f *adminFakeDB) ExecContext(_ context.Context, query string, _ ...any) (sql.Result, error) {
	f.queries = append(f.queries, query)
	if f.err != nil {
		return nil, f.err
	}
	return adminFakeResult{affected: f.affected}, nil
}
func (f *adminFakeDB) PrepareContext(context.Context, string) (*sql.Stmt, error) {
	return nil, errors.New("not implemented")
}
func (f *adminFakeDB) QueryContext(context.Context, string, ...any) (*sql.Rows, error) {
	return nil, errors.New("not implemented")
}
func (f *adminFakeDB) QueryRowContext(context.Context, string, ...any) *sql.Row {
	return nil
}

func newAdminTestDB(fake *adminFakeDB) *DB {
	return &DB{Database: goqu.New("mysql", fake), dbName: "iec104"}
}

func TestDBDropTable(t *testing.T) {
	fake := &adminFakeDB{}
	db := newAdminTestDB(fake)
	if err := db.DropTable(context.Background(), "sp_h1_1_100"); err != nil {
		t.Fatalf("DropTable: %v", err)
	}
	if len(fake.queries) != 1 || fake.queries[0] != "DROP TABLE IF EXISTS `iec104`.`sp_h1_1_100`" {
		t.Fatalf("queries = %#v", fake.queries)
	}
	if err := db.DropTable(context.Background(), "sp_h1_1_100;drop"); err == nil {
		t.Fatal("invalid table should be rejected")
	}
	if len(fake.queries) != 1 {
		t.Fatalf("invalid table should not execute SQL: %#v", fake.queries)
	}
}

func TestDBClearTable(t *testing.T) {
	fake := &adminFakeDB{affected: 3}
	db := newAdminTestDB(fake)
	affected, err := db.ClearTable(context.Background(), "sp_h1_1_9001")
	if err != nil {
		t.Fatalf("ClearTable: %v", err)
	}
	if affected != 3 {
		t.Fatalf("affected = %d, want 3", affected)
	}
	if len(fake.queries) != 1 || fake.queries[0] != "DELETE FROM `iec104`.`sp_h1_1_9001`" {
		t.Fatalf("queries = %#v", fake.queries)
	}
	if _, err := db.ClearTable(context.Background(), "sp_h1_1_9001;drop"); err == nil {
		t.Fatal("invalid table should be rejected")
	}
	if len(fake.queries) != 1 {
		t.Fatalf("invalid table should not execute SQL: %#v", fake.queries)
	}
}
