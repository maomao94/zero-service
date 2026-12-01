package config

import (
	"zero-service/common/dbx"
	"zero-service/common/gormx"
	"zero-service/common/nacosx"

	"github.com/zeromicro/go-zero/zrpc"
)

type Config struct {
	zrpc.RpcServerConf
	NacosConfig    nacosx.ServiceConfig `json:",optional"`
	DisableStmtLog bool                 `json:",optional"`
	TaosDB         struct {
		dbx.TaosConf
		// DBName 采集库名，必须与 deploy/tdengine/init.d/01-create_iec104.sql 一致；
		// 用于 INSERT ... USING 的库前缀。
		DBName string `json:",default=default"`
	}
	DB gormx.Config
}
