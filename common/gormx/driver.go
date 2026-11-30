package gormx

import (
	"strings"

	sqlite "github.com/glebarez/sqlite"
	dameng "github.com/godoes/gorm-dameng"
	kingbase "github.com/godoes/gorm-kingbase"
	"github.com/pkg/errors"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

type DatabaseType string

const (
	DatabaseMySQL    DatabaseType = "mysql"
	DatabasePostgres DatabaseType = "postgres"
	DatabaseSQLite   DatabaseType = "sqlite"
	DatabaseDM       DatabaseType = "dm"
	DatabaseKingbase DatabaseType = "kingbase"
)

func ParseDatabaseType(dsn string) DatabaseType {
	dsn = strings.TrimSpace(dsn)
	lower := strings.ToLower(dsn)
	if lower == "" {
		return DatabaseMySQL
	}
	if strings.HasPrefix(lower, "sqlite://") || strings.HasPrefix(lower, "sqlite3://") || strings.HasPrefix(lower, "file:") || strings.HasPrefix(lower, ":memory:") {
		return DatabaseSQLite
	}
	if strings.HasPrefix(lower, "gaussdb://") {
		// Temporarily disabled: gorm.io/driver/gaussdb has timestamp compatibility
		// issues in PG-compatible mode. Use postgres:// DSNs for GaussDB instead.
		return DatabaseType("gaussdb")
	}
	if strings.HasPrefix(lower, "postgres://") || strings.HasPrefix(lower, "postgresql://") {
		return DatabasePostgres
	}
	if strings.HasPrefix(lower, "mysql://") {
		return DatabaseMySQL
	}
	if strings.HasPrefix(lower, "dm://") {
		return DatabaseDM
	}
	if strings.HasPrefix(lower, "kingbase://") {
		return DatabaseKingbase
	}
	return DatabaseMySQL
}

func GetDialector(dbType DatabaseType, dsn string) (gorm.Dialector, error) {
	switch dbType {
	case DatabaseMySQL:
		return mysql.Open(dsn), nil
	case DatabasePostgres:
		return postgres.Open(dsn), nil
	case DatabaseSQLite:
		return sqlite.Open(dsn), nil
	case DatabaseDM:
		return dameng.Open(dsn), nil
	case DatabaseKingbase:
		return newKingbaseDialector(dsn)
	default:
		return nil, errors.Errorf("unsupported database type: %s", dbType)
	}
}

func GetDatabaseTypeFromDialector(db *gorm.DB) DatabaseType {
	if db == nil || db.Dialector == nil {
		return DatabaseMySQL
	}
	// SQLite 有多个 GORM 方言实现（纯 Go 的 glebarez、CGO 的 gorm.io/driver/sqlite 等），
	// 统一按方言名识别，避免测试或外部初始化使用其他实现时被误判成 MySQL。
	if db.Dialector.Name() == "sqlite" {
		return DatabaseSQLite
	}
	switch db.Dialector.(type) {
	case *mysql.Dialector:
		return DatabaseMySQL
	case *postgres.Dialector:
		return DatabasePostgres
	case *dameng.Dialector:
		return DatabaseDM
	case *kingbase.Dialector:
		return DatabaseKingbase
	default:
		return DatabaseMySQL
	}
}

// RandomOrderExpr 返回当前方言的随机排序表达式，用于 ORDER BY 随机打散。
// Kingbase 基于 PostgreSQL 内核（PG 兼容模式），使用 RANDOM()。
func RandomOrderExpr(dbType DatabaseType) string {
	switch dbType {
	case DatabasePostgres, DatabaseSQLite, DatabaseKingbase:
		return "RANDOM()"
	default:
		return "RAND()"
	}
}
