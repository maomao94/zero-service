package config

import (
	"fmt"
	"time"
	"zero-service/common/gormx"
	"zero-service/common/iec104/client"
	"zero-service/common/mqttx"

	"github.com/zeromicro/go-zero/zrpc"
	"zero-service/common/nacosx"
)

// ValidateLinkKeys 校验 IecServerConfig 内 link_key 必填且唯一。
// link_key 是链路身份锚点，重复会导致 link_id 碰撞、不同链路落到同一子表、数据互相覆盖。
func (c Config) ValidateLinkKeys() error {
	seen := make(map[string]struct{}, len(c.IecServerConfig))
	for i, server := range c.IecServerConfig {
		key := server.LinkKey
		if key == "" {
			return fmt.Errorf("IecServerConfig[%d] linkKey is required", i)
		}
		if _, ok := seen[key]; ok {
			return fmt.Errorf("duplicate linkKey %q in IecServerConfig (index %d)", key, i)
		}
		seen[key] = struct{}{}
	}
	return nil
}

// ValidateIecServerConfigs 在启动期强校验全部从站配置，包含 station、host、port、linkKey 与 timeZone。
// station 会参与 MQTT topic 渲染，非法值必须在配置加载阶段直接拒绝，不能仅在运行期跳过 topic。
func (c Config) ValidateIecServerConfigs() error {
	if err := c.ValidateLinkKeys(); err != nil {
		return err
	}
	for i, server := range c.IecServerConfig {
		if err := server.ClientConfig.Validate(); err != nil {
			return fmt.Errorf("IecServerConfig[%d] invalid: %w", i, err)
		}
	}
	return nil
}

type IecServerConfig struct {
	client.ClientConfig
	IcCoaList       []uint16 `json:",optional"`
	CcCoaList       []uint16 `json:",optional"`
	TaskConcurrency int      `json:",default=32"`
}

type Config struct {
	zrpc.RpcServerConf
	// 模式字段，支持 cluster / standalone
	DeployMode              string `json:",default=standalone,options=standalone|cluster"` // 可选值：standalone 或 cluster
	IecServerConfig         []IecServerConfig
	InterrogationCmdCron    string `json:",optional"`
	CounterInterrogationCmd string `json:",optional"`

	NacosConfig nacosx.ServiceConfig `json:",optional"`

	KafkaConfig struct {
		Brokers []string `json:",optional"`
		Topic   string   `json:",optional,default=asdu"`
		IsPush  bool     `json:",optional,default=false"`
	} `json:",optional"`

	MqttConfig struct {
		mqttx.MqttConfig
		Topic  []string `json:",optional"`
		IsPush bool     `json:",optional,default=false"`
	} `json:",optional"`

	StreamEventConf zrpc.RpcClientConf

	// DB 关系库连接配置，必填；点位映射、设备与业务类型维护都依赖关系库。
	DB gormx.Config
	// AutoCreatePoint 是否允许首次收到监视方向 ASDU 时自动创建点位映射；
	// 默认 true，自动创建后 enable_push=1，可直接推送，后续可人工关闭推送。
	AutoCreatePoint bool `json:",default=true"`
	// PushAsduChunkBytes 是 gRPC ReceiveChunkAsdu 的单批字节上限；未配置时默认 1048576 字节（1MB），约 1700~2500 条 ASDU。
	PushAsduChunkBytes int `json:",default=1048576"` // 1MB（1048576 字节）
	// PushAsduFlushInterval 是 gRPC 最大攒批延迟；未配置时默认 200ms。
	PushAsduFlushInterval time.Duration `json:",default=200ms"`
	// MqttAsduChunkBytes 是 MQTT 单批字节上限；未配置时默认 32768 字节（32KB / 0.03125MB），约 55~80 条 ASDU。
	// MQTT 没有批量发布能力，该值只控制单批 sender 的处理时长与阻塞粒度。
	MqttAsduChunkBytes int `json:",default=32768"` // 32KB（0.03125MB）
	// MqttAsduFlushInterval 是 MQTT 最大攒批延迟；未配置时默认 100ms。
	MqttAsduFlushInterval time.Duration `json:",default=100ms"`
	// MqttPublishConcurrency 是 MQTT 发布并发度：按 (topic, pointId) 哈希分片并行发布，
	// 同一 topic 下同一点位仍串行保序；不同点位、不同 topic 可并发。
	// 未配置或非正数时默认 8；配置为 1 表示单协程串行发布。
	MqttPublishConcurrency int           `json:",default=8"`
	GracePeriod            time.Duration `json:",default=10s"`
}
