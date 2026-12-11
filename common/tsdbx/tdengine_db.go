package tsdbx

import (
	"context"
	"fmt"
	"strings"
	"time"

	"zero-service/common/carbonx"
	"zero-service/common/dbx"

	"github.com/doug-martin/goqu/v9"
	"github.com/doug-martin/goqu/v9/exp"
)

// DB 是 TDengine 数据库入口。
//
// SQL 由调用方用 goqu 组织，TDengine 专有子句（TBNAME、_wstart、
// LAST_ROW、INTERVAL、PARTITION BY）通过本文件提供的表达式与后缀拼接；
// 标识符走白名单校验，值由 goqu 参数化/转义，不使用字符串拼接用户输入。
// 直接组合 goqu.Database：typed 结果用 ScanStructsContext 扫描，
// 动态列用 QueryContext 读取；SQL 日志由 dbx 的 SQLDatabase 装饰器统一输出。
type DB struct {
	*goqu.Database
	dbName string
}

// NewDB 创建 TDengine 数据库入口。当前只支持 tdengine。
func NewDB(cfg Config) (*DB, error) {
	if cfg.Type == "" {
		cfg.Type = string(TypeTDengine)
	}
	if !strings.EqualFold(cfg.Type, string(TypeTDengine)) {
		return nil, fmt.Errorf("unsupported tsdb type %q", cfg.Type)
	}
	if cfg.DBName == "" {
		cfg.DBName = "default"
	}
	if !validIdentifier(cfg.DBName) {
		return nil, fmt.Errorf("invalid tsdb database %q", cfg.DBName)
	}
	if _, err := dbx.ParseTaosDSN(cfg.DataSource); err != nil {
		return nil, fmt.Errorf("invalid tdengine data source: %w", err)
	}

	conn := dbx.NewTaosWithConf(cfg.TaosConf)
	raw, err := conn.RawDB()
	if err != nil {
		return nil, fmt.Errorf("tdengine raw db failed: %w", err)
	}

	return &DB{
		Database: dbx.NewGoqu(string(dbx.DatabaseTypeTAOS), raw, dbx.WithGoquTraceSQL(cfg.TraceSQL)),
		dbName:   cfg.DBName,
	}, nil
}

// DBName 返回查询使用的数据库名。
func (d *DB) DBName() string { return d.dbName }

// From 返回带库名限定的稳定表查询数据集。
func (d *DB) From(stable string) *goqu.SelectDataset {
	if !validIdentifier(stable) {
		panic(fmt.Sprintf("tsdbx: invalid stable %q", stable))
	}
	return d.Database.From(goqu.L(fmt.Sprintf("`%s`.`%s`", d.dbName, stable)))
}

// SelectFrom 使用完整表名（如 information_schema.ins_tags）构造查询。
// 调用方必须传入内部常量表名，禁止拼接外部输入。
func (d *DB) SelectFrom(table string) *goqu.SelectDataset {
	return d.Database.From(goqu.L(table))
}

// FromSub 以子查询为来源构造查询，用于按子表去重后再聚合。
func (d *DB) FromSub(query *goqu.SelectDataset, alias string) *goqu.SelectDataset {
	return d.Database.From(query.As(alias))
}

// FromLiteral 以原生 SQL 表达式作为查询来源。
//
// 用于 goqu 无法建模、需手工拼接 TDengine 专有子句（如 PARTITION BY TBNAME +
// INTERVAL）的子查询；调用方负责保证子查询内的值已内联转义（goqu 默认
// 非 Prepared 渲染）或占位符参数可随外层语句透传。
func (d *DB) FromLiteral(expr exp.LiteralExpression) *goqu.SelectDataset {
	return d.Database.From(expr)
}

// QueryRows 执行 goqu 数据集并返回动态列结果。
func (d *DB) QueryRows(ctx context.Context, ds *goqu.SelectDataset) ([]Row, error) {
	statement, args, err := ds.ToSQL()
	if err != nil {
		return nil, fmt.Errorf("render sql failed: %w", err)
	}
	return d.QuerySQL(ctx, statement, args...)
}

// QueryRowsSuffix 在数据集 SQL 末尾追加 TDengine 专有子句后执行。
//
// 用于 goqu 不建模的语法：INTERVAL(...)、PARTITION BY TBNAME、HAVING
// LAST_ROW(...)。调用方应先把 ORDER BY / LIMIT 追加到 suffix 中，因为
// goqu 生成的 SQL 已包含这些子句时无法再插入中间片段。
func (d *DB) QueryRowsSuffix(ctx context.Context, ds *goqu.SelectDataset, suffix string) ([]Row, error) {
	statement, args, err := ds.ToSQL()
	if err != nil {
		return nil, fmt.Errorf("render sql failed: %w", err)
	}
	return d.QuerySQL(ctx, statement+" "+suffix, args...)
}

// ScanStructs 执行 goqu 数据集并把结果扫描到 dest。
//
// dest 必须是 []struct 的指针；走 goqu ScanStructsContext，返回列必须在
// struct 中有对应字段。ToSQL 返回的 args 原样透传，兼容 Prepared(true)。
// 返回动态列的 QueryRaw 仍使用 QueryContext + []Row。
func (d *DB) ScanStructs(ctx context.Context, ds *goqu.SelectDataset, dest any) error {
	statement, args, err := ds.ToSQL()
	if err != nil {
		return fmt.Errorf("render sql failed: %w", err)
	}
	return d.Database.ScanStructsContext(ctx, dest, statement, args...)
}

// ScanStructsSuffix 在数据集末尾追加 TDengine 专有子句后扫描到 dest。
func (d *DB) ScanStructsSuffix(ctx context.Context, ds *goqu.SelectDataset, suffix string, dest any) error {
	statement, args, err := ds.ToSQL()
	if err != nil {
		return fmt.Errorf("render sql failed: %w", err)
	}
	return d.Database.ScanStructsContext(ctx, dest, statement+" "+suffix, args...)
}

// QuerySQL 执行只读 SQL 并按列名返回结果。
// args 与 statement 中的占位符一一对应；Prepared(true) 时由 database/sql 驱动执行。
// SQL 日志由 dbx 的 SQLDatabase 装饰器统一输出，这里不重复记录。
func (d *DB) QuerySQL(ctx context.Context, statement string, args ...any) ([]Row, error) {
	rows, err := d.Database.QueryContext(ctx, statement, args...)
	if err != nil {
		return nil, fmt.Errorf("tdengine query failed: %w", err)
	}
	defer rows.Close()

	columns, err := rows.Columns()
	if err != nil {
		return nil, fmt.Errorf("tdengine columns failed: %w", err)
	}

	result := make([]Row, 0, 16)
	for rows.Next() {
		values := make([]any, len(columns))
		targets := make([]any, len(columns))
		for i := range values {
			targets[i] = &values[i]
		}
		if err := rows.Scan(targets...); err != nil {
			return nil, fmt.Errorf("tdengine scan failed: %w", err)
		}
		row := make(Row, len(columns))
		for i, column := range columns {
			row[column] = normalizeValue(values[i])
		}
		result = append(result, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("tdengine iterate failed: %w", err)
	}
	return result, nil
}

// ExecSQL 执行一条非查询语句（如 DROP TABLE），返回受影响行数。
//
// statement 由调用方构造，调用方必须先完成库名/表名白名单校验；
// 本方法不使用占位符参数，禁止直接拼接外部输入。
func (d *DB) ExecSQL(ctx context.Context, statement string) (int64, error) {
	result, err := d.Database.Db.ExecContext(ctx, statement)
	if err != nil {
		return 0, fmt.Errorf("tdengine exec failed: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("tdengine affected rows failed: %w", err)
	}
	return affected, nil
}

// Close 释放底层连接。
func (d *DB) Close() error {
	closer, ok := d.Database.Db.(interface{ Close() error })
	if !ok {
		return nil
	}
	return closer.Close()
}

// RawColumn 自定义 SQL 结果列元数据。
type RawColumn struct {
	// Name 列名。
	Name string
	// Type 数据库类型名。
	Type string
}

// RawCell 一个结果单元格。
type RawCell struct {
	// Value 字符串化后的值；IsNull 为 true 时为空串。
	Value string
	// IsNull 是否为 SQL NULL。
	IsNull bool
	// Truncated 是否因单元格字符上限被裁剪。
	Truncated bool
}

// RawResult 自定义 SQL 结果。
type RawResult struct {
	// Columns 列元数据。
	Columns []RawColumn
	// Rows 行数据，每行按列顺序存放单元格。
	Rows [][]RawCell
	// Truncated 是否因为行数上限被截断。
	Truncated bool
	// CellsTruncated 是否存在被字符上限裁剪的单元格。
	CellsTruncated bool
}

// QueryRaw 执行自定义只读 SQL，返回动态列结果。
// 调用方必须先做 SQL 白名单校验；这里只负责执行、限制返回行数与单元格长度。
// cellMaxChars <= 0 表示不裁剪单元格；裁剪按字符（rune）计，不切断多字节字符。
// QueryRaw 自身带审计日志，因此用 WithoutSQLTrace 关闭 SQLDatabase 的重复 info 日志。
func (d *DB) QueryRaw(ctx context.Context, statement string, maxRows, cellMaxChars int) (*RawResult, error) {
	if maxRows <= 0 {
		maxRows = 1000
	}
	rows, err := d.Database.Db.QueryContext(dbx.WithoutSQLTrace(ctx), statement)
	if err != nil {
		return nil, fmt.Errorf("tdengine query failed: %w", err)
	}
	defer rows.Close()

	columnTypes, err := rows.ColumnTypes()
	if err != nil {
		return nil, fmt.Errorf("tdengine columns failed: %w", err)
	}
	result := &RawResult{Columns: make([]RawColumn, 0, len(columnTypes))}
	for _, column := range columnTypes {
		result.Columns = append(result.Columns, RawColumn{
			Name: column.Name(),
			Type: column.DatabaseTypeName(),
		})
	}

	width := len(result.Columns)
	values := make([]any, width)
	targets := make([]any, width)
	for i := range values {
		targets[i] = &values[i]
	}
	for rows.Next() {
		if len(result.Rows) >= maxRows {
			result.Truncated = true
			break
		}
		if err := rows.Scan(targets...); err != nil {
			return nil, fmt.Errorf("tdengine scan failed: %w", err)
		}
		row := make([]RawCell, width)
		for i := range values {
			value, isNull := formatRawValue(values[i])
			if !isNull && cellMaxChars > 0 {
				if clipped, truncated := truncateRawCell(value, cellMaxChars); truncated {
					value = clipped
					result.CellsTruncated = true
					row[i] = RawCell{Value: value, Truncated: true}
					continue
				}
			}
			row[i] = RawCell{Value: value, IsNull: isNull}
		}
		result.Rows = append(result.Rows, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("tdengine iterate failed: %w", err)
	}
	return result, nil
}

// formatRawValue 把驱动返回值统一成字符串，并返回是否为 NULL。
func formatRawValue(value any) (string, bool) {
	switch v := value.(type) {
	case nil:
		return "", true
	case []byte:
		return string(v), false
	case time.Time:
		return carbonx.FormatDateTimeMicroOrEmpty(v), false
	default:
		return fmt.Sprint(v), false
	}
}

// truncateRawCell 按字符数裁剪单元格，超出时追加省略号。
func truncateRawCell(value string, maxChars int) (string, bool) {
	runes := []rune(value)
	if len(runes) <= maxChars {
		return value, false
	}
	return string(runes[:maxChars]) + "…", true
}

// Row 一行查询结果，键为列名，值为驱动返回的原始类型。
type Row map[string]any

// TBName 返回 TDengine 伪列 TBNAME。
// TBNAME 必须保持未加引号，使用 goqu.C 会被渲染成普通列名而报错。
func TBName() exp.LiteralExpression { return goqu.L("TBNAME") }

// WStart 返回窗口起点伪列 _wstart，同样必须保持未加引号。
func WStart() exp.LiteralExpression { return goqu.L("_wstart") }

// LastRow 返回 LAST_ROW(column) 表达式，column 必须是内部白名单列名。
func LastRow(column string) exp.LiteralExpression {
	if !validIdentifier(column) {
		panic(fmt.Sprintf("tsdbx: invalid column %q", column))
	}
	return goqu.L(fmt.Sprintf("LAST_ROW(%s)", column))
}

// IntervalClause 生成 TDengine INTERVAL 子句，单位微秒。
func IntervalClause(interval time.Duration) string {
	return fmt.Sprintf("INTERVAL(%du)", interval.Microseconds())
}

// PageSuffix 在窗口查询子句后追加下推排序与分页子句。
//
// goqu 渲染的 SQL 已定型，窗口聚合查询的 PARTITION BY / INTERVAL / ORDER BY /
// LIMIT / OFFSET 都只能以 suffix 形式追加（见 QueryRowsSuffix）。TDengine
// 3.3.8.8 实测：窗口聚合查询带 ORDER BY 时 LIMIT/OFFSET 全局生效（不带
// ORDER BY 时按分区生效），因此 ORDER BY 是分页正确性的一部分，不可省略。
// 排序列固定窗口起点 _wstart 在前、orderCols 在后，与各行 (窗口, 分组) 唯一
// 键一致，保证跨页定位稳定；orderCols 均为调用方传入的内部列名常量。
// pageSize/offset 为调用方校验后的整数，offset 为 0 时省略 OFFSET 子句。
func PageSuffix(windowClause string, orderCols []string, pageSize, offset int) string {
	order := append([]string{"_wstart"}, orderCols...)
	page := " ORDER BY " + strings.Join(order, ", ") + fmt.Sprintf(" LIMIT %d", pageSize+1)
	if offset > 0 {
		page += fmt.Sprintf(" OFFSET %d", offset)
	}
	return windowClause + page
}

// IntervalClauseAligned 生成按指定时区本地零点对齐的自然日窗口子句。
//
// TDengine 的 INTERVAL 窗口对齐基准固定是 Unix epoch (UTC)，服务端/客户端
// 的 timezone 参数只作用于时间值的解析和显示，不参与窗口边界计算；offset
// 是唯一能挪动对齐点的手段。本函数把「按业务时区自然日对齐」封装为一处：
//
//	interval == 24h → INTERVAL(1d, <24h - zoneOffset mod 24h>)
//	例如 Asia/Shanghai (UTC+8) → INTERVAL(1d, 16h)，窗口起点为本地 00:00:00。
//	UTC (offset=0) → INTERVAL(1d, 0u)，窗口无需偏移。
//
// 非 24h 的自然单位粒度（月/年）TDengine 无法用固定偏移表达，返回错误，
// 由调用方决定是否使用 INTERVAL(1n) / INTERVAL(1y) 自然历法窗口。
// loc 为 nil 时按 UTC 处理（offset = 0）。
func IntervalClauseAligned(interval time.Duration, loc *time.Location) (string, error) {
	if interval != 24*time.Hour {
		return "", fmt.Errorf("tsdbx: only 24h natural-day alignment is supported, got %s", interval)
	}
	_, zoneOffset := time.Date(2024, 1, 1, 0, 0, 0, 0, locOrUTC(loc)).Zone()
	// zoneOffset 单位秒；正表示 UTC+ (东区)。
	// 对齐本地零点所需 TDengine offset = (24*3600 - zoneOffset) % (24*3600)
	// UTC+8 → (86400-28800)%86400 = 57600s = 16h
	// UTC+0 → (86400-0)%86400 = 0s
	// UTC-5 → (86400-(-18000))%86400 = 104400%86400 = 18000s = 5h
	offsetSec := (24*3600 - zoneOffset) % (24 * 3600)
	if offsetSec < 0 {
		offsetSec += 24 * 3600
	}
	offset := time.Duration(offsetSec) * time.Second
	return fmt.Sprintf("INTERVAL(1d, %du)", offset.Microseconds()), nil
}

// DayIntervalClause 生成按 Asia/Shanghai 本地零点对齐的 24 小时窗口子句。
//
// 项目统一使用 Asia/Shanghai 业务时区，东八区 UTC+8 对齐本地零点需要 16h 偏移：
//
//	INTERVAL(1d, 16h) → 窗口起点为东八区的 00:00:00
//
// 此函数封装该规则，避免各业务层散落硬编码 16h 魔法数字；
// 需要其他时区对齐时使用 IntervalClauseAligned。
func DayIntervalClause() string {
	return "INTERVAL(1d, 16h)"
}

// locOrUTC 空时区按 UTC 处理。
func locOrUTC(loc *time.Location) *time.Location {
	if loc == nil {
		return time.UTC
	}
	return loc
}

// PartitionByTBNameClause 按子表分区，用于 LAST_ROW 逐点位聚合。
const PartitionByTBNameClause = "PARTITION BY TBNAME"

// normalizeValue 把驱动返回的字节切片统一成字符串。
func normalizeValue(value any) any {
	if b, ok := value.([]byte); ok {
		return string(b)
	}
	return value
}

// validIdentifier 校验 SQL 标识符，只允许字母、数字与下划线。
func validIdentifier(value string) bool {
	if value == "" {
		return false
	}
	for _, c := range value {
		switch {
		case c == '_':
		case c >= 'a' && c <= 'z':
		case c >= 'A' && c <= 'Z':
		case c >= '0' && c <= '9':
		default:
			return false
		}
	}
	return true
}
