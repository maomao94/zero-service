package dbx

import (
	_ "github.com/glebarez/go-sqlite"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

const sqliteDriverName = "sqlite"

func NewSqlite(datasource string, opts ...sqlx.SqlOption) sqlx.SqlConn {
	return sqlx.NewSqlConn(sqliteDriverName, datasource, opts...)
}
