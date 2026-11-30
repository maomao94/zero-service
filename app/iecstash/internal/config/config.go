package config

import (
	"time"
	"zero-service/common/configx"

	"github.com/zeromicro/go-zero/zrpc"
	"zero-service/common/nacosx"
)

type Config struct {
	zrpc.RpcServerConf
	KafkaASDUConfig configx.KafkaConsumerConf
	NacosConfig     nacosx.ServiceConfig `json:",optional"`
	StreamEventConf zrpc.RpcClientConf
	DB              struct {
		DataSource string `json:",optional"`
	} `json:",optional"`
	// PushAsduChunkBytes 是 gRPC PushChunkAsdu 的单批字节上限；未配置时默认 1048576 字节（1MB），约 1700~2500 条 ASDU。
	PushAsduChunkBytes int `json:",default=1048576"` // 1MB（1048576 字节）
	// PushAsduFlushInterval 是 gRPC 最大攒批延迟；未配置时默认 200ms。
	PushAsduFlushInterval time.Duration `json:",default=200ms"`
	GracePeriod           time.Duration `json:",default=10s"`
}
