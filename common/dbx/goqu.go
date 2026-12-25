package dbx

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/doug-martin/goqu/v9"
	"github.com/doug-martin/goqu/v9/exp"
	"github.com/zeromicro/go-zero/core/logx"
	"gorm.io/gorm"
)

// defaultSlowThreshold 慢 SQL 阈值，与 go-zero sqlx 默认值保持一致。
const defaultSlowThreshold = 500 * time.Millisecond

// GoquOption 配置 goqu.Database。
type GoquOption func(*goqu.Database)

// WithGoquTraceSQL 用带 ctx 的 SQLDatabase 包装底层连接。
//
// goqu.Logger 的 Printf 没有 ctx，会丢 trace/span；这里改为包装 SQLDatabase，
// 在 QueryContext/ExecContext 内使用 logx.WithContext(ctx) 输出 SQL，
// 只创建一个实例，不按查询重复构造 goqu.Database。
// fields 为附加到每条 SQL 日志的固定字段，例如 driver=tdengine。
func WithGoquTraceSQL(enabled bool, fields ...logx.LogField) GoquOption {
	return func(database *goqu.Database) {
		if !enabled {
			return
		}
		raw, ok := database.Db.(*sql.DB)
		if !ok {
			return
		}
		database.Db = &traceSQLDatabase{
			db:     raw,
			fields: append([]logx.LogField(nil), fields...),
		}
	}
}

// GoquDialectForGorm 根据 GORM 方言推断 goqu 使用的方言名称。
// MySQL 使用反引号 + ? 占位符，SQLite 使用 dbx 注册的 sqlite 别名；
// PostgreSQL、openGauss、金仓等 PG 兼容库使用 goqu 默认方言（双引号 + ? 占位符），
// 这样表达式交给 gorm.Expr 时仍由 GORM 负责最终的占位符转换。
func GoquDialectForGorm(db *gorm.DB) string {
	if db == nil || db.Dialector == nil {
		return "default"
	}
	return goquDialectForGormDialectorName(db.Dialector.Name())
}

func goquDialectForGormDialectorName(name string) string {
	switch name {
	case "mysql":
		return string(DatabaseTypeMySQL)
	case "sqlite":
		return string(DatabaseTypeSQLite)
	case "postgres", "dm", "kingbase":
		// PG、openGauss、达梦、金仓统一使用双引号标识符 + ? 占位符。
		return "default"
	default:
		return "default"
	}
}

// GoquExpressionSQL 把 goqu 表达式渲染为 GORM gorm.Expr 可用的 SQL 与参数。
// 占位符统一为 ?，由 GORM 根据目标数据库方言转换为 $n 或保持 ?。
func GoquExpressionSQL(db *gorm.DB, expression exp.Expression) (string, []any, error) {
	query := goqu.Dialect(GoquDialectForGorm(db)).Select(expression).Prepared(true)
	sqlText, args, err := query.ToSQL()
	if err != nil {
		return "", nil, err
	}
	const selectPrefix = "SELECT "
	if !strings.HasPrefix(sqlText, selectPrefix) {
		return "", nil, fmt.Errorf("goqu expression sql unexpected: %s", sqlText)
	}
	outArgs := make([]any, len(args))
	copy(outArgs, args)
	return strings.TrimPrefix(sqlText, selectPrefix), outArgs, nil
}

// NewGoqu 创建 goqu.Database 并应用可选配置。
// dialect 为 goqu 方言名，db 为底层 database/sql 连接。
func NewGoqu(dialect string, db goqu.SQLDatabase, opts ...GoquOption) *goqu.Database {
	database := goqu.New(dialect, db)
	for _, opt := range opts {
		opt(database)
	}
	return database
}

// WithoutSQLTrace 关闭当前上下文的成功 SQL 流水，错误日志仍保留。
func WithoutSQLTrace(ctx context.Context) context.Context {
	return context.WithValue(ctx, skipSQLTraceKey{}, true)
}

type skipSQLTraceKey struct{}

// traceSQLDatabase 在 SQLDatabase 层记录带 ctx 的 SQL 日志。
type traceSQLDatabase struct {
	db     *sql.DB
	fields []logx.LogField
}

// Close 释放底层连接池。
func (d *traceSQLDatabase) Close() error {
	return d.db.Close()
}

func (d *traceSQLDatabase) Begin() (*sql.Tx, error) {
	return d.db.Begin()
}

func (d *traceSQLDatabase) BeginTx(ctx context.Context, opts *sql.TxOptions) (*sql.Tx, error) {
	return d.db.BeginTx(ctx, opts)
}

func (d *traceSQLDatabase) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	started := time.Now()
	result, err := d.db.ExecContext(ctx, query, args...)
	d.log(ctx, "exec", query, args, started, err)
	return result, err
}

func (d *traceSQLDatabase) PrepareContext(ctx context.Context, query string) (*sql.Stmt, error) {
	started := time.Now()
	stmt, err := d.db.PrepareContext(ctx, query)
	d.log(ctx, "prepare", query, nil, started, err)
	return stmt, err
}

func (d *traceSQLDatabase) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	started := time.Now()
	rows, err := d.db.QueryContext(ctx, query, args...)
	d.log(ctx, "query", query, args, started, err)
	return rows, err
}

func (d *traceSQLDatabase) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	started := time.Now()
	row := d.db.QueryRowContext(ctx, query, args...)
	d.log(ctx, "query", query, args, started, nil)
	return row
}

// log 输出带 trace/span 的 SQL 日志，格式与 go-zero sqlx 对齐：
//
//	info:  sql query: SELECT ...
//	slow:  [SQL] query: slowcall - SELECT ...
//	error: stmt: SELECT ..., error: ...
//
// 参数会内联到语句中，避免日志里再出现独立的 args 字段；错误始终记录，
// 成功流水可被 WithoutSQLTrace 关闭。
func (d *traceSQLDatabase) log(ctx context.Context, command, query string, args []any, started time.Time, err error) {
	duration := time.Since(started)
	stmt := formatSQL(query, args)
	logger := logx.WithContext(ctx)
	if len(d.fields) > 0 {
		logger = logger.WithFields(d.fields...)
	}
	if duration > defaultSlowThreshold {
		logger.WithDuration(duration).Slowf("[SQL] %s: slowcall - %s", command, stmt)
	} else if err == nil && !isSQLTraceDisabled(ctx) {
		logger.WithDuration(duration).Infof("sql %s: %s", command, stmt)
	}
	if err != nil {
		logger.Errorf("stmt: %s, error: %s", stmt, err.Error())
	}
}

// formatSQL 把参数内联进 SQL，输出与 go-zero sqlx 一致的日志文本。
//
// goqu 默认会把值内联到语句中，此时 args 为空，直接返回原语句；
// Prepared(true) 时 args 为 ? 占位符实参，这里按顺序替换并转义。
func formatSQL(query string, args []any) string {
	if len(args) == 0 {
		return query
	}
	var b strings.Builder
	b.Grow(len(query) + len(args)*16)
	argIndex := 0
	for i := 0; i < len(query); i++ {
		switch ch := query[i]; ch {
		case '?':
			if argIndex >= len(args) {
				b.WriteString(query[i:])
				return b.String()
			}
			writeSQLValue(&b, args[argIndex])
			argIndex++
		case '\'', '"', '`':
			end := i + 1
			for end < len(query) {
				cur := query[end]
				if cur == '\\' {
					end += 2
					continue
				}
				if cur == ch {
					break
				}
				end++
			}
			if end >= len(query) {
				b.WriteString(query[i:])
				return b.String()
			}
			b.WriteString(query[i : end+1])
			i = end
		default:
			b.WriteByte(ch)
		}
	}
	return b.String()
}

// writeSQLValue 按 go-zero sqlx 的规则输出单个参数。
func writeSQLValue(b *strings.Builder, arg any) {
	switch v := arg.(type) {
	case nil:
		b.WriteString("NULL")
	case bool:
		if v {
			b.WriteByte('1')
		} else {
			b.WriteByte('0')
		}
	case string:
		b.WriteByte('\'')
		b.WriteString(escapeSQLString(v))
		b.WriteByte('\'')
	case []byte:
		b.WriteByte('\'')
		b.WriteString(escapeSQLString(string(v)))
		b.WriteByte('\'')
	case time.Time:
		b.WriteByte('\'')
		b.WriteString(v.String())
		b.WriteByte('\'')
	default:
		b.WriteString(fmt.Sprint(v))
	}
}

// escapeSQLString 转义字符串参数，保持与 go-zero sqlx 一致。
func escapeSQLString(value string) string {
	var b strings.Builder
	b.Grow(len(value))
	for _, ch := range value {
		switch ch {
		case 0:
			b.WriteString(`\0`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\x1a':
			b.WriteString(`\x1a`)
		case '\'':
			b.WriteString(`\'`)
		case '"':
			b.WriteString(`\"`)
		default:
			b.WriteRune(ch)
		}
	}
	return b.String()
}

func isSQLTraceDisabled(ctx context.Context) bool {
	disabled, _ := ctx.Value(skipSQLTraceKey{}).(bool)
	return disabled
}
