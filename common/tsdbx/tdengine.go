package tsdbx

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"zero-service/common/carbonx"

	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"golang.org/x/sync/errgroup"
)

// tdengineWriter 基于 TDengine 的批量写入器。
//
// 写入策略：
//  1. 按「子表 + 标签」分组，保持首次出现顺序；
//  2. 每组合并成多行 INSERT，受 MaxRowsPerStmt 与 MaxSQLBytes 双重限制；
//  3. 同组内串行执行，保证同一子表（同一点位）的写入顺序。
type tdengineWriter struct {
	conn    sqlx.SqlConn
	dbName  string
	schemas map[string]Schema

	maxRows     int
	maxSQLBytes int
	concurrency int

	// created 记录已成功写入过（子表已建好）的子表名。
	// 首次写入用 USING ... TAGS 建表，成功后打标；后续写入省略 USING/TAGS，
	// 不再重复发送标签。只依赖本地成功写入，不回查数据库。
	created sync.Map
}

func newTDengineWriter(cfg Config, schemas map[string]Schema, conn sqlx.SqlConn) *tdengineWriter {
	return &tdengineWriter{
		conn:        conn,
		dbName:      cfg.DBName,
		schemas:     schemas,
		maxRows:     cfg.MaxRowsPerStmt,
		maxSQLBytes: cfg.MaxSQLBytes,
		concurrency: cfg.WriteConcurrency,
	}
}

func (w *tdengineWriter) Write(ctx context.Context, points []Point) (int, error) {
	if len(points) == 0 {
		return 0, nil
	}

	groups, err := w.group(points)
	if err != nil {
		return 0, err
	}

	// 跨子表并发、同子表串行：既恢复吞吐，又保证同一点位写入有序。
	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(w.concurrency)

	var inserted atomic.Int64
	for _, grp := range groups {
		grp := grp
		g.Go(func() error {
			statements, err := w.buildStatements(grp)
			if err != nil {
				return err
			}
			for _, stmt := range statements {
				if err := gctx.Err(); err != nil {
					return err
				}
				if _, err := w.conn.ExecCtx(gctx, stmt.sql); err != nil {
					return fmt.Errorf("tdengine insert into %s failed: %w", grp.table, err)
				}
				// 首条语句成功后子表已存在，后续批次可省略 USING/TAGS。
				w.markCreated(grp.table)
				inserted.Add(int64(stmt.rows))
			}
			return nil
		})
	}

	err = g.Wait()
	return int(inserted.Load()), err
}

func (w *tdengineWriter) Close() error {
	db, err := w.conn.RawDB()
	if err != nil {
		return err
	}
	return db.Close()
}

// pointGroup 同一超表、同一子表、同一组标签下的连续记录。
type pointGroup struct {
	table  string
	tags   []any
	schema Schema
	rows   []Point
}

// statement 一条待执行的批量 INSERT 及其行数。
type statement struct {
	sql  string
	rows int
}

// group 按「超表 + 子表 + 渲染后的标签」分组，保持首次出现顺序。
func (w *tdengineWriter) group(points []Point) ([]*pointGroup, error) {
	groups := make([]*pointGroup, 0, len(points))
	index := make(map[string]*pointGroup, len(points))

	for i, p := range points {
		if strings.TrimSpace(p.Table) == "" {
			return nil, fmt.Errorf("tsdb point[%d]: table is required", i)
		}
		schema, err := w.schemaFor(p)
		if err != nil {
			return nil, fmt.Errorf("tsdb point[%d] table %s: %w", i, p.Table, err)
		}
		if len(p.Tags) != len(schema.Tags) {
			return nil, fmt.Errorf("tsdb point[%d] table %s: got %d tags, want %d",
				i, p.Table, len(p.Tags), len(schema.Tags))
		}
		if len(p.Values) != len(schema.Columns) {
			return nil, fmt.Errorf("tsdb point[%d] table %s: got %d values, want %d",
				i, p.Table, len(p.Values), len(schema.Columns))
		}

		tagKey, err := renderValues(schema.Tags, p.Tags)
		if err != nil {
			return nil, fmt.Errorf("tsdb point[%d] table %s: render tags: %w", i, p.Table, err)
		}
		key := schema.Stable + "\x00" + p.Table + "\x00" + tagKey

		g, ok := index[key]
		if !ok {
			g = &pointGroup{table: p.Table, tags: p.Tags, schema: schema}
			index[key] = g
			groups = append(groups, g)
		}
		g.rows = append(g.rows, p)
	}

	return groups, nil
}

// schemaFor 解析点位目标超表；只注册一张超表时允许 Point.Stable 为空。
func (w *tdengineWriter) schemaFor(p Point) (Schema, error) {
	if p.Stable != "" {
		schema, ok := w.schemas[p.Stable]
		if !ok {
			return Schema{}, fmt.Errorf("unknown stable %q", p.Stable)
		}
		return schema, nil
	}
	if len(w.schemas) == 1 {
		for _, schema := range w.schemas {
			return schema, nil
		}
	}
	return Schema{}, fmt.Errorf("stable is required when multiple schemas are registered")
}

// buildStatements 把一个分组切成若干条多行 INSERT。
func (w *tdengineWriter) buildStatements(g *pointGroup) ([]statement, error) {
	prefix, err := w.insertPrefix(g)
	if err != nil {
		return nil, err
	}

	var (
		buf        strings.Builder
		count      int
		statements []statement
	)
	buf.Grow(len(prefix) + 512)
	buf.WriteString(prefix)

	for i, p := range g.rows {
		row, err := renderValues(g.schema.Columns, p.Values)
		if err != nil {
			return nil, fmt.Errorf("tsdb point[%d] table %s: render values: %w", i, p.Table, err)
		}

		// 超出行数或 SQL 字节上限时先提交当前语句。
		if count > 0 && (count >= w.maxRows || buf.Len()+len(row)+1 > w.maxSQLBytes) {
			statements = append(statements, statement{sql: buf.String(), rows: count})
			buf.Reset()
			buf.WriteString(prefix)
			count = 0
		}

		if count > 0 {
			buf.WriteByte(',')
		}
		buf.WriteByte('(')
		buf.WriteString(row)
		buf.WriteByte(')')
		count++
	}

	if count > 0 {
		statements = append(statements, statement{sql: buf.String(), rows: count})
	}

	return statements, nil
}

// insertPrefix 生成 INSERT INTO ... (columns) USING ... TAGS (...) VALUES 前缀。
func (w *tdengineWriter) insertPrefix(g *pointGroup) (string, error) {
	if !validIdentifier(w.dbName) {
		return "", fmt.Errorf("tsdb write: invalid database %q", w.dbName)
	}
	if !validIdentifier(g.table) {
		return "", fmt.Errorf("tsdb write: invalid table %q", g.table)
	}
	if !validIdentifier(g.schema.Stable) {
		return "", fmt.Errorf("tsdb write: invalid stable %q", g.schema.Stable)
	}

	columns := make([]string, 0, len(g.schema.Columns))
	for _, col := range g.schema.Columns {
		columns = append(columns, col.Name)
	}

	// 子表已建好时直接用普通 INSERT，省掉每批重复的 USING/TAGS。
	if w.tableCreated(g.table) {
		return fmt.Sprintf(
			"INSERT INTO %s.%s (%s) VALUES ",
			w.dbName,
			g.table,
			strings.Join(columns, ", "),
		), nil
	}

	tags, err := renderValues(g.schema.Tags, g.tags)
	if err != nil {
		return "", fmt.Errorf("render tags: %w", err)
	}

	return fmt.Sprintf(
		"INSERT INTO %s.%s (%s) USING %s.%s TAGS (%s) VALUES ",
		w.dbName,
		g.table,
		strings.Join(columns, ", "),
		w.dbName,
		g.schema.Stable,
		tags,
	), nil
}

// tableCreated 判断子表是否已成功写入过。
func (w *tdengineWriter) tableCreated(table string) bool {
	_, ok := w.created.Load(table)
	return ok
}

// markCreated 记录子表已建好；只在 INSERT 成功后调用，失败批次会继续带 TAGS 重试。
func (w *tdengineWriter) markCreated(table string) {
	w.created.Store(table, struct{}{})
}

// renderValues 按列定义依次渲染 SQL 字面量，返回逗号分隔的文本。
func renderValues(columns []Column, values []any) (string, error) {
	var buf strings.Builder
	for i, col := range columns {
		literal, err := renderLiteral(col.Kind, values[i])
		if err != nil {
			return "", fmt.Errorf("column %s: %w", col.Name, err)
		}
		if i > 0 {
			buf.WriteString(", ")
		}
		buf.WriteString(literal)
	}
	return buf.String(), nil
}

// renderLiteral 渲染单个 SQL 字面量；nil 统一渲染为 NULL，区分「无值」与零值。
func renderLiteral(kind ColumnKind, v any) (string, error) {
	if v == nil {
		return "NULL", nil
	}
	switch kind {
	case KindTimestamp:
		switch t := v.(type) {
		case time.Time:
			// 统一走 carbonx：保留 t 自身时区，输出微秒精度；若库为 'ms'，TDengine 会自行截断。
			return "'" + carbonx.FormatDateTimeMicro(t) + "'", nil
		case string:
			return "'" + escapeString(t) + "'", nil
		case int64:
			return strconv.FormatInt(t, 10), nil
		case int:
			return strconv.Itoa(t), nil
		default:
			return "", fmt.Errorf("timestamp value must be time.Time, string or int64, got %T", v)
		}
	case KindInt:
		n, ok := toInt64(v)
		if !ok {
			return "", fmt.Errorf("int value must be an integer, got %T", v)
		}
		return strconv.FormatInt(n, 10), nil
	case KindFloat:
		f, ok := toFloat64(v)
		if !ok {
			return "", fmt.Errorf("float value must be numeric, got %T", v)
		}
		if math.IsNaN(f) || math.IsInf(f, 0) {
			return "", fmt.Errorf("float value must be finite, got %v", f)
		}
		return strconv.FormatFloat(f, 'f', -1, 64), nil
	case KindBool:
		b, ok := toBool(v)
		if !ok {
			return "", fmt.Errorf("bool value must be bool or 0/1, got %T", v)
		}
		return strconv.FormatBool(b), nil
	case KindString:
		return "'" + escapeString(fmt.Sprint(v)) + "'", nil
	default:
		return "", fmt.Errorf("unsupported column kind %q", kind)
	}
}

// toInt64 把常见整型与整值浮点收敛成 int64。
func toInt64(v any) (int64, bool) {
	switch n := v.(type) {
	case int:
		return int64(n), true
	case int8:
		return int64(n), true
	case int16:
		return int64(n), true
	case int32:
		return int64(n), true
	case int64:
		return n, true
	case uint:
		return int64(n), true
	case uint8:
		return int64(n), true
	case uint16:
		return int64(n), true
	case uint32:
		return int64(n), true
	case uint64:
		return int64(n), true
	case float32:
		return int64(n), true
	case float64:
		return int64(n), true
	case string:
		parsed, err := strconv.ParseInt(strings.TrimSpace(n), 10, 64)
		if err != nil {
			return 0, false
		}
		return parsed, true
	default:
		return 0, false
	}
}

// toFloat64 把常见数值类型与数值字符串收敛成 float64。
func toFloat64(v any) (float64, bool) {
	switch n := v.(type) {
	case int:
		return float64(n), true
	case int8:
		return float64(n), true
	case int16:
		return float64(n), true
	case int32:
		return float64(n), true
	case int64:
		return float64(n), true
	case uint:
		return float64(n), true
	case uint8:
		return float64(n), true
	case uint16:
		return float64(n), true
	case uint32:
		return float64(n), true
	case uint64:
		return float64(n), true
	case float32:
		return float64(n), true
	case float64:
		return n, true
	case string:
		parsed, err := strconv.ParseFloat(strings.TrimSpace(n), 64)
		if err != nil {
			return 0, false
		}
		return parsed, true
	default:
		return 0, false
	}
}

// toBool 把布尔、0/1 数值与布尔字符串收敛成 bool。
func toBool(v any) (bool, bool) {
	switch b := v.(type) {
	case bool:
		return b, true
	case int:
		return b != 0, true
	case int8:
		return b != 0, true
	case int16:
		return b != 0, true
	case int32:
		return b != 0, true
	case int64:
		return b != 0, true
	case uint:
		return b != 0, true
	case uint8:
		return b != 0, true
	case uint16:
		return b != 0, true
	case uint32:
		return b != 0, true
	case uint64:
		return b != 0, true
	case float32:
		return b != 0, true
	case float64:
		return b != 0, true
	case string:
		parsed, err := strconv.ParseBool(strings.TrimSpace(b))
		if err != nil {
			return false, false
		}
		return parsed, true
	default:
		return false, false
	}
}

// escapeString TDengine 字符串字面量转义。
//
// TDengine 在字符串内识别反斜杠转义（\n、\r、\t、\\、\' 等），因此必须先转义
// 反斜杠，再翻倍单引号，最后去掉 NUL；顺序反过来会把新加的反斜杠再次转义。
func escapeString(s string) string {
	s = strings.ReplaceAll(s, "\x00", "")
	s = strings.ReplaceAll(s, `\`, `\\`)
	return strings.ReplaceAll(s, "'", "''")
}
