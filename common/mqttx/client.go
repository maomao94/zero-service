package mqttx

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	tool "zero-service/common/tool"
	tracex "zero-service/common/trace"

	"github.com/duke-git/lancet/v2/random"
	"github.com/duke-git/lancet/v2/slice"
	mqtt "github.com/eclipse/paho.mqtt.golang"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/proc"
	"github.com/zeromicro/go-zero/core/stat"
	"github.com/zeromicro/go-zero/core/trace"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	oteltrace "go.opentelemetry.io/otel/trace"
)

// OpenTelemetry 属性 key
const (
	attrTopicTemplate = "mqtt.topic_template"
	attrTopic         = "mqtt.topic"
	attrClientID      = "mqtt.client_id"
	attrMsgID         = "mqtt.message_id"
	attrQoS           = "mqtt.qos"
	attrAction        = "mqtt.action"
)

// Client is the interface for mqttx operations.
// Callers should depend on this interface for publish, handler registration, and lifecycle management.
// Request/reply is driven by the *ReplyRouter[T] returned by NewReplyRouter:
// register it with WithReplyRouter (before the client is created) or with
// Client.AddReplyRouter (after the client is created), then call
// router.RequestReply from the sender.
type Client interface {
	AddHandler(topicTemplate string, handler ConsumeHandler) error
	AddHandlerFunc(topicTemplate string, fn func(context.Context, []byte, string, string) error) error
	// AddReplyRouter 注册应答路由：登记分发（优先于普通 handler）并按需订阅模板。
	AddReplyRouter(topicTemplate string, router ConsumeHandler) error
	// Publish 发布消息，payload 一个字节都不改写：MQTT 3.1.1 没有 header 位，
	// 客户端不能替业务决定往消息体里加字段，需要携带链路信息时显式调用 PublishWithTrace。
	Publish(ctx context.Context, topic string, payload []byte) error
	// PublishWithTrace 发布消息并携带 OTel 链路上下文，返回当前 traceId。
	// 发送侧会起 mqtt-publish span（Producer）作为注入父节点，消费侧 mqtt-consume 续接。
	// MQTT 没有 header 位，trace 头与业务 payload 用固定信封承载：
	// {"headers":{"traceparent":"..."},"otel_payload":<原始 payload>}
	// payload 必须是原始业务报文：其字节原样成为 otel_payload 的值，不解析、不追加字段、不重排。
	// 只有无有效 span 或 payload 为空时退化为 Publish 原样发送。
	PublishWithTrace(ctx context.Context, topic string, payload []byte) (string, error)
	Close()
	GetClientID() string
}

// mqttClient MQTT 客户端
// 提供 MQTT 连接、订阅、发布等功能
type mqttClient struct {
	client     mqtt.Client
	cfg        MqttConfig
	handlerMgr *handlerManager
	dispatcher *messageDispatcher
	subscribed map[string]struct{}
	onReady    func(Client)
	ready      atomic.Bool
	closed     atomic.Bool
	qos        byte
	mu         sync.RWMutex
	tracer     oteltrace.Tracer
	metrics    *stat.Metrics
}

// MustNewClient 创建 MQTT 客户端，连接失败时 panic
// 推荐在应用启动时使用，会自动注册关闭监听
func MustNewClient(cfg MqttConfig, opts ...ClientOption) Client {
	cli, err := NewClient(cfg, opts...)
	logx.Must(err)
	proc.AddWrapUpListener(func() {
		cli.Close()
	})
	return cli
}

// NewClient 创建 MQTT 客户端
// 会自动连接 MQTT 服务器，重连由底层库处理
func NewClient(cfg MqttConfig, opts ...ClientOption) (Client, error) {
	if len(cfg.Broker) == 0 {
		return nil, errors.New("no broker addresses provided")
	}

	// 未指定 ClientID 时自动生成
	if len(cfg.ClientID) == 0 {
		uid, err := random.UUIdV4()
		if err != nil {
			return nil, fmt.Errorf("generate clientID failed: %w", err)
		}
		cfg.ClientID = strings.ReplaceAll(uid, "-", "")
	}

	adjustConfig(&cfg)

	o := &ClientOptions{}
	for _, opt := range opts {
		if opt != nil {
			opt(o)
		}
	}

	c := &mqttClient{
		cfg:        cfg,
		handlerMgr: newHandlerManager(),
		subscribed: make(map[string]struct{}),
		qos:        cfg.Qos,
		onReady:    o.onReady,
		tracer:     otel.Tracer(trace.TraceName),
		metrics:    stat.NewMetrics(fmt.Sprintf("mqtt-%s", cfg.ClientID)),
	}
	c.dispatcher = newMessageDispatcher(c.handlerMgr, c.metrics)

	for _, reg := range o.replyRouters {
		c.handlerMgr.addReplyHandler(reg.topicTemplate, reg.handler)
	}

	client, err := c.createMqttClient()
	if err != nil {
		return nil, err
	}
	c.client = client

	if err := c.connect(); err != nil {
		return nil, err
	}

	return c, nil
}

// adjustConfig 修正配置默认值
func adjustConfig(cfg *MqttConfig) {
	if cfg.Timeout <= 0 {
		cfg.Timeout = 30000
	}
	if cfg.KeepAlive <= 0 {
		cfg.KeepAlive = 60000
	}
	if cfg.Qos > 2 {
		cfg.Qos = 1
	}
}

// createMqttClient 创建底层 MQTT 客户端
func (c *mqttClient) createMqttClient() (mqtt.Client, error) {
	optsMqtt := mqtt.NewClientOptions()
	for _, broker := range c.cfg.Broker {
		optsMqtt.AddBroker(broker)
	}

	optsMqtt.SetClientID(c.cfg.ClientID).
		SetUsername(c.cfg.Username).
		SetPassword(c.cfg.Password).
		SetAutoReconnect(true).
		SetConnectTimeout(time.Duration(c.cfg.Timeout) * time.Millisecond).
		SetKeepAlive(time.Duration(c.cfg.KeepAlive) * time.Millisecond)

	tlsCfg, err := c.buildTLSConfig()
	if err != nil {
		return nil, err
	}
	if tlsCfg != nil {
		optsMqtt.SetTLSConfig(tlsCfg)
	}

	optsMqtt.SetDefaultPublishHandler(c.defaultHandler)
	optsMqtt.OnConnect = c.onConnect
	optsMqtt.OnConnectionLost = c.onConnectionLost

	return mqtt.NewClient(optsMqtt), nil
}

// buildTLSConfig 根据 MqttConfig.TLS 构造 paho 使用的 TLS 配置。
//
// 配置规则：
//   - 未配置任何 TLS 参数时返回 (nil, nil)，不覆盖 paho 的默认行为：
//     Broker 为 ssl:// 等加密协议时使用系统根证书校验，为 tcp:// 时保持明文；
//   - CAFile 用于校验自签服务端证书，配置后替换系统根证书池；
//   - CertFile/KeyFile 用于双向认证，必须成对配置；
//   - ServerName 为空时由 TLS 握手按 Broker 地址自动推导，不必手工填写。
//
// 证书、私钥和 CA 在建立连接前一次性读取，任何配置错误都直接返回 error，
// 避免连接阶段静默降级为明文或不可用状态。
func (c *mqttClient) buildTLSConfig() (*tls.Config, error) {
	if c.cfg.TLS.isEmpty() {
		return nil, nil
	}

	tlsCfg := &tls.Config{
		// 禁用 TLS1.0/1.1，避免旧协议降级；供应商网关普遍支持 TLS1.2 及以上。
		MinVersion:         tls.VersionTLS12,
		ServerName:         c.cfg.TLS.ServerName,
		InsecureSkipVerify: c.cfg.TLS.InsecureSkipVerify,
	}

	// 只配置一半时视为配置错误，避免调用方误以为已启用双向认证。
	hasCert, hasKey := c.cfg.TLS.CertFile != "", c.cfg.TLS.KeyFile != ""
	if hasCert != hasKey {
		return nil, errors.New("mqtt tls: certFile and keyFile must be configured together")
	}
	if hasCert {
		cert, err := tls.LoadX509KeyPair(c.cfg.TLS.CertFile, c.cfg.TLS.KeyFile)
		if err != nil {
			return nil, fmt.Errorf("mqtt tls: load client certificate failed: %w", err)
		}
		tlsCfg.Certificates = []tls.Certificate{cert}
	}

	// 供应商自签 CA 常见于内网网关；CA 文件读取或解析失败必须报错，
	// 不能退回系统根证书，否则连接会因证书不受信任而失败且难以定位。
	if c.cfg.TLS.CAFile != "" {
		caCert, err := os.ReadFile(c.cfg.TLS.CAFile)
		if err != nil {
			return nil, fmt.Errorf("mqtt tls: read CA file failed: %w", err)
		}
		caPool := x509.NewCertPool()
		if !caPool.AppendCertsFromPEM(caCert) {
			return nil, fmt.Errorf("mqtt tls: no valid certificate found in CA file %s", c.cfg.TLS.CAFile)
		}
		tlsCfg.RootCAs = caPool
	}

	return tlsCfg, nil
}

func (c *mqttClient) connect() error {
	token := c.client.Connect()

	if !token.WaitTimeout(time.Duration(c.cfg.Timeout) * time.Millisecond) {
		return fmt.Errorf("connect timeout after %dms", c.cfg.Timeout)
	}
	if err := token.Error(); err != nil {
		return fmt.Errorf("connect failed: %w", err)
	}

	return nil
}

// onConnect 连接成功回调
//
// 首次连接时调用方通常紧接着 AddHandler 注册 Topic，订阅动作因此分散在
// 两个 goroutine 中，任何“总数”口径都只是某一瞬间的快照，没有参考价值，
// 所以汇总只保留重连恢复结果；每个 Topic 的真实订阅结果由 subscribe 日志体现。
func (c *mqttClient) onConnect(_ mqtt.Client) {
	firstConnect := c.ready.CompareAndSwap(false, true)
	logx.Infof("[mqtt] connected client=%s phase=%s", c.cfg.ClientID, connectPhase(firstConnect))

	// 首次连接执行 onReady 回调
	if firstConnect && c.onReady != nil {
		c.onReady(c)
	}

	result, err := c.restoreSubscriptions()
	if firstConnect {
		// 首连时没有历史订阅可恢复，失败明细已按 topic 打印，这里不再汇总。
		return
	}
	switch {
	case err != nil:
		logx.Errorf("[mqtt] restore subscriptions failed client=%s restored=%d failed=%d err=%v",
			c.cfg.ClientID, result.subscribed+result.skipped, result.failed, err)
	case result.total > 0:
		logx.Infof("[mqtt] restore subscriptions done client=%s", c.cfg.ClientID)
	}
}

// connectPhase 返回本次连接阶段，用于区分首发连接与断线重连。
func connectPhase(firstConnect bool) string {
	if firstConnect {
		return "first-connect"
	}
	return "reconnect"
}

// onConnectionLost 连接丢失回调
func (c *mqttClient) onConnectionLost(_ mqtt.Client, err error) {
	c.mu.Lock()
	cleared := len(c.subscribed)
	c.subscribed = make(map[string]struct{}) // 重连后需要重新订阅
	c.mu.Unlock()

	logx.Errorf("[mqtt] connection lost, subscriptions cleared count=%d (will restore on reconnect) err=%v", cleared, err)
}

// defaultHandler 默认消息处理器（无自定义处理器时）
func (c *mqttClient) defaultHandler(_ mqtt.Client, msg mqtt.Message) {
	logx.Errorf("[mqtt] no handler topic=%s", msg.Topic())
}

// AddHandler 为订阅主题模板添加消息处理器。
// 如果已连接且 topic 尚未订阅，会自动订阅。
// reply router 请使用 WithReplyRouter（创建前）或 AddReplyRouter（创建后），
// 不要把 ReplyRouter 传入此方法。
func (c *mqttClient) AddHandler(topicTemplate string, handler ConsumeHandler) error {
	if handler == nil {
		return errors.New("handler cannot be nil")
	}

	c.handlerMgr.addHandler(topicTemplate, handler)
	return c.subscribeIfNeeded(topicTemplate)
}

// AddHandlerFunc 快捷方法：用函数作为消息处理器
func (c *mqttClient) AddHandlerFunc(topicTemplate string, fn func(context.Context, []byte, string, string) error) error {
	return c.AddHandler(topicTemplate, ConsumeHandlerFunc(fn))
}

// AddReplyRouter 注册应答路由：登记分发（优先于普通 handler）并按需订阅模板。
// 与 WithReplyRouter 的区别是可在 client 创建后调用，构造与注册不必分离。
func (c *mqttClient) AddReplyRouter(topicTemplate string, router ConsumeHandler) error {
	if router == nil {
		return errors.New("reply router cannot be nil")
	}

	c.handlerMgr.addReplyHandler(topicTemplate, router)
	return c.subscribeIfNeeded(topicTemplate)
}

// subscribeIfNeeded 在已连接且模板尚未订阅时立即订阅；未连接时保持静默，
// 由连接回调里的 restoreSubscriptions 统一恢复，避免各注册入口重复实现。
func (c *mqttClient) subscribeIfNeeded(topicTemplate string) error {
	c.mu.Lock()
	needSubscribe := !c.isSubscribed(topicTemplate)
	c.mu.Unlock()

	if needSubscribe && c.client.IsConnected() {
		_, err := c.subscribe(topicTemplate)
		return err
	}
	return nil
}

// subscribe 内部订阅实现
func (c *mqttClient) subscribe(topicTemplate string) (bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.isSubscribed(topicTemplate) {
		return false, nil
	}

	token := c.client.Subscribe(topicTemplate, c.qos, c.messageHandler(topicTemplate))
	timeout := time.Duration(c.cfg.Timeout) * time.Millisecond

	if !token.WaitTimeout(timeout) {
		return false, fmt.Errorf("subscribe timeout after %v", timeout)
	}
	if err := token.Error(); err != nil {
		return false, err
	}
	// paho 不会把 SUBACK 的失败原因码（0x80）放进 token.Error()，只能从授予结果里判断；
	// 不判断会把 Broker 拒绝订阅当成成功，之后一条报文都收不到却没有任何错误日志。
	if subToken, ok := token.(*mqtt.SubscribeToken); ok {
		if err := subscribeGrantedError(topicTemplate, c.qos, subToken.Result()); err != nil {
			return false, err
		}
	}

	c.subscribed[topicTemplate] = struct{}{}
	logx.Infof("[mqtt] subscribe ok topic=%s", topicTemplate)
	return true, nil
}

// subscribeGrantedError 校验 SUBACK 授予结果，0x80 表示 Broker 拒绝订阅。
// MQTT 3.1.1 只有 0x80 表示失败；MQTT 5.0 的失败原因码（0x80~0xA2）均 >= 0x80，统一按阈值判断。
// 一次 SUBSCRIBE 可包含多个 topic filter（SubscribeMultiple），这里汇总所有被拒 topic 再返回，
// 排序保证日志顺序稳定；授予 QoS 低于请求 QoS 属于降级而非失败，只记录日志。
// 空结果或结果里缺少本次订阅的 topic，说明 SUBACK 异常，按失败处理，避免静默当成订阅成功。
func subscribeGrantedError(topic string, requested byte, result map[string]byte) error {
	if len(result) == 0 {
		return fmt.Errorf("subscribe rejected by broker: empty SUBACK result")
	}

	topics := make([]string, 0, len(result))
	for grantedTopic := range result {
		topics = append(topics, grantedTopic)
	}
	slices.Sort(topics)

	var failures, downgraded []string
	for _, grantedTopic := range topics {
		granted := result[grantedTopic]
		if granted >= 0x80 {
			failures = append(failures, fmt.Sprintf("topic=%s granted=%#x", grantedTopic, granted))
			continue
		}
		if granted < requested {
			downgraded = append(downgraded, fmt.Sprintf("topic=%s requested=%d granted=%d", grantedTopic, requested, granted))
		}
	}
	if _, ok := result[topic]; !ok {
		failures = append(failures, fmt.Sprintf("topic=%s missing from SUBACK", topic))
	}

	if len(downgraded) > 0 {
		logx.Infof("[mqtt] subscribe downgraded: %s", strings.Join(downgraded, "; "))
	}
	if len(failures) == 0 {
		return nil
	}
	// 单行分隔而不是 errors.Join：go-zero 日志按行切分，错误信息里带换行会把一条日志拆成多行。
	return fmt.Errorf("subscribe rejected by broker: %s", strings.Join(failures, "; "))
}

// isSubscribed 检查是否已订阅
func (c *mqttClient) isSubscribed(topicTemplate string) bool {
	_, exists := c.subscribed[topicTemplate]
	return exists
}

// restoreSubscriptions 恢复所有订阅（连接重连后）。
//
// 只负责把订阅补回来并把失败放大成 error；每个 Topic 订阅成功会单独打 info，
// 已订阅跳过属于去重细节，只在 debug 输出。
func (c *mqttClient) restoreSubscriptions() (restoreSubscriptionsResult, error) {
	topicTemplates := c.handlerMgr.getAllTopicTemplates()
	topicTemplates = append(topicTemplates, c.cfg.SubscribeTopics...)
	topicTemplates = uniqueTopics(topicTemplates)

	var lastErr error
	result := restoreSubscriptionsResult{total: len(topicTemplates)}
	for _, topicTemplate := range topicTemplates {
		subscribed, err := c.subscribe(topicTemplate)
		switch {
		case err != nil:
			logx.Errorf("[mqtt] subscribe failed topic=%s err=%v", topicTemplate, err)
			lastErr = err
			result.failed++
		case subscribed:
			result.subscribed++
		default:
			logx.Debugf("[mqtt] subscribe skipped topic=%s reason=already-subscribed", topicTemplate)
			result.skipped++
		}
	}
	return result, lastErr
}

type restoreSubscriptionsResult struct {
	// total 本次参与恢复的 Topic 模板数，恒等于 subscribed+skipped+failed。
	total      int
	subscribed int
	skipped    int
	failed     int
}

func uniqueTopics(topics []string) []string {
	return slice.Unique(topics)
}

// messageHandler 消息处理包装器
// topicTemplate 参数为触发当前回调的订阅模板（可能含通配符 +/#），dispatcher 使用该模板精确路由。
func (c *mqttClient) messageHandler(topicTemplate string) mqtt.MessageHandler {
	return func(_ mqtt.Client, msg mqtt.Message) {
		c.processMessage(msg, topicTemplate)
	}
}

// processMessage 处理接收到的消息
// topicTemplate 为触发当前 MQTT 回调的订阅模板。
func (c *mqttClient) processMessage(msg mqtt.Message, topicTemplate string) {
	// 恢复链路上下文，并把业务原始字节交还 handler：信封只在传输层使用
	ctx, payload := extractOTelContext(context.Background(), msg.Payload())

	// 启动追踪 span
	ctx, span := c.startSpan(ctx, msg, topicTemplate)
	defer span.End()
	ctx = logx.ContextWithFields(ctx,
		logx.Field("client", c.GetClientID()),
		logx.Field("topic", msg.Topic()),
		logx.Field("topic_template", topicTemplate),
		logx.Field("payload_bytes", len(payload)),
		logx.Field("payload_size", tool.DecimalBytes(int64(len(payload)), 1)),
	)

	if len(payload) == 0 {
		logx.WithContext(ctx).Error("[mqtt] empty payload")
		return
	}

	// 分发给 handlers
	c.dispatcher.dispatch(ctx, payload, msg.Topic(), topicTemplate)
}

// traceparentMarker 用于快速判断 payload 是否已自带 trace 头（如 ASDU 顶层 headers）。
var traceparentMarker = []byte(`"traceparent"`)

// extractOTelContext 从 payload 恢复链路上下文，并返回应交给业务的原始字节。
//
// 支持两种线上形态：
//   - otel_payload 信封（PublishWithTrace 产出）：只解析 headers 续接 trace，
//     otel_payload 按原字节切出交给业务，业务报文本身不参与解析；
//   - 业务自带顶层 headers（如 ASDU）：从 headers 续接 trace，payload 原样交给业务；
//   - 其余：payload 原样交给业务，由 mqtt-consume 自建根 span。
func extractOTelContext(ctx context.Context, payload []byte) (context.Context, []byte) {
	if msg, ok := DecodeTraceMessage(payload); ok {
		return tracex.Extract(ctx, tracex.NewCarrier(msg.Headers)), msg.OtelPayload
	}
	return extractInlineTraceContext(ctx, payload), payload
}

// extractInlineTraceContext 从 payload 顶层的 headers 字段恢复链路上下文。
// 这是 ASDU 等业务报文自带的 trace 载体；解析失败或无 headers 时原样返回。
func extractInlineTraceContext(ctx context.Context, payload []byte) context.Context {
	// 快速路径：绝大多数消息不带 trace 头（如业务自发的点位数据），不必解析
	if !bytes.Contains(payload, traceparentMarker) {
		return ctx
	}

	var inline struct {
		Headers map[string]string `json:"headers"`
	}
	if err := json.Unmarshal(payload, &inline); err != nil || len(inline.Headers) == 0 {
		return ctx
	}
	return tracex.Extract(ctx, tracex.NewCarrier(inline.Headers))
}

// startSpan 启动追踪 span
func (c *mqttClient) startSpan(ctx context.Context, msg mqtt.Message, topicTemplate string) (context.Context, oteltrace.Span) {
	ctx, span := c.tracer.Start(ctx, "mqtt-consume",
		oteltrace.WithSpanKind(oteltrace.SpanKindConsumer),
	)
	span.SetAttributes(
		attribute.String(attrClientID, c.cfg.ClientID),
		attribute.String(attrTopicTemplate, topicTemplate),
		attribute.String(attrMsgID, fmt.Sprintf("%d", msg.MessageID())),
		attribute.Int(attrQoS, int(msg.Qos())),
		attribute.String(attrAction, "consume"),
	)
	return ctx, span
}

// wrapOTelPayload 生成 trace 信封：业务 payload 的字节原样成为 otel_payload 的值，
// 不解析、不校验、不重排、不追加字段，也不判断报文内容（约定入参永远是原始业务报文）。
//
// MQTT 3.1.1 没有自定义 header 位，trace 头只能进消息体；但直接往业务 JSON 追加顶层字段
// 会改变业务契约（严格 schema、第三方协议如 DJI 都无法接受），所以只在显式调用
// PublishWithTrace 时封装，把影响限制在“需要 trace 的消息 + 显式选择”。
//
// 只有 ctx 无有效 span 或 payload 为空时退化为原样发送，发送路径不做任何报文扫描。
func wrapOTelPayload(ctx context.Context, payload []byte) ([]byte, bool) {
	// 绝大多数消息没有 span，先挡掉，避免任何额外开销
	if ctx == nil || !oteltrace.SpanContextFromContext(ctx).IsValid() {
		return nil, false
	}

	headers := make(map[string]string, 1)
	tracex.Inject(ctx, tracex.NewCarrier(headers))
	return TraceMessage{Headers: headers, OtelPayload: payload}.Encode()
}

// startPublishSpan 启动发送 span（Producer），作为注入到下游的 traceparent 父节点。
// 未配置 TracerProvider 时 otel 返回 noop span，SpanContext 会丢失父链路；
// 此时保留原 ctx，避免整条链路断在发送侧。
func (c *mqttClient) startPublishSpan(ctx context.Context, topic string) (context.Context, oteltrace.Span) {
	parentCtx := ctx
	ctx, span := c.tracer.Start(ctx, "mqtt-publish",
		oteltrace.WithSpanKind(oteltrace.SpanKindProducer),
	)
	if !oteltrace.SpanContextFromContext(ctx).IsValid() {
		ctx = parentCtx
	}
	span.SetAttributes(
		attribute.String(attrClientID, c.cfg.ClientID),
		attribute.String(attrTopic, topic),
		attribute.Int(attrQoS, int(c.qos)),
		attribute.String(attrAction, "publish"),
	)
	return ctx, span
}

// PublishWithTrace 发布消息并携带 OTel 链路上下文，返回当前 traceId。
// 先起 mqtt-publish span（Producer），再用它的上下文生成 otel_payload 信封，
// 下游 mqtt-consume 会以该 span 为父节点续接，MQTT 这一跳在链路中可见。
//
// payload 必须是原始业务报文，封装为 {"headers":...,"otel_payload":<payload>} 后发布；
// 无有效 span 或 payload 为空时退化为 Publish 原样发送。消费侧由 mqttx 自动解封，
// handler 仍拿到发送侧的原始字节。
func (c *mqttClient) PublishWithTrace(ctx context.Context, topic string, payload []byte) (string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, span := c.startPublishSpan(ctx, topic)
	defer span.End()

	if traced, ok := wrapOTelPayload(ctx, payload); ok {
		payload = traced
	}

	err := c.Publish(ctx, topic, payload)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
	}
	return trace.TraceIDFromContext(ctx), err
}

// Publish 发布消息到指定主题，payload 原样发送，不做任何改写。
// 需要携带链路信息请使用 PublishWithTrace。
func (c *mqttClient) Publish(ctx context.Context, topic string, payload []byte) error {
	if !c.client.IsConnected() {
		return errors.New("cannot publish: client not connected")
	}

	timeout := time.Duration(c.cfg.Timeout) * time.Millisecond
	token := c.client.Publish(topic, c.qos, false, payload)

	if !token.WaitTimeout(timeout) {
		return fmt.Errorf("publish timeout after %v", timeout)
	}
	return token.Error()
}

// Close 关闭 MQTT 连接
func (c *mqttClient) Close() {
	if !c.closed.CompareAndSwap(false, true) {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.client != nil {
		c.client.Disconnect(250)
	}
	c.handlerMgr.closeReplyHandlers()
	c.subscribed = make(map[string]struct{})
	logx.Info("[mqtt] connection closed")
}

// GetClientID 获取客户端 ID
func (c *mqttClient) GetClientID() string {
	return c.cfg.ClientID
}
