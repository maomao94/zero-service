package svc

import (
	"context"
	"time"

	"zero-service/common/executorx"
	"zero-service/common/mqttx"

	"github.com/zeromicro/go-zero/core/executors"
	"github.com/zeromicro/go-zero/core/logx"
)

type mqttAsduMsg struct {
	topics  []string
	payload []byte
}

// MqttAsduPusher 把 ASDU 的 MQTT 发布从接收路径解耦到独立的有界批处理队列。
// 顺序由 ChunkPusher 的单 sender 保证；发布失败只记录日志，不重新入队，避免乱序。
type MqttAsduPusher struct {
	pusher *executorx.ChunkPusher[mqttAsduMsg]
}

// NewMqttAsduPusher 创建 MQTT 专用推送队列。client 必须非 nil，调用方负责生命周期。
func NewMqttAsduPusher(client mqttx.Client, timeout time.Duration, chunkBytes int, flushInterval time.Duration) *MqttAsduPusher {
	p := &MqttAsduPusher{}
	p.pusher = executorx.NewChunkPusher(
		func(msgs []mqttAsduMsg) {
			for _, msg := range msgs {
				for _, topic := range msg.topics {
					ctx, cancel := context.WithTimeout(context.Background(), timeout)
					err := client.Publish(ctx, topic, msg.payload)
					cancel()
					if err != nil {
						logx.Errorf("failed to push asdu to mqtt topic: %s, err: %v", topic, err)
					}
				}
			}
		},
		func(msg mqttAsduMsg) int { return len(msg.payload) },
		chunkBytes,
		executors.WithFlushInterval(flushInterval),
	)
	return p
}

// Write 入队一条 ASDU 的 MQTT 发布任务。
func (p *MqttAsduPusher) Write(topics []string, payload []byte) error {
	return p.pusher.Write(mqttAsduMsg{topics: topics, payload: payload})
}

// Close 刷写并等待队列排空，必须在关闭 MQTT 客户端之前调用。
func (p *MqttAsduPusher) Close() {
	p.pusher.Close()
}
