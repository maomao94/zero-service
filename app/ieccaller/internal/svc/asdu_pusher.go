package svc

import (
	"context"
	"time"

	"zero-service/common/executorx"
	"zero-service/common/mqttx"
	"zero-service/common/tool"
	"zero-service/facade/streamevent/msgbody"
	"zero-service/facade/streamevent/streamevent"

	"github.com/zeromicro/go-zero/core/executors"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/timex"
)

// asduPushMessage 是 MQTT / gRPC 推送队列的统一消息单元。
// gRPC 只使用 payload，MQTT 额外携带接收侧生成好的 topic 列表。
type asduPushMessage struct {
	payload []byte
	topics  []string
}

// NewMqttAsduPusher 创建 MQTT 专用推送队列。client 必须非 nil，调用方负责生命周期。
//
// 注意发布模型：sender 在单个后台协程内串行执行，chunk 内按入队顺序处理，同一条 ASDU
// 会按 topics 顺序逐个 Publish（QoS1 时等待 PUBACK），所以单批耗时约等于
// ASDU 条数 × topic 数 × PUBACK 往返。模板数量是 MQTT 吞吐的第一影响因素；
// 如需提升吞吐，优先精简 Topic 列表，或按 topic 分片并行（同一 topic 内仍需串行保序）。
func NewMqttAsduPusher(client mqttx.Client, timeout time.Duration, chunkBytes int, flushInterval time.Duration) *executorx.ChunkPusher[asduPushMessage] {
	logger := logx.WithContext(context.Background()).WithFields(logx.Field("channel", "mqtt"))
	return executorx.NewChunkPusher(
		func(msgs []asduPushMessage) {
			publishCount, failedCount := 0, 0
			for _, msg := range msgs {
				for _, topic := range msg.topics {
					ctx, cancel := context.WithTimeout(context.Background(), timeout)
					err := client.Publish(ctx, topic, msg.payload)
					cancel()
					publishCount++
					if err != nil {
						failedCount++
						logger.WithFields(logx.Field("topic", topic)).Errorf("ASDU MQTT push failed | MQTT 推送失败, error: %v", err)
					}
				}
			}
			// 批量推送成功属于高频正常事件，只保留 Debug；失败已在上方按 Error 记录。
			logger.WithFields(
				logx.Field("asduCount", len(msgs)),
				logx.Field("publishCount", publishCount),
				logx.Field("failedCount", failedCount),
			).Debugf("ASDU MQTT batch push completed | MQTT 批量推送完成")
		},
		func(msg asduPushMessage) int { return len(msg.payload) },
		chunkBytes,
		executors.WithFlushInterval(flushInterval),
	)
}

// NewChunkAsduPusher 创建 gRPC 批量推送队列。
func NewChunkAsduPusher(client streamevent.StreamEventClient, chunkBytes int, flushInterval time.Duration) *executorx.ChunkPusher[asduPushMessage] {
	logger := logx.WithContext(context.Background()).WithFields(logx.Field("channel", "grpc"))
	return executorx.NewChunkPusher(
		func(msgs []asduPushMessage) {
			tid, _ := tool.SimpleUUID()
			payloads := make([]string, 0, len(msgs))
			for _, msg := range msgs {
				payloads = append(payloads, string(msg.payload))
			}
			msgBodyList := msgbody.FromJSONBatch(payloads)
			if len(msgBodyList) == 0 {
				return
			}

			ctx := context.Background()
			startTime := timex.Now()
			_, err := client.PushChunkAsdu(ctx, &streamevent.PushChunkAsduReq{
				MsgBody: msgBodyList,
				TId:     tid,
			})
			duration := timex.Since(startTime)
			if err != nil {
				logger.WithFields(
					logx.Field("tId", tid),
					logx.Field("asduCount", len(msgBodyList)),
				).Errorf("ASDU gRPC batch push failed | gRPC 批量推送失败, error: %v", err)
				return
			}
			// 批量推送成功属于高频正常事件，只保留 Debug；失败已在上方按 Error 记录。
			logger.WithFields(
				logx.Field("tId", tid),
				logx.Field("asduCount", len(msgBodyList)),
			).WithDuration(duration).Debugf("ASDU gRPC batch push succeeded | gRPC 批量推送成功")
		},
		func(msg asduPushMessage) int { return len(msg.payload) },
		chunkBytes,
		executors.WithFlushInterval(flushInterval),
	)
}
