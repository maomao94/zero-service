package main

import (
	"flag"
	"fmt"

	"zero-service/aiapp/aichat/aichat"
	"zero-service/aiapp/aichat/internal/config"
	"zero-service/aiapp/aichat/internal/server"
	"zero-service/aiapp/aichat/internal/svc"
	_ "zero-service/common/carbonx"
	"zero-service/common/grpcx"
	"zero-service/common/tool"

	"github.com/zeromicro/go-zero/core/conf"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/service"
	"github.com/zeromicro/go-zero/zrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

var configFile = flag.String("f", "etc/aichat.yaml", "the config file")

func main() {
	flag.Parse()

	var c config.Config
	conf.MustLoad(*configFile, &c)

	tool.PrintGoVersion()

	ctx := svc.NewServiceContext(c)

	s := zrpc.MustNewServer(c.RpcServerConf, func(grpcServer *grpc.Server) {
		aichat.RegisterAiChatServer(grpcServer, server.NewAiChatServer(ctx))

		if c.Mode == service.DevMode || c.Mode == service.TestMode {
			reflection.Register(grpcServer)
		}
	})
	s.AddOptions(grpc.ChainUnaryInterceptor(grpcx.ServerFinalizeInterceptor))
	s.AddUnaryInterceptors(grpcx.LoggerInterceptor)
	s.AddOptions(grpc.ChainStreamInterceptor(grpcx.ServerStreamFinalizeInterceptor))
	s.AddStreamInterceptors(grpcx.StreamLoggerInterceptor)
	defer s.Stop()

	logx.AddGlobalFields(logx.Field("app", c.Name))

	fmt.Printf("Starting rpc server at %s...\n", c.ListenOn)
	s.Start()
}
