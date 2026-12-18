package kafka

import (
	"context"
	"zero-service/app/iecstash/internal/svc"
	"zero-service/common/iec104/rawpoint"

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

// Consume 按固定顺序把同一条 ASDU 写入全部已启用的落点队列。
//
// 每个落点各自攒批、各自串行 sender；这里的顺序写入保证两个落点看到
// 的消息序列一致。单条报文不逐条打日志，推送结果由各 sender 统一记录。
// 各落点的 SkipUnassigned 由其自身队列在写入前判断，互不影响。
func (l Asdu) Consume(ctx context.Context, key, value string) error {
	logger := l.logger.WithContext(ctx)
	if err := rawpoint.ValidateRawASDU(value); err != nil {
		logger.WithFields(logx.Field("key", key)).
			Errorf("invalid asdu dropped | 非法 ASDU 已丢弃, reason: %v", err)
		return nil
	}
	for _, pusher := range l.svcCtx.Pushers() {
		if err := pusher.Write(value); err != nil {
			logger.WithFields(logx.Field("key", key)).
				Errorf("write asdu to pusher failed | ASDU 写入批量推送队列失败, error: %v", err)
		}
	}
	return nil
}
