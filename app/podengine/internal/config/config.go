package config

import (
	"github.com/zeromicro/go-zero/zrpc"
	"zero-service/common/gormx"
	"zero-service/common/nacosx"
)

type Config struct {
	zrpc.RpcServerConf
	NacosConfig nacosx.ServiceConfig `json:",optional"`
	// DB 关系库连接配置，用于 Docker 节点注册表 pod_node。
	// 未配置时仅支持运行节点 local。
	DB gormx.Config `json:",optional"`
}
