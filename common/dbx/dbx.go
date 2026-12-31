package dbx

import (
	"strings"

	"github.com/doug-martin/goqu/v9"
	"github.com/doug-martin/goqu/v9/dialect/mysql"
	_ "github.com/doug-martin/goqu/v9/dialect/postgres"
	"github.com/doug-martin/goqu/v9/dialect/sqlite3"
	"github.com/doug-martin/goqu/v9/exp"
	_ "github.com/go-sql-driver/mysql" // MySQL驱动
	_ "github.com/lib/pq"              // PostgreSQL驱动
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/postgres"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

type DatabaseType string

const (
	DatabaseTypeMySQL    DatabaseType = "mysql"
	DatabaseTypePostgres DatabaseType = "postgres"
	DatabaseTypeSQLite   DatabaseType = "sqlite"
	DatabaseTypeTAOS     DatabaseType = "taos"
)

// ParseDatabaseType 根据 DSN 前缀判断数据库类型，不再兼容无前缀的
// TDengine http()/ws() 写法。
func ParseDatabaseType(datasource string) DatabaseType {
	dsn := strings.TrimSpace(datasource)
	lower := strings.ToLower(dsn)
	switch {
	case strings.HasPrefix(lower, taosScheme):
		return DatabaseTypeTAOS
	case strings.HasPrefix(lower, "file:") || strings.HasPrefix(lower, "sqlite://") ||
		strings.HasPrefix(lower, "sqlite3://") || strings.Contains(dsn, ".db"):
		return DatabaseTypeSQLite
	case strings.HasPrefix(lower, "postgres://") || strings.HasPrefix(lower, "postgresql://"):
		return DatabaseTypePostgres
	case strings.Contains(lower, "@tcp("):
		return DatabaseTypeMySQL
	default:
		return DatabaseTypeMySQL
	}
}

// New 根据数据源前缀自动判断数据库类型并创建连接
// 支持的数据库类型：
// - TAOS: 数据源以"taos://"开头，内部转换为 driver-go 连接
// - SQLite: 数据源以"file:"/"sqlite://"开头或包含".db"后缀
// - MySQL: 数据源包含"@tcp("
// - PostgreSQL: 数据源以"postgres://"或"postgresql://"开头
func New(datasource string, opts ...sqlx.SqlOption) sqlx.SqlConn {
	return newConn(datasource, opts...)
}

func newConn(datasource string, opts ...sqlx.SqlOption) sqlx.SqlConn {
	switch ParseDatabaseType(datasource) {
	case DatabaseTypeSQLite:
		return NewSqlite(datasource, opts...)
	case DatabaseTypeTAOS:
		return NewTaos(datasource, opts...)
	case DatabaseTypePostgres:
		return postgres.New(datasource, opts...)
	default: // DatabaseTypeMySQL and others
		return sqlx.NewMysql(datasource, opts...)
	}
}

func MustNewQoqu(datasource string, opts ...sqlx.SqlOption) *goqu.Database {
	database, err := NewQoqu(datasource, opts...)
	logx.Must(err)
	return database
}

// NewQoqu 创建 goqu 查询构建器。goqu 直接使用 database/sql 的 *sql.DB，
// 无需额外的适配层。
func NewQoqu(datasource string, opts ...sqlx.SqlOption) (*goqu.Database, error) {
	conn := newConn(datasource, opts...)
	db, err := conn.RawDB()
	if err != nil {
		return nil, err
	}

	database := goqu.New(string(ParseDatabaseType(datasource)), db)
	database.Logger(&QoquLog{})
	return database, nil
}

type QoquLog struct {
}

func (log *QoquLog) Printf(format string, v ...any) {
	logx.Infof(format, v...)
}

func init() {
	// goqu 内置的 SQLite dialect 名称是 sqlite3，这里补上项目使用的 sqlite 别名。
	goqu.RegisterDialect(string(DatabaseTypeSQLite), sqlite3.DialectOptions())
	// TDengine SQL 与 MySQL 接近（反引号标识符、? 占位符），基于 MySQL dialect 做少量差异修正。
	goqu.RegisterDialect(string(DatabaseTypeTAOS), taosDialectOptions())
}

// taosDialectOptions 返回 TDengine 使用的 goqu 方言配置。
// MySQL dialect 会把 LIKE 渲染为 LIKE BINARY，TDengine 不支持 BINARY 关键字。
func taosDialectOptions() *goqu.SQLDialectOptions {
	opts := mysql.DialectOptions()
	opts.BooleanOperatorLookup[exp.LikeOp] = []byte("LIKE")
	opts.BooleanOperatorLookup[exp.NotLikeOp] = []byte("NOT LIKE")
	return opts
}
