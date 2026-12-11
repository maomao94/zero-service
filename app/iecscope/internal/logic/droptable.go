package logic

import (
	"context"
	"fmt"

	"zero-service/common/errx"
	"zero-service/common/tsdbx"
	"zero-service/third_party/extproto"

	"github.com/doug-martin/goqu/v9"
)

// subtableRow information_schema.ins_tables 子表名查询结果。
type subtableRow struct {
	TableName string `db:"table_name"`
}

// pointSubtableExists 判断指定超表下是否存在该子表。
func pointSubtableExists(ctx context.Context, db *tsdbx.DB, stable, table string) (bool, error) {
	query := db.SelectFrom("information_schema.ins_tables").
		Select(goqu.C("table_name")).
		Where(
			goqu.C("db_name").Eq(db.DBName()),
			goqu.C("stable_name").Eq(stable),
			goqu.C("table_name").Eq(table),
		)
	var rows []subtableRow
	if err := db.ScanStructs(ctx, query, &rows); err != nil {
		return false, err
	}
	return len(rows) > 0, nil
}

// buildDropTableStatement 生成单张子表的 DROP TABLE 语句。
// 库名与表名必须通过标识符白名单后才拼入 SQL。
func buildDropTableStatement(dbName, table string) (string, error) {
	if !stableNamePattern.MatchString(dbName) {
		return "", paramInvalid("库名不合法: %s", dbName)
	}
	if !stableNamePattern.MatchString(table) {
		return "", paramInvalid("子表名不合法: %s", table)
	}
	return fmt.Sprintf("DROP TABLE IF EXISTS `%s`.`%s`", dbName, table), nil
}

// buildClearStableStatement 生成超表清空语句：DELETE FROM <db>.<stable>。
// TDengine 3.3 实测：不带 WHERE 时删除超表下全部子表数据，保留超表与子表结构。
func buildClearStableStatement(dbName, stable string) (string, error) {
	if !stableNamePattern.MatchString(dbName) {
		return "", paramInvalid("库名不合法: %s", dbName)
	}
	if !stableNamePattern.MatchString(stable) {
		return "", paramInvalid("超表名不合法: %s", stable)
	}
	return fmt.Sprintf("DELETE FROM `%s`.`%s`", dbName, stable), nil
}

// dbMutationError 包装子表删除/数据清空错误。
func dbMutationError(err error) error {
	return errx.NewErrorByPbCodeWrap(extproto.Code__1_00_DB, err, "删除时序数据失败")
}
