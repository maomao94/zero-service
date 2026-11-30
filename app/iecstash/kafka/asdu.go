package kafka

import (
	"context"
	"zero-service/app/iecstash/internal/svc"

	"github.com/zeromicro/go-zero/core/logx"
)

type Asdu struct {
	svcCtx *svc.ServiceContext
	logger logx.Logger
}

func NewAsdu(svcCtx *svc.ServiceContext) *Asdu {
	return &Asdu{
		svcCtx: svcCtx,
		logger: logx.WithContext(context.Background()).WithFields(
			logx.Field("component", "iecstash.kafka"),
			logx.Field("channel", "kafka"),
		),
	}
}

func (l Asdu) Consume(ctx context.Context, key, value string) error {
	logger := l.logger.WithContext(ctx)
	// 单条报文不做逐条日志；推送结果由 svc 层统一记录，成功 Debug、失败 Error。
	if err := l.svcCtx.ChunkAsduPusher.Write(value); err != nil {
		logger.WithFields(logx.Field("key", key)).Errorf("write asdu to batch pusher failed | ASDU 写入批量推送队列失败, error: %v", err)
	}
	return nil
}
