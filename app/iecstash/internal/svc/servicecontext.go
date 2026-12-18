package svc

import (
	"context"
	"errors"
	"math"
	"time"
	"zero-service/app/iecstash/internal/config"
	"zero-service/common/executorx"
	"zero-service/common/grpcx"
	"zero-service/common/iec104/rawpoint"
	"zero-service/common/iec104/util"
	"zero-service/common/tool"
	"zero-service/common/tsdbx"
	"zero-service/facade/streamevent/msgbody"
	"zero-service/facade/streamevent/streamevent"

	"github.com/tidwall/gjson"
	"github.com/zeromicro/go-zero/core/executors"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"github.com/zeromicro/go-zero/core/timex"
	"github.com/zeromicro/go-zero/zrpc"
	"google.golang.org/grpc"
)

// ServiceContext 持有已启用的 ASDU 落点队列。
//
// 每个落点一个独立的 ChunkPusher：独立攒批、独立串行 sender，
// Consume 收到消息后按固定顺序写入全部队列，从而保证两个落点看到的
// 消息顺序一致，同一点位在任一落点内都不乱序。
type ServiceContext struct {
	Config  config.Config
	pushers []*ASDUPusher
	closers []func() error
}

func NewServiceContext(c config.Config) *ServiceContext {
	if c.DisableStmtLog {
		sqlx.DisableStmtLog()
	}

	svcCtx := &ServiceContext{Config: c}

	if c.Sink.Grpc.Enable {
		client := newStreamEventClient(c.Sink.Grpc.StreamEventConf)
		svcCtx.pushers = append(svcCtx.pushers, newASDUPusher(newGrpcPusher(
			client,
			c.Sink.Grpc.ChunkBytes,
			c.Sink.Grpc.FlushInterval,
		), c.Sink.Grpc.SkipUnassigned))
	}

	if c.Sink.Tsdb.Enable {
		writer, err := tsdbx.New(c.Sink.Tsdb.Config, rawpoint.Schemas()...)
		logx.Must(err)
		svcCtx.pushers = append(svcCtx.pushers, newASDUPusher(newTsdbPusher(
			writer,
			c.Sink.Tsdb.ChunkBytes,
			c.Sink.Tsdb.FlushInterval,
		), c.Sink.Tsdb.SkipUnassigned))
		svcCtx.closers = append(svcCtx.closers, writer.Close)
	}

	if len(svcCtx.pushers) == 0 {
		logx.Must(errors.New("no asdu sink enabled: set Sink.Grpc.Enable or Sink.Tsdb.Enable"))
	}

	return svcCtx
}

// Pushers 返回全部落点队列，顺序即 Consume 的写入顺序。
func (s *ServiceContext) Pushers() []*ASDUPusher {
	return s.pushers
}

// ASDUPusher 单个落点的写入入口，按该落点自己的开关决定是否丢弃未配置映射的 ASDU。
// gRPC 与时序库通道各自持有实例、各自独立控制，互不影响。
type ASDUPusher struct {
	queue          asduQueue
	skipUnassigned bool
}

// asduQueue 落点队列的最小契约，便于测试时替换真实队列。
type asduQueue interface {
	Write(value string) error
	Close()
}

func newASDUPusher(queue asduQueue, skipUnassigned bool) *ASDUPusher {
	return &ASDUPusher{queue: queue, skipUnassigned: skipUnassigned}
}

// Write 入队一条 ASDU；开启 SkipUnassigned 且设备或业务类型未配置时直接丢弃，不入队。
func (p *ASDUPusher) Write(value string) error {
	if p.skipUnassigned && unassignedASDU(value) {
		return nil
	}
	return p.queue.Write(value)
}

// Close 刷写并等待本落点队列排空。
func (p *ASDUPusher) Close() {
	p.queue.Close()
}

// unassignedASDU 解析报文中的 pm，判断设备或业务类型是否未配置。
// pm 缺失、字段为空/__unassigned__/超长都视为未配置；报文非法时按未配置处理。
func unassignedASDU(raw string) bool {
	pm := gjson.Get(raw, "pm")
	return util.IsUnassigned(pm.Get("deviceId").String(), util.DeviceIDMaxBytes) ||
		util.IsUnassigned(pm.Get("businessType").String(), util.BusinessTypeMaxBytes)
}

// Close 刷写并释放全部落点资源。
func (s *ServiceContext) Close() {
	for _, pusher := range s.pushers {
		pusher.Close()
	}
	for _, closer := range s.closers {
		if err := closer(); err != nil {
			logx.Errorf("close asdu sink failed: %v", err)
		}
	}
}

func newStreamEventClient(c zrpc.RpcClientConf) streamevent.StreamEventClient {
	return streamevent.NewStreamEventClient(zrpc.MustNewClient(c,
		zrpc.WithUnaryClientInterceptor(grpcx.UnaryMetadataInterceptor),
		// 单批可达 1MB，放宽发送上限避免大报文被客户端截断。
		zrpc.WithDialOption(grpc.WithDefaultCallOptions(
			grpc.MaxCallSendMsgSize(math.MaxInt32),
		)),
	).Conn())
}

// newGrpcPusher 创建 gRPC 批量转发队列。
func newGrpcPusher(client streamevent.StreamEventClient, chunkBytes int, flushInterval time.Duration) *executorx.ChunkPusher[string] {
	logger := logx.WithContext(context.Background()).WithFields(
		logx.Field("component", "iecstash.pusher"),
		logx.Field("channel", "grpc"),
	)
	return executorx.NewChunkMessagesPusher(
		func(msgs []string) {
			tid, _ := tool.SimpleUUID()
			msgBodyList := msgbody.FromJSONBatch(msgs)
			if len(msgBodyList) == 0 {
				return
			}

			ctx := context.Background()
			startTime := timex.Now()
			_, err := client.ReceiveChunkAsdu(ctx, &streamevent.ReceiveChunkAsduReq{
				MsgBody: msgBodyList,
				TId:     tid,
			})
			duration := timex.Since(startTime)
			if err != nil {
				logger.WithFields(logx.Field("tId", tid), logx.Field("asduCount", len(msgBodyList))).
					Errorf("ReceiveChunkAsdu failed | gRPC 批量推送失败, error: %v", err)
				return
			}
			// 高吞吐场景每个批次都会成功，成功日志只保留 Debug，避免刷满 access.log。
			logger.WithFields(logx.Field("tId", tid), logx.Field("asduCount", len(msgBodyList))).
				WithDuration(duration).Debugf("ReceiveChunkAsdu succeeded | gRPC 批量推送成功")
		},
		chunkBytes,
		executors.WithFlushInterval(flushInterval),
	)
}

// newTsdbPusher 创建时序库批量直写队列。
func newTsdbPusher(writer tsdbx.Writer, chunkBytes int, flushInterval time.Duration) *executorx.ChunkPusher[string] {
	logger := logx.WithContext(context.Background()).WithFields(
		logx.Field("component", "iecstash.pusher"),
		logx.Field("channel", "tsdb"),
	)
	return executorx.NewChunkMessagesPusher(
		func(msgs []string) {
			msgBodyList := msgbody.FromJSONBatch(msgs)
			if len(msgBodyList) == 0 {
				return
			}
			points, ignored := rawpoint.FromMsgBodyBatch(msgBodyList)

			startTime := timex.Now()
			inserted, err := writer.Write(context.Background(), points)
			duration := timex.Since(startTime)
			if err != nil {
				logger.WithFields(
					logx.Field("received", len(msgBodyList)),
					logx.Field("ignored", ignored),
					logx.Field("inserted", inserted),
				).Errorf("tsdb batch insert failed | 时序库批量入库失败, error: %v", err)
				return
			}
			logger.WithFields(
				logx.Field("received", len(msgBodyList)),
				logx.Field("ignored", ignored),
				logx.Field("inserted", inserted),
			).WithDuration(duration).Debugf("tsdb batch insert succeeded | 时序库批量入库成功")
		},
		chunkBytes,
		executors.WithFlushInterval(flushInterval),
	)
}
