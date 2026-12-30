package main

import (
	"flag"
	"fmt"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/config"
	"zero-service/app/iecscope/internal/server"
	"zero-service/app/iecscope/internal/svc"
	_ "zero-service/common/carbonx"
	"zero-service/common/grpcx"
	_ "zero-service/common/nacosx"
	"zero-service/common/tool"

	"github.com/zeromicro/go-zero/core/conf"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/proc"
	"github.com/zeromicro/go-zero/core/service"
	"github.com/zeromicro/go-zero/zrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

var configFile = flag.String("f", "etc/iecscope.yaml", "the config file")

// GOOS=linux GOARCH=arm64 go build -x -v -ldflags="-s -w" -o app/iecscope iecscope.go
func main() {
	flag.Parse()

	var c config.Config
	conf.MustLoad(*configFile, &c)
	proc.SetTimeToForceQuit(c.GracePeriod)

	tool.PrintGoVersion()

	ctx := svc.NewServiceContext(c)
	defer ctx.Close()

	s := zrpc.MustNewServer(c.RpcServerConf, func(grpcServer *grpc.Server) {
		iecscope.RegisterIecScopeServer(grpcServer, server.NewIecScopeServer(ctx))

		if c.Mode == service.DevMode || c.Mode == service.TestMode {
			reflection.Register(grpcServer)
		}
	})
	// register service to nacos
	c.NacosConfig.MustRegisterGRPC(c.Name, c.ListenOn)
	s.AddOptions(grpc.ChainUnaryInterceptor(grpcx.ServerFinalizeInterceptor))
	s.AddOptions(grpcx.MaxMessageServerOptions()...)
	s.AddUnaryInterceptors(grpcx.LoggerInterceptor)
	s.AddOptions(grpc.ChainStreamInterceptor(grpcx.ServerStreamFinalizeInterceptor))
	s.AddStreamInterceptors(grpcx.StreamLoggerInterceptor)
	logx.AddGlobalFields(logx.Field("app", c.Name))

	defer s.Stop()
	fmt.Printf("Starting rpc server at %s...\n", c.ListenOn)
	s.Start()
}
