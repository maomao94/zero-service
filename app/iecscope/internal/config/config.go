package config

import (
	"time"

	"zero-service/common/gormx"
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
	// DB 关系库连接配置，用于业务类型字典与设备下拉。
	// 未配置时字典接口返回明确错误，时序查询不受影响。
	DB gormx.Config `json:",optional"`
	// RawQueryEnabled 是否允许自定义只读 SQL 查询。
	// 默认关闭；开启后也仅限内部使用，禁止通过开放网关暴露。
	RawQueryEnabled bool `json:",default=false"`
	// GracePeriod 进程退出前的最大等待时间。
	GracePeriod time.Duration `json:",default=10s"`
}
