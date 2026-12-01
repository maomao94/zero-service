package svc

import (
	"zero-service/common/dbx"
	"zero-service/facade/streamevent/internal/config"

	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

type ServiceContext struct {
	Config   config.Config
	TaosConn sqlx.SqlConn
}

func NewServiceContext(c config.Config) *ServiceContext {
	if c.DisableStmtLog {
		sqlx.DisableStmtLog()
	}
	svcCtx := &ServiceContext{
		Config: c,
	}
	svcCtx.TaosConn = dbx.NewTaosWithConf(c.TaosDB.TaosConf)
	return svcCtx
}
