package tsdbx

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"zero-service/common/dbx"

	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

const (
	// defaultQueryLimit 未指定 Limit 时的默认返回行数。
	defaultQueryLimit = 1000
	// queryTimeLayout 查询时间字面量格式，固定 6 位小数以对齐微秒精度。
	queryTimeLayout = "2006-01-02 15:04:05.000000"
)

// queryLocation 查询时间条件的时区，需与库会话时区（DSN timezone）一致。
var queryLocation = time.FixedZone("CST", 8*60*60)

// aggFuncs 支持的聚合函数白名单，避免把外部输入直接拼进 SQL。
var aggFuncs = map[AggFunc]struct{}{
	AggAvg:   {},
	AggMax:   {},
	AggMin:   {},
	AggFirst: {},
	AggLast:  {},
	AggSum:   {},
	AggCount: {},
}

// tdengineReader 基于 TDengine 的查询器。
//
// 原始查询返回表内全部列，聚合查询固定返回 ts（窗口起点）与 value 两列。
//
// 为什么不用 SqlConn.QueryRowsCtx：go-zero 的 QueryRowsCtx 只支持编译期
// struct 或标量映射，且 struct 字段类型必须与列类型一一对应。IEC 104 的
// 13 张超表列集合不同，同一列名（如 ioa_value）在不同表里还有 BOOL/INT/
// FLOAT 三种类型，固定 struct 覆盖不了。RawDB 与 SqlConn 共用同一个连接池，
// 这里只借用 database/sql 的动态列扫描能力，不额外建连接、不绕过连接配置。
type tdengineReader struct {
	conn   sqlx.SqlConn
	dbName string
}

func newTDengineReader(cfg Config) (Reader, error) {
	if _, err := dbx.ParseTaosDSN(cfg.DataSource); err != nil {
		return nil, fmt.Errorf("invalid tdengine data source: %w", err)
	}

	return &tdengineReader{
		conn:   dbx.NewTaosWithConf(cfg.TaosConf),
		dbName: cfg.DBName,
	}, nil
}

func (r *tdengineReader) Query(ctx context.Context, q Query) ([]Row, error) {
	stmt, err := r.buildSQL(q)
	if err != nil {
		return nil, err
	}

	db, err := r.conn.RawDB()
	if err != nil {
		return nil, fmt.Errorf("tdengine query %s raw db failed: %w", q.Table, err)
	}
	rows, err := db.QueryContext(ctx, stmt)
	if err != nil {
		return nil, fmt.Errorf("tdengine query %s failed: %w", q.Table, err)
	}
	defer rows.Close()

	columns, err := rows.Columns()
	if err != nil {
		return nil, fmt.Errorf("tdengine query %s columns failed: %w", q.Table, err)
	}

	result := make([]Row, 0, 16)
	for rows.Next() {
		values := make([]any, len(columns))
		targets := make([]any, len(columns))
		for i := range values {
			targets[i] = &values[i]
		}
		if err := rows.Scan(targets...); err != nil {
			return nil, fmt.Errorf("tdengine query %s scan failed: %w", q.Table, err)
		}

		row := make(Row, len(columns))
		for i, column := range columns {
			row[column] = normalizeValue(values[i])
		}
		result = append(result, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("tdengine query %s iterate failed: %w", q.Table, err)
	}

	return result, nil
}

func (r *tdengineReader) Close() error {
	db, err := r.conn.RawDB()
	if err != nil {
		return err
	}
	return db.Close()
}

// buildSQL 拼装查询语句。表名、库名、列名与聚合函数均来自内部映射，
// 仍按白名单校验，避免后续调用方误传外部输入。
func (r *tdengineReader) buildSQL(q Query) (string, error) {
	if !validIdentifier(r.dbName) {
		return "", fmt.Errorf("tsdb query: invalid database %q", r.dbName)
	}
	if !validIdentifier(q.Table) {
		return "", fmt.Errorf("tsdb query: invalid table %q", q.Table)
	}

	limit := q.Limit
	if limit <= 0 {
		limit = defaultQueryLimit
	}
	order := "ASC"
	if q.Desc {
		order = "DESC"
	}
	where, err := buildWhere(q.Start, q.End, q.Filters)
	if err != nil {
		return "", err
	}

	if q.Agg == nil {
		return fmt.Sprintf("SELECT * FROM %s.%s%s ORDER BY ts %s LIMIT %d",
			r.dbName, q.Table, where, order, limit), nil
	}

	if q.Agg.Interval <= 0 {
		return "", errors.New("tsdb query: aggregate interval must be greater than 0")
	}
	if _, ok := aggFuncs[q.Agg.Func]; !ok {
		return "", fmt.Errorf("tsdb query: unsupported aggregate func %q", q.Agg.Func)
	}
	if !validIdentifier(q.Agg.ValueColumn) {
		return "", fmt.Errorf("tsdb query: invalid value column %q", q.Agg.ValueColumn)
	}

	return fmt.Sprintf("SELECT _wstart AS ts, %s(%s) AS %s FROM %s.%s%s INTERVAL(%du) ORDER BY ts %s LIMIT %d",
		q.Agg.Func, q.Agg.ValueColumn, AggValueColumn, r.dbName, q.Table, where, q.Agg.Interval, order, limit), nil
}

// buildWhere 生成时间与标签条件，Start/End 为 0 时省略对应边界。
func buildWhere(start, end int64, filters []Filter) (string, error) {
	conditions := make([]string, 0, len(filters)+2)
	for _, filter := range filters {
		if !validIdentifier(filter.Column) {
			return "", fmt.Errorf("tsdb query: invalid filter column %q", filter.Column)
		}
		value, err := formatFilterValue(filter.Value)
		if err != nil {
			return "", fmt.Errorf("tsdb query: filter %s: %w", filter.Column, err)
		}
		conditions = append(conditions, fmt.Sprintf("%s = %s", filter.Column, value))
	}
	if start > 0 {
		conditions = append(conditions, fmt.Sprintf("ts >= '%s'", formatMicro(start)))
	}
	if end > 0 {
		conditions = append(conditions, fmt.Sprintf("ts <= '%s'", formatMicro(end)))
	}
	if len(conditions) == 0 {
		return "", nil
	}
	return " WHERE " + strings.Join(conditions, " AND "), nil
}

// formatFilterValue 渲染等值条件，只允许字符串、整数与布尔，字符串做单引号转义。
func formatFilterValue(value any) (string, error) {
	switch v := value.(type) {
	case string:
		return "'" + strings.ReplaceAll(v, "'", "''") + "'", nil
	case int:
		return strconv.FormatInt(int64(v), 10), nil
	case int8:
		return strconv.FormatInt(int64(v), 10), nil
	case int16:
		return strconv.FormatInt(int64(v), 10), nil
	case int32:
		return strconv.FormatInt(int64(v), 10), nil
	case int64:
		return strconv.FormatInt(v, 10), nil
	case uint:
		return strconv.FormatUint(uint64(v), 10), nil
	case uint8:
		return strconv.FormatUint(uint64(v), 10), nil
	case uint16:
		return strconv.FormatUint(uint64(v), 10), nil
	case uint32:
		return strconv.FormatUint(uint64(v), 10), nil
	case uint64:
		return strconv.FormatUint(v, 10), nil
	case bool:
		return strconv.FormatBool(v), nil
	default:
		return "", fmt.Errorf("unsupported value type %T", value)
	}
}

// formatMicro 把 Unix 微秒格式化为库会话时区下的微秒精度时间文本。
func formatMicro(value int64) string {
	return time.UnixMicro(value).In(queryLocation).Format(queryTimeLayout)
}

// normalizeValue 把驱动返回的字节切片统一成字符串，其余类型原样返回。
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
