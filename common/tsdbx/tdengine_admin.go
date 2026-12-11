package tsdbx

import (
	"context"
	"fmt"

	"github.com/doug-martin/goqu/v9"
)

// subtableNameRow information_schema.ins_tables 子表名查询结果。
type subtableNameRow struct {
	TableName string `db:"table_name"`
}

// DropTable 删除指定表（普通表或子表）。
//
// table 必须是已通过调用方业务校验的表名；本方法只做标识符白名单校验，
// 不判断表是否属于某张超表。语句固定为 DROP TABLE IF EXISTS，重复删除幂等。
func (d *DB) DropTable(ctx context.Context, table string) error {
	statement, err := buildDropTableSQL(d.dbName, table)
	if err != nil {
		return err
	}
	_, err = d.ExecSQL(ctx, statement)
	return err
}

// ClearStableData 清空超表下所有子表数据，保留超表、子表结构与标签。
//
// TDengine 的 DELETE FROM <stable> 作用于整张超表及其全部子表：
// 不枚举 information_schema，避免几十万子表时产生海量查询；
// 返回实际删除的数据行数。
func (d *DB) ClearStableData(ctx context.Context, stable string) (int64, error) {
	statement, err := buildClearStableSQL(d.dbName, stable)
	if err != nil {
		return 0, err
	}
	return d.ExecSQL(ctx, statement)
}

// SubtableExists 判断指定超表下是否存在该子表。
func (d *DB) SubtableExists(ctx context.Context, stable, table string) (bool, error) {
	if !validIdentifier(stable) {
		return false, fmt.Errorf("tdengine subtable exists: invalid stable %q", stable)
	}
	if !validIdentifier(table) {
		return false, fmt.Errorf("tdengine subtable exists: invalid table %q", table)
	}
	query := d.SelectFrom("information_schema.ins_tables").
		Select(goqu.C("table_name")).
		Where(
			goqu.C("db_name").Eq(d.dbName),
			goqu.C("stable_name").Eq(stable),
			goqu.C("table_name").Eq(table),
		)
	var rows []subtableNameRow
	if err := d.ScanStructs(ctx, query, &rows); err != nil {
		return false, err
	}
	return len(rows) > 0, nil
}

// buildDropTableSQL 生成单张表的 DROP TABLE 语句。
func buildDropTableSQL(dbName, table string) (string, error) {
	if !validIdentifier(dbName) {
		return "", fmt.Errorf("tdengine drop table: invalid database %q", dbName)
	}
	if !validIdentifier(table) {
		return "", fmt.Errorf("tdengine drop table: invalid table %q", table)
	}
	return fmt.Sprintf("DROP TABLE IF EXISTS `%s`.`%s`", dbName, table), nil
}

// buildClearStableSQL 生成超表清空语句。
func buildClearStableSQL(dbName, stable string) (string, error) {
	if !validIdentifier(dbName) {
		return "", fmt.Errorf("tdengine clear stable: invalid database %q", dbName)
	}
	if !validIdentifier(stable) {
		return "", fmt.Errorf("tdengine clear stable: invalid stable %q", stable)
	}
	return fmt.Sprintf("DELETE FROM `%s`.`%s`", dbName, stable), nil
}
