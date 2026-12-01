package config

import (
	"time"

	"zero-service/common/gormx"
	"zero-service/common/nacosx"

	"github.com/zeromicro/go-zero/zrpc"
)

type Config struct {
	zrpc.RpcServerConf
	NacosConfig    nacosx.ServiceConfig `json:",optional"`
	DisableStmtLog bool                 `json:",optional"`
	TaosDB         struct {
		// DataSource 驱动级参数（timezone/readTimeout/writeTimeout/autoReconnect/reconnect* 等）
		// 统一写在 URL 查询串中，driver-go taosWS 原生支持。
		DataSource string
		DBName     string `json:",default=default"`
		// 以下为 database/sql 连接池参数，DSN 不支持，只能通过配置项设置。
		// 最大打开连接数：streamevent 的 MapReduce 默认 16 个 worker，与其对齐。
		MaxOpenConns int `json:",default=16"`
		// 最大空闲连接数。
		MaxIdleConns int `json:",default=4"`
		// 连接最大生命周期；负值表示不回收。
		ConnMaxLifetime time.Duration `json:",default=30m"`
		// 空闲连接最大存活时间；负值表示不回收。
		ConnMaxIdleTime time.Duration `json:",default=5m"`
	}
	DB gormx.Config
}
