package dbx

import (
	"errors"
	"fmt"
	"strings"

	"gorm.io/gorm"
)

// BatchUpdateColumn 定义批量更新中按行取值的列。
type BatchUpdateColumn[T any] struct {
	Name  string
	Value func(T) any
}

// BatchUpdateSet 定义批量更新中所有行共用的固定赋值列。
type BatchUpdateSet struct {
	Name  string
	Value any
}

type batchUpdateDialect string

const (
	batchUpdateDialectPostgres batchUpdateDialect = "postgres"
	batchUpdateDialectMySQL    batchUpdateDialect = "mysql"
	batchUpdateDialectSQLite   batchUpdateDialect = "sqlite"
	batchUpdateDialectDM       batchUpdateDialect = "dm"
)

const batchUpdateIDColumn = "id"

func batchUpdateDialectFromName(name string) (batchUpdateDialect, error) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "postgres", "kingbase":
		// PostgreSQL、openGauss（postgres 方言）与金仓 PG 模式共用 UPDATE ... FROM (VALUES ...)。
		return batchUpdateDialectPostgres, nil
	case "mysql":
		return batchUpdateDialectMySQL, nil
	case "sqlite":
		return batchUpdateDialectSQLite, nil
	case "dm":
		return batchUpdateDialectDM, nil
	default:
		return "", fmt.Errorf("dbx: unsupported batch update dialect %q", name)
	}
}

// BatchUpdateByID 按 id 批量更新多行，每行应用不同的列值。
//
// 根据 GORM 方言分发到各数据库支持的批量更新模板：
//   - PostgreSQL / openGauss / 金仓：UPDATE ... FROM (VALUES ...)
//   - SQLite：UPDATE ... FROM (SELECT ... UNION ALL ...)
//   - MySQL 8.0.19+：UPDATE ... JOIN (VALUES ROW(...), ...) AS v (...)
//   - 达梦：MERGE INTO ... USING (SELECT ... FROM DUAL UNION ALL ...)
//
// SQL 通过 tx.Exec 执行，保留 GORM 的日志、慢 SQL、链路追踪和参数脱敏配置。
// fixed 中的列在所有行使用同一个值，不参与逐行 VALUES，减少参数数量。
func BatchUpdateByID[T any](
	tx *gorm.DB,
	model any,
	updates []T,
	idOf func(T) string,
	columns []BatchUpdateColumn[T],
	fixed []BatchUpdateSet,
) error {
	if len(updates) == 0 {
		return nil
	}
	if tx == nil {
		return errors.New("dbx: batch update db is nil")
	}
	if model == nil {
		return errors.New("dbx: batch update model is nil")
	}
	if idOf == nil {
		return errors.New("dbx: batch update idOf is nil")
	}
	if tx.Dialector == nil {
		return errors.New("dbx: batch update dialector is nil")
	}
	dialect, err := batchUpdateDialectFromName(tx.Dialector.Name())
	if err != nil {
		return err
	}

	stmt := &gorm.Statement{DB: tx}
	if err := stmt.Parse(model); err != nil {
		return err
	}
	if stmt.Table == "" {
		return errors.New("dbx: batch update table is empty")
	}

	columnType := func(column string) string {
		if stmt.Schema == nil {
			return ""
		}
		field := stmt.Schema.LookUpField(column)
		if field == nil {
			return ""
		}
		return tx.Dialector.DataTypeOf(field)
	}

	query, args, err := buildBatchUpdateByIDSQL(dialect, stmt.Table, updates, idOf, columns, fixed, columnType)
	if err != nil {
		return err
	}
	return tx.Exec(query, args...).Error
}

func buildBatchUpdateByIDSQL[T any](
	dialect batchUpdateDialect,
	table string,
	updates []T,
	idOf func(T) string,
	columns []BatchUpdateColumn[T],
	fixed []BatchUpdateSet,
	columnType func(string) string,
) (string, []any, error) {
	if len(updates) == 0 {
		return "", nil, nil
	}
	if idOf == nil {
		return "", nil, errors.New("dbx: batch update idOf is nil")
	}
	if table == "" {
		return "", nil, errors.New("dbx: batch update table is empty")
	}
	for _, column := range columns {
		if column.Name == "" {
			return "", nil, errors.New("dbx: batch update column name is empty")
		}
		if column.Value == nil {
			return "", nil, fmt.Errorf("dbx: batch update column %q value func is nil", column.Name)
		}
	}
	if columnType == nil {
		columnType = func(string) string { return "" }
	}

	rows := make([][]any, len(updates))
	for i, update := range updates {
		row := make([]any, 0, len(columns)+1)
		row = append(row, idOf(update))
		for _, column := range columns {
			row = append(row, column.Value(update))
		}
		rows[i] = row
	}

	switch dialect {
	case batchUpdateDialectPostgres:
		return buildPostgresBatchUpdateSQL(table, rows, columns, fixed, columnType), buildBatchUpdateArgs(rows, fixed, true), nil
	case batchUpdateDialectSQLite:
		return buildSQLiteBatchUpdateSQL(table, rows, columns, fixed), buildBatchUpdateArgs(rows, fixed, true), nil
	case batchUpdateDialectMySQL:
		return buildMySQLBatchUpdateSQL(table, rows, columns, fixed), buildBatchUpdateArgs(rows, fixed, false), nil
	case batchUpdateDialectDM:
		return buildDMBatchUpdateSQL(table, rows, columns, fixed), buildBatchUpdateArgs(rows, fixed, false), nil
	default:
		return "", nil, fmt.Errorf("dbx: unsupported batch update dialect %q", dialect)
	}
}

func buildBatchUpdateArgs(rows [][]any, fixed []BatchUpdateSet, fixedFirst bool) []any {
	total := 0
	for _, row := range rows {
		total += len(row)
	}
	total += len(fixed)
	args := make([]any, 0, total)
	if fixedFirst {
		for _, item := range fixed {
			args = append(args, item.Value)
		}
	}
	for _, row := range rows {
		args = append(args, row...)
	}
	if !fixedFirst {
		for _, item := range fixed {
			args = append(args, item.Value)
		}
	}
	return args
}

func buildPostgresBatchUpdateSQL[T any](
	table string,
	rows [][]any,
	columns []BatchUpdateColumn[T],
	fixed []BatchUpdateSet,
	columnType func(string) string,
) string {
	dialect := batchUpdateDialectPostgres
	q := dialect.quoteIdent
	columnNames := batchUpdateColumnNames(columns)

	var sb strings.Builder
	sb.WriteString("UPDATE ")
	sb.WriteString(dialect.quoteTable(table))
	sb.WriteString(" AS ")
	sb.WriteString(q("t"))
	sb.WriteString(" SET ")
	sb.WriteString(buildBatchUpdateSetClause(dialect, "t", columns, fixed, false))
	sb.WriteString(" FROM (VALUES ")
	for i, row := range rows {
		if i > 0 {
			sb.WriteString(", ")
		}
		sb.WriteByte('(')
		for j := range row {
			if j > 0 {
				sb.WriteString(", ")
			}
			if i == 0 {
				castType := strings.TrimSpace(columnType(columnNames[j]))
				if castType != "" {
					sb.WriteString("CAST(? AS ")
					sb.WriteString(castType)
					sb.WriteByte(')')
					continue
				}
			}
			sb.WriteByte('?')
		}
		sb.WriteByte(')')
	}
	sb.WriteString(") AS ")
	sb.WriteString(q("v"))
	sb.WriteString(" (")
	for i, name := range columnNames {
		if i > 0 {
			sb.WriteString(", ")
		}
		sb.WriteString(q(name))
	}
	sb.WriteString(") WHERE ")
	sb.WriteString(q("t"))
	sb.WriteByte('.')
	sb.WriteString(q(batchUpdateIDColumn))
	sb.WriteString(" = ")
	sb.WriteString(q("v"))
	sb.WriteByte('.')
	sb.WriteString(q(batchUpdateIDColumn))
	return sb.String()
}

func buildSQLiteBatchUpdateSQL[T any](
	table string,
	rows [][]any,
	columns []BatchUpdateColumn[T],
	fixed []BatchUpdateSet,
) string {
	dialect := batchUpdateDialectSQLite
	q := dialect.quoteIdent
	var sb strings.Builder
	sb.WriteString("UPDATE ")
	sb.WriteString(dialect.quoteTable(table))
	sb.WriteString(" AS ")
	sb.WriteString(q("t"))
	sb.WriteString(" SET ")
	sb.WriteString(buildBatchUpdateSetClause(dialect, "t", columns, fixed, false))
	sb.WriteString(" FROM (")
	writeUnionSelectRows(&sb, dialect, rows, columns, false)
	sb.WriteString(") AS ")
	sb.WriteString(q("v"))
	sb.WriteString(" WHERE ")
	sb.WriteString(q("t"))
	sb.WriteByte('.')
	sb.WriteString(q(batchUpdateIDColumn))
	sb.WriteString(" = ")
	sb.WriteString(q("v"))
	sb.WriteByte('.')
	sb.WriteString(q(batchUpdateIDColumn))
	return sb.String()
}

func buildMySQLBatchUpdateSQL[T any](
	table string,
	rows [][]any,
	columns []BatchUpdateColumn[T],
	fixed []BatchUpdateSet,
) string {
	dialect := batchUpdateDialectMySQL
	q := dialect.quoteIdent
	columnNames := batchUpdateColumnNames(columns)
	var sb strings.Builder
	sb.WriteString("UPDATE ")
	sb.WriteString(dialect.quoteTable(table))
	sb.WriteString(" AS ")
	sb.WriteString(q("t"))
	sb.WriteString(" JOIN (VALUES ")
	for i, row := range rows {
		if i > 0 {
			sb.WriteString(", ")
		}
		sb.WriteString("ROW(")
		for j := range row {
			if j > 0 {
				sb.WriteString(", ")
			}
			sb.WriteByte('?')
		}
		sb.WriteByte(')')
	}
	sb.WriteString(") AS ")
	sb.WriteString(q("v"))
	sb.WriteString(" (")
	for i, name := range columnNames {
		if i > 0 {
			sb.WriteString(", ")
		}
		sb.WriteString(q(name))
	}
	sb.WriteString(") ON ")
	sb.WriteString(q("t"))
	sb.WriteByte('.')
	sb.WriteString(q(batchUpdateIDColumn))
	sb.WriteString(" = ")
	sb.WriteString(q("v"))
	sb.WriteByte('.')
	sb.WriteString(q(batchUpdateIDColumn))
	sb.WriteString(" SET ")
	sb.WriteString(buildBatchUpdateSetClause(dialect, "t", columns, fixed, true))
	return sb.String()
}

func buildDMBatchUpdateSQL[T any](
	table string,
	rows [][]any,
	columns []BatchUpdateColumn[T],
	fixed []BatchUpdateSet,
) string {
	dialect := batchUpdateDialectDM
	q := dialect.quoteIdent
	var sb strings.Builder
	sb.WriteString("MERGE INTO ")
	sb.WriteString(dialect.quoteTable(table))
	sb.WriteByte(' ')
	sb.WriteString(q("t"))
	sb.WriteString(" USING (")
	writeUnionSelectRows(&sb, dialect, rows, columns, true)
	sb.WriteString(") ")
	sb.WriteString(q("v"))
	sb.WriteString(" ON (")
	sb.WriteString(q("t"))
	sb.WriteByte('.')
	sb.WriteString(q(batchUpdateIDColumn))
	sb.WriteString(" = ")
	sb.WriteString(q("v"))
	sb.WriteByte('.')
	sb.WriteString(q(batchUpdateIDColumn))
	sb.WriteString(") WHEN MATCHED THEN UPDATE SET ")
	sb.WriteString(buildBatchUpdateSetClause(dialect, "t", columns, fixed, false))
	return sb.String()
}

// batchUpdateColumnNames 返回批量更新派生表的列名，首列为匹配主键 id。
func batchUpdateColumnNames[T any](columns []BatchUpdateColumn[T]) []string {
	columnNames := make([]string, 0, len(columns)+1)
	columnNames = append(columnNames, batchUpdateIDColumn)
	for _, column := range columns {
		columnNames = append(columnNames, column.Name)
	}
	return columnNames
}

// writeUnionSelectRows 生成由多行常量组成的派生表查询。
// 达梦要求每个 SELECT 都带 FROM DUAL；MySQL、SQLite 不需要 FROM。
func writeUnionSelectRows[T any](
	sb *strings.Builder,
	dialect batchUpdateDialect,
	rows [][]any,
	columns []BatchUpdateColumn[T],
	withFromDual bool,
) {
	q := dialect.quoteIdent
	columnNames := batchUpdateColumnNames(columns)
	for i, row := range rows {
		if i > 0 {
			sb.WriteString(" UNION ALL ")
		}
		sb.WriteString("SELECT ")
		for j := range row {
			if j > 0 {
				sb.WriteString(", ")
			}
			sb.WriteByte('?')
			if i == 0 {
				sb.WriteString(" AS ")
				sb.WriteString(q(columnNames[j]))
			}
		}
		if withFromDual {
			sb.WriteString(" FROM DUAL")
		}
	}
}

// buildBatchUpdateSetClause 生成 SET 赋值片段；fixed 列使用 ? 占位符，参数顺序由调用方按 SQL 中的占位符位置拼装。
func buildBatchUpdateSetClause[T any](
	dialect batchUpdateDialect,
	tableAlias string,
	columns []BatchUpdateColumn[T],
	fixed []BatchUpdateSet,
	qualifyLeft bool,
) string {
	q := dialect.quoteIdent
	parts := make([]string, 0, len(columns)+len(fixed))
	for _, column := range columns {
		left := q(column.Name)
		if qualifyLeft {
			left = q(tableAlias) + "." + left
		}
		parts = append(parts, left+" = "+q("v")+"."+q(column.Name))
	}
	for _, item := range fixed {
		left := q(item.Name)
		if qualifyLeft {
			left = q(tableAlias) + "." + left
		}
		parts = append(parts, left+" = ?")
	}
	return strings.Join(parts, ", ")
}

func (d batchUpdateDialect) quoteIdent(name string) string {
	quote := `"`
	if d == batchUpdateDialectMySQL {
		quote = "`"
	}
	return quote + strings.ReplaceAll(name, quote, quote+quote) + quote
}

func (d batchUpdateDialect) quoteTable(table string) string {
	parts := strings.Split(table, ".")
	for i := range parts {
		parts[i] = d.quoteIdent(parts[i])
	}
	return strings.Join(parts, ".")
}
