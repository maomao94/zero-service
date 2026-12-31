package svc

import (
	"zero-service/app/bridgemqtt/internal/config"
	"zero-service/app/bridgemqtt/internal/handler"
	"zero-service/common/grpcx"
	"zero-service/common/mqttx"
	"zero-service/facade/streamevent/streamevent"
	"zero-service/socketapp/socketpush/socketpush"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/zrpc"
)

type ServiceContext struct {
	Config     config.Config
	MqttClient mqttx.Client
}

func NewServiceContext(c config.Config) *ServiceContext {
	logx.Must(logx.SetUp(c.Log))
	var streamEventCli streamevent.StreamEventClient
	var socketPushCli socketpush.SocketPushClient
	if len(c.StreamEventConf.Endpoints) > 0 || len(c.StreamEventConf.Target) > 0 {
		streamEventCli = streamevent.NewStreamEventClient(zrpc.MustNewClient(c.StreamEventConf,
			zrpc.WithUnaryClientInterceptor(grpcx.UnaryMetadataInterceptor),
			zrpc.WithDialOption(grpcx.MaxMessageDialOption()),
		).Conn())
	}
	if len(c.SocketPushConf.Endpoints) > 0 || len(c.SocketPushConf.Target) > 0 {
		socketPushCli = socketpush.NewSocketPushClient(zrpc.MustNewClient(c.SocketPushConf,
			zrpc.WithUnaryClientInterceptor(grpcx.UnaryMetadataInterceptor),
			zrpc.WithDialOption(grpcx.MaxMessageDialOption()),
		).Conn())
	}
	mqttCLi := mqttx.MustNewClient(c.MqttConfig,
		mqttx.WithOnReady(func(cli mqttx.Client) {
			logx.Infof("[mqtt] OnReady, client=%s", cli.GetClientID())
			// 注册转发 handler
			for _, topic := range c.MqttConfig.SubscribeTopics {
				cli.AddHandler(topic, handler.NewMqttStreamHandler(cli.GetClientID(), streamEventCli, socketPushCli, c.EventMapping, c.DefaultEvent, c.LogConfig))
			}
		}),
	)
	return &ServiceContext{
		Config:     c,
		MqttClient: mqttCLi,
	}
}
