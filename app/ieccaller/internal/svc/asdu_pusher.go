package svc

import (
	"context"
	"sync/atomic"
	"time"

	"zero-service/common/executorx"
	"zero-service/common/mqttx"
	"zero-service/common/tool"
	"zero-service/facade/streamevent/msgbody"
	"zero-service/facade/streamevent/streamevent"

	"github.com/zeromicro/go-zero/core/executors"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/threading"
	"github.com/zeromicro/go-zero/core/timex"
)

// asduPushMessage 是 MQTT / gRPC 推送队列的统一消息单元。
// gRPC 只使用 payload，MQTT 额外携带接收侧生成好的 topic 列表与点位标识。
type asduPushMessage struct {
	payload []byte
	topics  []string
	// pointId 为 MQTT 分片键的一部分：同一 topic 下同一点位串行发布保序，
	// 不同点位之间可以并行。gRPC 通道不使用。
	pointId string
}

// defaultMqttPublishConcurrency 是 MQTT 发布分片的默认并发度。
const defaultMqttPublishConcurrency = 8

// asduGrpcPushTimeout 是 gRPC ReceiveChunkAsdu 单批推送超时。
const asduGrpcPushTimeout = 10 * time.Second

// mqttPublishTask 是一次单 topic 发布任务。
type mqttPublishTask struct {
	topic   string
	pointId string
	payload []byte
}

// publishShard 用 FNV-1a 计算发布任务所属分片，分片键为 topic + 0x00 + pointId。
// 同一个 (topic, pointId) 恒定落同一分片，分片内串行发布即可保证该点位在该 topic 下的顺序；
// 不同点位、不同 topic 会散落到不同分片并行发布。
func publishShard(topic, pointId string, shards int) int {
	const (
		offset32 = 2166136261
		prime32  = 16777619
	)
	h := uint32(offset32)
	for i := 0; i < len(topic); i++ {
		h = (h ^ uint32(topic[i])) * prime32
	}
	// 0x00 分隔符，避免 topic 与 pointId 拼接产生歧义。
	h *= prime32
	for i := 0; i < len(pointId); i++ {
		h = (h ^ uint32(pointId[i])) * prime32
	}
	return int(h % uint32(shards))
}

// NewMqttAsduPusher 创建 MQTT 专用推送队列。client 必须非 nil，调用方负责生命周期。
//
// 发布模型：同一条 ASDU 会按 topics 顺序展开为多个发布任务；任务按 (topic, pointId)
// 哈希分片，同一个 (topic, pointId) 恒定落在同一分片内串行发布（保证该点位在该 topic
// 下的顺序），不同点位、不同 topic 之间并行，因此 QoS1 的 PUBACK 等待可以重叠，
// 吞吐随点位基数与并发度提升。
// 分片数由 publishConcurrency 控制，非正数时回落到默认值；1 表示单协程串行发布。
func NewMqttAsduPusher(client mqttx.Client, timeout time.Duration, chunkBytes int, flushInterval time.Duration, publishConcurrency int) *executorx.ChunkPusher[asduPushMessage] {
	if publishConcurrency < 1 {
		publishConcurrency = defaultMqttPublishConcurrency
	}

	logger := logx.WithContext(context.Background()).WithFields(logx.Field("channel", "mqtt"))
	publish := func(task mqttPublishTask) error {
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		return client.Publish(ctx, task.topic, task.payload)
	}

	return executorx.NewChunkPusher(
		func(msgs []asduPushMessage) {
			tasks := make([]mqttPublishTask, 0, len(msgs))
			for _, msg := range msgs {
				for _, topic := range msg.topics {
					tasks = append(tasks, mqttPublishTask{topic: topic, pointId: msg.pointId, payload: msg.payload})
				}
			}
			if len(tasks) == 0 {
				return
			}

			// 任务在 slice 中的顺序即 (消息入队顺序, topic 顺序)，分片只改变并行度，不改变
			// 单个分片内的相对顺序；同一个 (topic, pointId) 又固定落同一分片，因此该点位
			// 在该 topic 下的顺序不变。
			shards := publishConcurrency
			if shards > len(tasks) {
				shards = len(tasks)
			}
			queues := make([][]mqttPublishTask, shards)
			for _, task := range tasks {
				idx := publishShard(task.topic, task.pointId, shards)
				queues[idx] = append(queues[idx], task)
			}

			var publishCount, failedCount int64
			group := threading.NewRoutineGroup()
			for _, queue := range queues {
				queue := queue
				if len(queue) == 0 {
					continue
				}
				group.RunSafe(func() {
					for _, task := range queue {
						atomic.AddInt64(&publishCount, 1)
						if err := publish(task); err != nil {
							atomic.AddInt64(&failedCount, 1)
							logger.WithFields(logx.Field("topic", task.topic)).Errorf("ASDU MQTT push failed | MQTT 推送失败, error: %v", err)
						}
					}
				})
			}
			group.Wait()

			// 批量推送成功属于高频正常事件，只保留 Debug；失败已在上方按 Error 记录。
			logger.WithFields(
				logx.Field("asduCount", len(msgs)),
				logx.Field("publishCount", atomic.LoadInt64(&publishCount)),
				logx.Field("failedCount", atomic.LoadInt64(&failedCount)),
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

			ctx, cancel := context.WithTimeout(context.Background(), asduGrpcPushTimeout)
			defer cancel()
			startTime := timex.Now()
			_, err := client.ReceiveChunkAsdu(ctx, &streamevent.ReceiveChunkAsduReq{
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
