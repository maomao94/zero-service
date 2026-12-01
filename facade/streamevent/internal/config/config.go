package config

import (
	"zero-service/common/nacosx"
	"zero-service/common/tsdbx"

	"github.com/zeromicro/go-zero/zrpc"
)

type Config struct {
	zrpc.RpcServerConf
	NacosConfig    nacosx.ServiceConfig `json:",optional"`
	DisableStmtLog bool                 `json:",optional"`
	// TaosDB 时序库配置，Type 选择实现，目前支持 tdengine。
	TaosDB tsdbx.Config `json:",optional"`
}
