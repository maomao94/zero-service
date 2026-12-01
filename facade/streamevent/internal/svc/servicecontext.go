package svc

import (
	"zero-service/common/iec104/rawpoint"
	"zero-service/common/tsdbx"
	"zero-service/facade/streamevent/internal/config"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

type ServiceContext struct {
	Config config.Config
	Tsdb   tsdbx.Writer
}

func NewServiceContext(c config.Config) *ServiceContext {
	if c.DisableStmtLog {
		sqlx.DisableStmtLog()
	}

	writer, err := tsdbx.New(c.TaosDB, rawpoint.Schemas()...)
	logx.Must(err)

	return &ServiceContext{
		Config: c,
		Tsdb:   writer,
	}
}
