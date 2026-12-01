package svc

import (
	"zero-service/common/dbx"
	"zero-service/common/gormx"
	"zero-service/facade/streamevent/internal/config"
	"zero-service/model/gormmodel"

	"github.com/zeromicro/go-zero/core/service"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

type ServiceContext struct {
	Config                  config.Config
	TaosConn                sqlx.SqlConn
	SqliteConn              sqlx.SqlConn
	DB                      *gormx.DB
	DevicePointMappingStore *gormmodel.DevicePointMappingStore
}

func NewServiceContext(c config.Config) *ServiceContext {
	if c.DisableStmtLog {
		sqlx.DisableStmtLog()
	}
	svcCtx := &ServiceContext{
		Config: c,
	}
	svcCtx.TaosConn = dbx.NewTaosWithConf(dbx.TaosConf{
		DataSource:      c.TaosDB.DataSource,
		MaxOpenConns:    c.TaosDB.MaxOpenConns,
		MaxIdleConns:    c.TaosDB.MaxIdleConns,
		ConnMaxLifetime: c.TaosDB.ConnMaxLifetime,
		ConnMaxIdleTime: c.TaosDB.ConnMaxIdleTime,
	})
	svcCtx.DB = gormx.MustOpenWithConf(c.DB)
	if c.Mode == service.DevMode || c.Mode == service.TestMode {
		svcCtx.DB.MustAutoMigrate(&gormmodel.GormDevicePointMapping{})
	}
	svcCtx.DevicePointMappingStore = gormmodel.NewDevicePointMappingStore(svcCtx.DB)
	return svcCtx
}
