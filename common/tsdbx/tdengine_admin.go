package tsdbx

import (
	"context"
	"fmt"
	"strings"

	"github.com/doug-martin/goqu/v9"
)

// TagValue 一条子表标签赋值。
type TagValue struct {
	Name  string
	Value string
}

// SetSubtableTags 修改已存在子表的标签值，不重写历史数据行。
//
// 仅支持字符串标签；表名与标签名走标识符白名单校验，标签值按 TDengine
// 字符串字面量转义。调用方负责确认子表已存在。
func (d *DB) SetSubtableTags(ctx context.Context, table string, tags ...TagValue) error {
	if !validIdentifier(table) {
		return fmt.Errorf("tdengine set subtable tags: invalid table %q", table)
	}
	if len(tags) == 0 {
		return fmt.Errorf("tdengine set subtable tags: at least one tag is required")
	}
	parts := make([]string, 0, len(tags))
	for _, tag := range tags {
		if !validIdentifier(tag.Name) {
			return fmt.Errorf("tdengine set subtable tags: invalid tag %q", tag.Name)
		}
		parts = append(parts, fmt.Sprintf("`%s`='%s'", tag.Name, escapeString(tag.Value)))
	}
	statement := fmt.Sprintf("ALTER TABLE `%s`.`%s` SET TAG %s", d.dbName, table, strings.Join(parts, ", "))
	_, err := d.ExecSQL(ctx, statement)
	return err
}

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

// ClearTable 清空单张表的数据，保留表结构与标签。
//
// table 可以是子表、普通表或超表。当 table 是超表时，TDengine 的
// DELETE FROM <stable> 作用于整张超表及其全部子表，不枚举 information_schema。
// 返回实际删除的数据行数。调用方必须先完成表名业务校验。
func (d *DB) ClearTable(ctx context.Context, table string) (int64, error) {
	statement, err := buildClearTableSQL(d.dbName, table)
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

// buildClearTableSQL 生成表数据清空语句。
func buildClearTableSQL(dbName, table string) (string, error) {
	if !validIdentifier(dbName) {
		return "", fmt.Errorf("tdengine clear table: invalid database %q", dbName)
	}
	if !validIdentifier(table) {
		return "", fmt.Errorf("tdengine clear table: invalid table %q", table)
	}
	return fmt.Sprintf("DELETE FROM `%s`.`%s`", dbName, table), nil
}
