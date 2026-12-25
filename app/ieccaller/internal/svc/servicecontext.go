package svc

import (
	"context"
	"fmt"
	"math"
	"sync"
	"time"
	"zero-service/app/ieccaller/internal/config"
	iecmqtt "zero-service/app/ieccaller/mqtt"
	"zero-service/common/carbonx"
	"zero-service/common/executorx"
	"zero-service/common/gormx"
	"zero-service/common/grpcx"
	"zero-service/common/iec104"
	"zero-service/common/iec104/asdutype"
	"zero-service/common/iec104/client"
	"zero-service/common/iec104/types"
	"zero-service/common/iec104/util"
	"zero-service/common/kqx"
	"zero-service/common/mqttx"
	"zero-service/common/mqttx/broadcast"
	"zero-service/common/tool"
	"zero-service/facade/streamevent/streamevent"
	"zero-service/model"

	"github.com/zeromicro/go-queue/kq"
	"github.com/zeromicro/go-zero/core/jsonx"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/mr"
	"github.com/zeromicro/go-zero/core/service"
	"github.com/zeromicro/go-zero/zrpc"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

// errKindIEC* IEC104 业务错误类别（wire 值）。
// 业务错误类别由 app 注册（不在 mqttx/broadcast SDK 内置），此处保持迁移前 wire 语义不变。
const (
	// errKindIECRejected 从站否定确认。
	errKindIECRejected = "iec_rejected"
	// errKindIECNotConnected 客户端未连接（链路未建立或已断开）。
	errKindIECNotConnected = "iec_not_connected"
	// errKindIECNotStarted 链路已连接但数据传输未激活（未收到 START_DT 确认）。
	errKindIECNotStarted = "iec_not_started"
)

// registerBroadcastErrorKinds 注册 IEC104 业务错误类别：输出侧把错误归一为 kind，
// 输入侧按 kind 还原为同一个领域错误，保证跨节点 errors.Is 判定仍然成立。
func registerBroadcastErrorKinds() {
	broadcast.RegisterErrorKind(&client.CommandRejectedError{}, errKindIECRejected, func(msg string) error {
		return &client.CommandRejectedError{
			Cot:        extractCotFromError(msg),
			IsNegative: true,
			Status:     client.AckRejected,
		}
	})
	// 链路状态错误的原因文案由 DescribeSendError 统一生成，还原为哨兵即可，无需重复携带文本。
	broadcast.RegisterErrorKind(client.NotConnected, errKindIECNotConnected, func(string) error {
		return client.NotConnected
	})
	broadcast.RegisterErrorKind(client.NotStarted, errKindIECNotStarted, func(string) error {
		return client.NotStarted
	})
}

type ServiceContext struct {
	Config              config.Config
	ClientManager       *client.ClientManager
	KafkaASDUPusher     *kq.Pusher
	MqttClient          mqttx.Client
	MqttAsduPusher      *executorx.ChunkPusher[asduPushMessage]
	StreamEventCli      streamevent.StreamEventClient
	ChunkAsduPusher     *executorx.ChunkPusher[asduPushMessage]
	Broadcaster         broadcast.Broadcaster
	broadcastPrefix     string
	broadcastInstanceId string

	// mqttTopicTemplates 是启动期预编译好的 MQTT topic 模板，避免每条 ASDU 重复 Parse。
	// 配置没有热加载，模板在 NewServiceContext 里编译一次后只读使用。
	mqttTopicTemplates []util.TopicTemplate

	DB                      *gormx.DB
	DevicePointMappingStore *model.DevicePointMappingStore
	IecLinkStore            *model.IecLinkStore
	IecDeviceStore          *model.IecDeviceStore
	BusinessTypeStore       *model.BusinessTypeStore
}

func NewServiceContext(c config.Config) *ServiceContext {
	logx.Must(logx.SetUp(c.Log))
	svcCtx := &ServiceContext{
		Config:        c,
		ClientManager: client.NewClientManager(),
	}
	svcCtx.compileMqttTopicTemplates()
	db := gormx.MustOpenWithConf(c.DB)
	if c.Mode == service.DevMode || c.Mode == service.TestMode {
		db.MustAutoMigrate(&model.IecDevice{}, &model.IecDevicePointMapping{}, &model.IecBusinessType{}, &model.IecLink{})
	}
	svcCtx.DB = db
	svcCtx.DevicePointMappingStore = model.NewDevicePointMappingStore(db)
	svcCtx.IecLinkStore = model.NewIecLinkStore(db)
	svcCtx.IecDeviceStore = model.NewIecDeviceStore(db)
	svcCtx.BusinessTypeStore = model.NewBusinessTypeStore(db)
	for _, serverCfg := range c.IecServerConfig {
		linkID := util.LinkIDFromKey(serverCfg.LinkKey)
		if _, err := svcCtx.IecLinkStore.UpsertFromClient(context.Background(), model.IecLinkSeed{
			Station: serverCfg.Station,
			LinkKey: serverCfg.LinkKey,
			LinkId:  linkID,
			Host:    serverCfg.Host,
			Port:    serverCfg.Port,
		}); err != nil {
			logx.Must(fmt.Errorf("sync configured iec_link failed, station=%s linkKey=%s: %w", serverCfg.Station, serverCfg.LinkKey, err))
		}
	}
	if svcCtx.IsBroadcast() && len(c.MqttConfig.Broker) == 0 {
		logx.Must(fmt.Errorf("broadcast is enabled, but mqtt config is empty"))
	}
	uid, uidErr := tool.SimpleUUID()
	if uidErr != nil {
		logx.Must(fmt.Errorf("generate instance id failed: %w", uidErr))
	}
	svcCtx.broadcastInstanceId = "iec-caller-" + uid
	if len(c.KafkaConfig.Brokers) > 0 {
		// 按消息 key（host_coa_ioaHex）哈希分区，保证同一点位的数据落同一分区、按采集顺序投递。
		svcCtx.KafkaASDUPusher = kqx.NewPusher(c.KafkaConfig.Brokers, c.KafkaConfig.Topic, kqx.WithKeyHash())
	}
	if svcCtx.IsBroadcast() {
		svcCtx.broadcastPrefix = broadcast.Prefix("iec")
		cfg := c.MqttConfig.MqttConfig
		cfg.ClientID = svcCtx.broadcastInstanceId
		cfg.Qos = 1
		svcCtx.MqttClient = mqttx.MustNewClient(cfg)
		svcCtx.Broadcaster = broadcast.NewBroadcaster(svcCtx.MqttClient, svcCtx.broadcastInstanceId,
			broadcast.WithPrefix(svcCtx.broadcastPrefix))
		// 注册 ieccaller 业务错误类别：IEC104 从站命令拒绝、链路未连接、数据传输未激活（输出/输入双向映射）
		registerBroadcastErrorKinds()
		// 闭环：注册业务 executor（minimal 依赖不注入 ServiceContext）并挂载广播消费
		// （防回环 + method→executor 路由 + ack 回发由 broadcast SDK 骨架负责）
		iecmqtt.NewBroadcast(svcCtx.ClientManager, svcCtx.DevicePointMappingStore).RegisterExecutors(svcCtx.Broadcaster)
		if err := svcCtx.Broadcaster.AddBroadcastHandler(); err != nil {
			logx.Must(err)
		}
	} else if len(c.MqttConfig.Broker) > 0 {
		cfg := c.MqttConfig.MqttConfig
		cfg.ClientID = svcCtx.broadcastInstanceId
		svcCtx.MqttClient = mqttx.MustNewClient(cfg)
	}
	if svcCtx.MqttClient != nil && c.MqttConfig.IsPush && len(c.MqttConfig.Topic) > 0 {
		svcCtx.MqttAsduPusher = NewMqttAsduPusher(
			svcCtx.MqttClient,
			svcCtx.mqttPublishTimeout(),
			c.MqttAsduChunkBytes,
			c.MqttAsduFlushInterval,
			c.MqttPublishConcurrency,
		)
	}
	if len(c.StreamEventConf.Endpoints) > 0 || len(c.StreamEventConf.Target) > 0 {
		streamEventCli := streamevent.NewStreamEventClient(zrpc.MustNewClient(c.StreamEventConf,
			zrpc.WithUnaryClientInterceptor(grpcx.UnaryMetadataInterceptor),
			// 添加最大消息配置
			zrpc.WithDialOption(grpc.WithDefaultCallOptions(
				grpc.MaxCallSendMsgSize(math.MaxInt32), // 发送最大2GB
				//grpc.MaxCallSendMsgSize(50 * 1024 * 1024),   // 发送最大50MB
				//grpc.MaxCallRecvMsgSize(100 * 1024 * 1024),  // 接收最大100MB
			)),
		).Conn())
		svcCtx.StreamEventCli = streamEventCli

		svcCtx.ChunkAsduPusher = NewChunkAsduPusher(streamEventCli, c.PushAsduChunkBytes, c.PushAsduFlushInterval)
	}
	return svcCtx
}

// pointIdentityMismatchLogInterval 同一杆位身份不一致错误日志的最小打印间隔，避免 ASDU 高频刷屏。
const pointIdentityMismatchLogInterval = 30 * time.Second

var (
	pointIdentityMismatchLogMu sync.Mutex
	pointIdentityMismatchLogAt = make(map[string]time.Time)
)

func shouldLogPointIdentityMismatch(pointID string) bool {
	if pointID == "" {
		pointID = "__empty__"
	}
	now := time.Now()
	pointIdentityMismatchLogMu.Lock()
	defer pointIdentityMismatchLogMu.Unlock()
	if last, ok := pointIdentityMismatchLogAt[pointID]; ok && now.Sub(last) < pointIdentityMismatchLogInterval {
		return false
	}
	if len(pointIdentityMismatchLogAt) > 10000 {
		pointIdentityMismatchLogAt = make(map[string]time.Time)
	}
	pointIdentityMismatchLogAt[pointID] = now
	return true
}

func (svc ServiceContext) PushASDU(ctx context.Context, data *types.MsgBody, ioa uint) error {
	// link_id 由 link_key 派生，不再用 host/port 计算，避免采集地址变更导致点位标识漂移。
	if data.LinkId == "" && data.LinkKey != "" {
		data.LinkId = util.LinkIDFromKey(data.LinkKey)
	}
	if data.PointId == "" {
		data.PointId = util.PointID(data.LinkId, uint32(data.Coa), int64(ioa))
	}
	key, _ := data.GetKey()
	data.Time = carbonx.NowDateTimeMicro()

	// 推送前校验当前 ASDU 点位类型合法：必须是监视方向且与 asduTypeId 推导值一致。
	if !asdutype.IsMonitoringType(data.AsduTypeId, data.PointType) {
		logx.WithContext(ctx).Errorf("invalid point type, skip push | 点位类型非法，跳过推送, pointId: %s, station: %s, pointType: %d, asduTypeId: %d, msgId: %s",
			data.PointId, data.Station, data.PointType, data.AsduTypeId, data.MsgId)
		return nil
	}

	query, exist, err := svc.DevicePointMappingStore.FindCacheOneByPointID(ctx, data.PointId)
	if err != nil {
		return fmt.Errorf("point mapping cache lookup failed: %w", err)
	}
	if !exist {
		// 首次遇到该点位：未开启自动建点时跳过；开启时补建 enable_push=1 的映射并直接推送。
		if !svc.Config.AutoCreatePoint {
			if shouldLogPointIdentityMismatch(data.PointId) {
				logx.WithContext(ctx).Errorf("auto create point disabled, skip push | 自动建点已关闭，跳过推送, pointId: %s, station: %s, coa: %d, ioa: %d, msgId: %s",
					data.PointId, data.Station, data.Coa, ioa, data.MsgId)
			}
			return nil
		}
		query, err = svc.DevicePointMappingStore.CreatePm(ctx, model.PointMappingSeed{
			Station:   data.Station,
			LinkKey:   data.LinkKey,
			LinkId:    data.LinkId,
			Coa:       int(data.Coa),
			Ioa:       int(ioa),
			PointId:   data.PointId,
			PointType: data.PointType,
		})
		if err != nil {
			return fmt.Errorf("point mapping ensure failed: %w", err)
		}
		svc.DevicePointMappingStore.CachePointMapping(query)
	}
	if query != nil {
		// 点位映射的站点/链路身份必须与当前采集链路一致，不一致时跳过推送并限流打印 error。
		if query.Station != data.Station || query.LinkKey != data.LinkKey || query.LinkId != data.LinkId {
			if shouldLogPointIdentityMismatch(data.PointId) {
				logx.WithContext(ctx).Errorf("point mapping identity mismatch, skip push | 点位映射站点/链路与当前链路不一致，跳过推送, pointId: %s, station: %s, storedStation: %s, linkKey: %s, storedLinkKey: %s, linkId: %s, storedLinkId: %s, msgId: %s",
					data.PointId, data.Station, query.Station, data.LinkKey, query.LinkKey, data.LinkId, query.LinkId, data.MsgId)
			}
			return nil
		}
		if query.EnablePush != 1 {
			logx.WithContext(ctx).Debugf("push disabled for point, skip | 点位已关闭推送，跳过, pointId: %s, station: %s, coa: %d, ioa: %d, msgId: %s", data.PointId, data.Station, data.Coa, ioa, data.MsgId)
			return nil
		}
		// 推送前校验点位类型，缺失或不一致时跳过推送并打印 error 日志。
		if query.PointType == 0 {
			logx.WithContext(ctx).Errorf("point type missing, skip push | 点位类型未配置，跳过推送, pointId: %s, station: %s, pointType: %d, asduTypeId: %d, msgId: %s",
				data.PointId, data.Station, data.PointType, data.AsduTypeId, data.MsgId)
			return nil
		}
		if query.PointType != data.PointType {
			logx.WithContext(ctx).Errorf("point type mismatch, skip push | 点位类型与映射记录不一致，跳过推送, pointId: %s, station: %s, storedPointType: %d, pointType: %d, asduTypeId: %d, msgId: %s",
				data.PointId, data.Station, query.PointType, data.PointType, data.AsduTypeId, data.MsgId)
			return nil
		}
		// 未配置设备：直接推送，Pm 里设备信息为空。
		// 已配置设备但设备表查不到：视为配置错误，跳过推送并打印 error。
		if query.HasDeviceConfigured() && query.Device == nil {
			logx.WithContext(ctx).Errorf("device not found for configured point, skip push | 点位已配置设备但设备不存在，跳过推送, pointId: %s, station: %s, deviceId: %s, msgId: %s", data.PointId, query.Station, query.DeviceId, data.MsgId)
			return nil
		}
		data.Pm = query.ToPointMapping()
	}
	data.TraceId = iec104.TraceIdFromContext(ctx)
	byteData, err := jsonx.Marshal(data)
	if err != nil {
		return fmt.Errorf("json marshal error: %w", err)
	}

	mr.FinishVoid(
		// Kafka 推送
		func() {
			if !svc.Config.KafkaConfig.IsPush {
				return
			}
			kafkaCtx := logx.WithFields(ctx, logx.Field("channel", "kafka"))
			if svc.KafkaASDUPusher == nil {
				logx.WithContext(kafkaCtx).Error("ASDU Kafka pusher is nil | Kafka 推送队列未初始化")
				return
			}
			pushKafkaCtx, cancel := context.WithTimeout(kafkaCtx, 10*time.Second)
			defer cancel()
			kafkaErr := svc.KafkaASDUPusher.PushWithKey(pushKafkaCtx, key, string(byteData))
			if kafkaErr != nil {
				logx.WithContext(pushKafkaCtx).Errorf("ASDU Kafka enqueue failed | Kafka 入队失败, error: %v", kafkaErr)
			} else {
				// 每条 ASDU 都打印会放大日志量（单站可达每秒几十万条），成功日志只保留 Debug。
				logx.WithContext(pushKafkaCtx).Debugf("ASDU Kafka enqueued | Kafka 入队成功, msgId: %s, key: %s", data.MsgId, key)
			}
		},
		// MQTT 推送：topic 在接收侧生成，发布交给独立的 MqttAsduPusher 队列，
		// 避免 broker 抖动直接阻塞 ASDU 接收链路。
		func() {
			if !svc.Config.MqttConfig.IsPush || svc.MqttAsduPusher == nil {
				return
			}
			mqttCtx := logx.WithFields(ctx, logx.Field("channel", "mqtt"))
			topicTemplates := svc.mqttTopicTemplates
			if len(topicTemplates) == 0 {
				return
			}

			topics := make([]string, 0, len(topicTemplates))
			seenTopics := make(map[string]struct{}, len(topicTemplates))
			for _, topicTemplate := range topicTemplates {
				topic, genErr := topicTemplate.Generate(data)
				if genErr != nil {
					logx.WithContext(mqttCtx).Debugf("generate MQTT topic failed | 生成 MQTT topic 失败, pattern: %s, error: %v", topicTemplate.Pattern(), genErr)
					continue
				}
				// 多个模板可能渲染出相同 topic，按首次出现顺序去重，避免重复发布同一份报文。
				if _, exists := seenTopics[topic]; exists {
					continue
				}
				seenTopics[topic] = struct{}{}
				topics = append(topics, topic)
			}
			if len(topics) == 0 {
				return
			}
			if err := svc.MqttAsduPusher.Write(asduPushMessage{payload: byteData, topics: topics, pointId: data.PointId}); err != nil {
				logx.WithContext(mqttCtx).Errorf("ASDU MQTT enqueue failed | MQTT 入队失败, error: %v", err)
			} else {
				logx.WithContext(mqttCtx).Debugf("ASDU MQTT enqueued | MQTT 入队成功, msgId: %s, topics: %v", data.MsgId, topics)
			}
		},
		func() {
			if svc.ChunkAsduPusher != nil {
				grpcCtx := logx.WithFields(ctx, logx.Field("channel", "grpc"))
				if chunkErr := svc.ChunkAsduPusher.Write(asduPushMessage{payload: byteData}); chunkErr != nil {
					logx.WithContext(grpcCtx).Errorf("ASDU gRPC enqueue failed | gRPC 入队失败, error: %v", chunkErr)
				} else {
					logx.WithContext(grpcCtx).Debugf("ASDU gRPC enqueued | gRPC 入队成功, msgId: %s", data.MsgId)
				}
			}
		},
	)
	return nil
}

// compileMqttTopicTemplates 在启动期一次性解析 MQTT topic 模板。
//
// topic 模板来自启动配置，运行期不会变化，没必要每条 ASDU 重新 Parse。
// 解析失败的模板直接丢弃并以 Error 记录：线上日志级别通常高于 Debug，如果只在
// 推送时用 Debug 记录，配置写错会表现为对应 topic 静默丢数据。
func (svc *ServiceContext) compileMqttTopicTemplates() {
	patterns := svc.Config.MqttConfig.Topic
	svc.mqttTopicTemplates = make([]util.TopicTemplate, 0, len(patterns))
	for _, pattern := range patterns {
		tmpl, err := util.CompileTopic(pattern)
		if err != nil {
			logx.Errorf("compile MQTT topic template failed, pattern is skipped | MQTT topic 模板预编译失败，已跳过, pattern: %s, error: %v", pattern, err)
			continue
		}
		svc.mqttTopicTemplates = append(svc.mqttTopicTemplates, tmpl)
	}
}

// mqttPublishTimeout 返回 MQTT 单次发布等待上限。
// mqttx 客户端初始化时会把非正数兜底为 30s，这里保持一致，避免上下文立即失效。
func (svc ServiceContext) mqttPublishTimeout() time.Duration {
	const defaultTimeout = 30 * time.Second
	if svc.Config.MqttConfig.Timeout <= 0 {
		return defaultTimeout
	}
	return time.Duration(svc.Config.MqttConfig.Timeout) * time.Millisecond
}

// PushPbBroadcast 以 fire-and-forget 方式向集群广播 protobuf 命令（不等待 ack）。
func (svc ServiceContext) PushPbBroadcast(ctx context.Context, method string, in any) error {
	if !svc.IsBroadcast() {
		return nil
	}
	if svc.Broadcaster == nil {
		return fmt.Errorf("mqtt client is nil")
	}
	pbData, err := protojson.Marshal(in.(proto.Message))
	if err != nil {
		return err
	}
	return svc.Broadcaster.Broadcast(ctx, method, pbData)
}

// PushPbBroadcastWithAck 向集群广播 protobuf 命令并等待执行节点 ack，
// 成功时将 ack.ResponseBody 反序列化到 res，失败时按 errorKind 还原为领域错误。
func (svc ServiceContext) PushPbBroadcastWithAck(ctx context.Context, method string, in any, res any) error {
	if !svc.IsBroadcast() {
		return fmt.Errorf("not in cluster mode")
	}
	if svc.Broadcaster == nil {
		return fmt.Errorf("mqtt client is nil")
	}
	pbData, err := protojson.Marshal(in.(proto.Message))
	if err != nil {
		return err
	}
	respBody, err := svc.Broadcaster.BroadcastReply(ctx, method, pbData, 0)
	if err != nil {
		return err
	}
	if err := protojson.Unmarshal(respBody, res.(proto.Message)); err != nil {
		return fmt.Errorf("unmarshal response error: %w", err)
	}
	return nil
}

func (svc ServiceContext) IsBroadcast() bool {
	return svc.Config.DeployMode == "cluster"
}

func (svc ServiceContext) BroadcastInstanceId() string {
	return svc.broadcastInstanceId
}

func (svc ServiceContext) BroadcastTopic() string {
	return broadcast.BroadcastTopic(svc.broadcastPrefix)
}

func (svc ServiceContext) BroadcastAckTopic() string {
	return broadcast.BroadcastAckTopic(svc.broadcastPrefix, svc.broadcastInstanceId)
}

// Close 关闭所有资源
func (svc ServiceContext) Close() {
	if svc.KafkaASDUPusher != nil {
		kafkaLogger := logx.WithContext(context.Background()).WithFields(logx.Field("channel", "kafka"))
		kafkaLogger.Infof("closing kafka asdu pusher")
		if err := svc.KafkaASDUPusher.Close(); err != nil {
			kafkaLogger.Errorf("close kafka asdu pusher failed, error: %v", err)
		}
	}
	if svc.MqttAsduPusher != nil {
		logx.WithContext(context.Background()).WithFields(logx.Field("channel", "mqtt")).Infof("closing mqtt asdu pusher")
		svc.MqttAsduPusher.Close()
	}
	if svc.MqttClient != nil {
		logx.WithContext(context.Background()).WithFields(logx.Field("channel", "mqtt")).Infof("closing mqtt client")
		svc.MqttClient.Close()
	}
	logx.Infof("service context closed")
}

func extractCotFromError(errMsg string) string {
	// Extract COT from error message like "command rejected: cot=UnknownTypeID isNegative=true"
	if idx := indexOf(errMsg, "cot="); idx >= 0 {
		rest := errMsg[idx+4:]
		if endIdx := indexOf(rest, " "); endIdx >= 0 {
			return rest[:endIdx]
		}
		return rest
	}
	return "Unknown"
}

func indexOf(s, substr string) int {
	for i := 0; i+len(substr) <= len(s); i++ {
		if s[i:i+len(substr)] == substr {
			return i
		}
	}
	return -1
}
