package config

import (
	"time"

	"zero-service/common/configx"
	"zero-service/common/nacosx"
	"zero-service/common/tsdbx"

	"github.com/zeromicro/go-zero/zrpc"
)

type Config struct {
	zrpc.RpcServerConf
	KafkaASDUConfig configx.KafkaConsumerConf
	NacosConfig     nacosx.ServiceConfig `json:",optional"`
	// DisableStmtLog 关闭 SQL 语句的 info 日志（access.log 不再打印 sql exec）。
	// 只影响成功语句：执行失败仍按 error 级别打印，慢 SQL 仍进慢日志。
	DisableStmtLog bool `json:",optional"`
	// Sink 落点配置，gRPC 转发与时序库直写可单独开关，也可同时开启。
	Sink        SinkConf      `json:",optional"`
	GracePeriod time.Duration `json:",default=10s"`
}

// SinkConf 定义 ASDU 消费后的落点。
type SinkConf struct {
	Grpc GrpcSinkConf `json:",optional"`
	Tsdb TsdbSinkConf `json:",optional"`
}

// GrpcSinkConf 转发给 streamevent 的 gRPC 通道。
type GrpcSinkConf struct {
	// Enable 是否启用 gRPC 转发。
	Enable bool `json:",default=false"`
	// SkipUnassigned 是否丢弃设备和业务类型未配置的 ASDU：
	// deviceId 或 businessType 为空/__unassigned__ 时不写入本通道队列。
	// 仅影响 gRPC 通道，默认 false。
	SkipUnassigned bool `json:",default=false"`
	// StreamEventConf streamevent 客户端配置，Enable=true 时必填。
	StreamEventConf zrpc.RpcClientConf `json:",optional"`
	// ChunkBytes 单批字节上限，默认 1MB，约 1700~2500 条 ASDU。
	ChunkBytes int `json:",default=1048576"`
	// FlushInterval 最大攒批延迟，默认 200ms。
	FlushInterval time.Duration `json:",default=200ms"`
}

// TsdbSinkConf 直接写入时序库的通道。
type TsdbSinkConf struct {
	// Enable 是否启用时序库直写。
	Enable bool `json:",default=false"`
	// SkipUnassigned 是否丢弃设备和业务类型未配置的 ASDU：
	// deviceId 或 businessType 为空/__unassigned__ 时不写入本通道队列。
	// 仅影响时序库通道，默认 false。
	SkipUnassigned bool `json:",default=false"`
	// Config 时序库类型与连接配置。
	tsdbx.Config
	// ChunkBytes 单批字节上限，默认 256KB；需结合 MaxRowsPerStmt/MaxSQLBytes 使用。
	ChunkBytes int `json:",default=262144"`
	// FlushInterval 最大攒批延迟，默认 100ms。
	FlushInterval time.Duration `json:",default=100ms"`
}
