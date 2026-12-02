package config

import (
	"time"

	"zero-service/common/nacosx"
	"zero-service/common/tsdbx"

	"github.com/zeromicro/go-zero/zrpc"
)

type Config struct {
	zrpc.RpcServerConf
	NacosConfig nacosx.ServiceConfig `json:",optional"`
	// Tsdb 时序库只读连接配置。
	// 复用 tsdbx.Config 的连接参数；写入相关参数（MaxRowsPerStmt、
	// MaxSQLBytes、WriteConcurrency）本服务不使用。
	Tsdb tsdbx.Config `json:",optional"`
	// GracePeriod 进程退出前的最大等待时间。
	GracePeriod time.Duration `json:",default=10s"`
}
