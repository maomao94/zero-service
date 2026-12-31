package grpcx

import "google.golang.org/grpc"

// MaxMessageSize 放宽后的 gRPC 单条消息收发上限（1 GiB）。
// gRPC 默认接收上限仅 4 MiB，统计类接口一次返回数万行样本时会触发
// ResourceExhausted（received message larger than max），需要在网关与下游客户端显式放宽。
const MaxMessageSize = 1 << 30

// MaxMessageDialOption 返回放宽 gRPC 单条消息收发上限的拨号选项。
func MaxMessageDialOption() grpc.DialOption {
	return grpc.WithDefaultCallOptions(
		grpc.MaxCallRecvMsgSize(MaxMessageSize),
		grpc.MaxCallSendMsgSize(MaxMessageSize),
	)
}

// MaxMessageServerOptions 返回放宽 gRPC 服务端单条消息收发上限的选项。
func MaxMessageServerOptions() []grpc.ServerOption {
	return []grpc.ServerOption{
		grpc.MaxRecvMsgSize(MaxMessageSize),
		grpc.MaxSendMsgSize(MaxMessageSize),
	}
}
