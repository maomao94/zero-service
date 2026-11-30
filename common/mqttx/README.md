# mqttx

MQTT 客户端封装（HTTP 风格 API + 泛型请求-应答 + OTel 链路追踪）。

- 底层：`eclipse/paho.mqtt.golang`（MQTT 3.1.1）
- 能力：主题订阅与重连恢复、消息分发、协议中立的 `RequestReply`、TLS、按 topic 的日志限频、显式 trace 封装与自动续接

## 快速开始

```go
cli := mqttx.MustNewClient(mqttx.MqttConfig{
	Broker: []string{"tcp://127.0.0.1:1883"},
	Qos:    1,
	Timeout: 2000, // 毫秒，连接与发布等待上限
})

// 消费：模板可含 + / #，handler 拿到的是原始 payload
if err := cli.AddHandler("device/+/data", mqttx.ConsumeHandlerFunc(
	func(ctx context.Context, payload []byte, topic, topicTemplate string) error {
		logx.WithContext(ctx).Infof("topic=%s payload=%s", topic, payload)
		return nil
	},
)); err != nil {
	return err
}

// 生产：Publish 原样发布，不改写 payload
if err := cli.Publish(ctx, "device/1/data", payload); err != nil {
	return err
}

// 需要把链路续到下游时显式使用 PublishWithTrace（见「消息格式」）
if _, err := cli.PublishWithTrace(ctx, "device/1/data", payload); err != nil {
	return err
}
```

> 连接成功后注册的 handler 会立即订阅；重连后由客户端自动恢复订阅，业务侧不需要重新注册。

## 消息格式

MQTT 3.1.1 **没有自定义 header 位**，因此 trace 头只能落在 payload 里。但客户端不能替业务决定消息体结构
（严格 schema、第三方协议如 DJI 都不接受额外字段），所以拆成两个发布入口：

- `Publish`：payload **一个字节都不改**，不注入任何 trace 字段；
- `PublishWithTrace`：显式携带链路上下文，用固定信封承载。

```json
{
  "headers": {
    "traceparent": "00-4bf92f3577b34da6a3ce929d0e6e4736-00f067aa0ba902b7-01"
  },
  "otel_payload": {
    "a": 1,
    "msg": "hi"
  }
}
```

信封只有 `headers` 与 `otel_payload` 两个顶层字段；`otel_payload` 就是发送侧业务 payload 的**原字节**
（不解析、不校验、不重排、不追加字段），业务契约不因链路追踪发生变化。结构定义见
[`message.go`](message.go) 的 `TraceMessage`，配套 `TraceMessage.Encode` / `DecodeTraceMessage`。

| 发送入口与 payload 形态 | 行为 | 线上字节 |
| --- | --- | --- |
| `Publish`，任意 payload | 原样发送 | 与入参完全一致 |
| `PublishWithTrace`，非空 payload | 封装信封 | `{"headers":{...},"otel_payload":<原始 payload>}` |
| `PublishWithTrace`，空 payload / 无有效 span | 退化为原样发送 | 原字节（该条消息不带 trace） |

**约定**：`PublishWithTrace` 的入参永远是原始业务报文，信封由客户端生成且只生成一次。
发送侧不扫描、不解析报文内容（不为判断“是否已注入”付出任何遍历成本）；调用方不要自行封装后再传入，否则会双重封装。
封装只做外壳拼接，因此调用方要保证传入的是合法 JSON（项目内 MQTT 报文本身即为 JSON）；
二进制报文请走 `Publish` 原样发送。

消费侧拿到的永远是**发送侧原始 payload**：客户端用 `TraceMessage` 解开信封，从 `headers` 续接 trace，
把 `otel_payload` 交给 handler，业务 handler 不需要感知信封。

## 链路追踪

### 发送：显式 `PublishWithTrace`

```go
// 普通发布：原样发送，不携带 trace，也不额外创建 span
err := cli.Publish(ctx, topic, payload)

// 需要跨 MQTT 续接链路：显式封装
traceID, err := cli.PublishWithTrace(ctx, topic, payload)
```

`PublishWithTrace` 先起 `mqtt-publish` span（`SpanKind=Producer`，属性 `client_id` / `topic` / `qos` / `action=publish`），
再用该 span 的上下文生成信封；下游 `mqtt-consume` 以它为父节点，MQTT 这一跳在链路里可见。发布失败会把错误记到该 span。

发送侧只判断两件事，其余情况一律封装，不扫描报文内容：

1. `ctx == nil` 或 `SpanContextFromContext(ctx).IsValid()` 为 false → 原样发送；
2. payload 为空 → 原样发送；
3. 其余：`{"headers":{<W3C 传播头>},"otel_payload":<原始 payload>}`。

### 接收：自动解封与续接

```text
payload → 命中 otel_payload 信封 → headers.traceparent Extract 到 ctx → handler 收到 otel_payload 原字节
        → 否则按业务自带顶层 headers 续接（如 ASDU）→ handler 收到原 payload
        → 起 mqtt-consume span（ClientID / topic / topic_template / message_id / qos）→ 分发
```

- 信封先用固定前缀 `{"headers":` 零解析挡掉普通业务报文，命中后再用 `TraceMessage` 解析；
  `otel_payload` 原样交给 handler，业务字段与取值不变；
- 无 trace 头时不报错，`mqtt-consume` 自己成为根 span；
- 采样位为 0 的有效 `traceparent` 照常续接，只是下游不记录 span；
- `headers` 类型不是字符串映射、`traceparent` 格式非法时静默忽略，业务消息照常分发；
- 非 mqttx 订阅方（第三方、其他语言客户端）需要按同样规则解封信封，或让对方改用 `Publish` 原样发布。

### 与 Kafka 的差异

| 维度 | Kafka（`go-queue`） | MQTT（mqttx） |
| --- | --- | --- |
| 注入位置 | record header（`msg.Headers`），业务字节不变 | 消息体 `otel_payload` 信封，业务字节嵌在信封内 |
| 触发方式 | `PushWithKey` 内部按 ctx `Inject` | 显式 `PublishWithTrace` |
| 普通发布 | 无法关闭 | `Publish` 完全不改字节 |
| 消费端 | `kq` 自动 `Extract` 到 ctx | `processMessage` 自动解封并 `Extract` |

MQTT 没有原生 header 位，任何“把 trace 塞进消息体”的方案都会改变线上报文；信封把影响限定为
“需要 trace 的消息 + 显式选择”，且业务 payload 可无损还原。Kafka 的 record header 只在单次 broker
投递内有效，`bridge` 类服务转发时通常只透传 payload，**跨跳传播以消息体内的 trace 载体为准**。

## 请求-应答

`ReplyRouter` 提供协议中立的 `tid` 关联，不内置 topic 与业务 schema：

```go
router := mqttx.NewReplyRouter(
	mqttx.ReplyDecoderFunc[string](func(_ context.Context, payload []byte, _, _ string) (mqttx.ReplyMessage[string], error) {
		var msg struct {
			Tid   string `json:"tid"`
			Value string `json:"value"`
		}
		if err := json.Unmarshal(payload, &msg); err != nil {
			return mqttx.ReplyMessage[string]{}, err
		}
		return mqttx.ReplyMessage[string]{Tid: msg.Tid, Value: msg.Value}, nil
	}),
	mqttx.WithReplyRouterTTL(10*time.Second),
)

res, err := router.RequestReply(ctx, tid, func() error {
	return cli.Publish(ctx, requestTopic, reqBody)
})
```

注册方式二选一：`NewClient(..., mqttx.WithReplyRouter("reply/+", router))`，或客户端已存在时 `cli.AddReplyRouter("reply/+", router)`。

## 配置

| 字段 | 默认值 | 说明 |
| --- | --- | --- |
| `Broker` | 必填 | 如 `tcp://host:1883`、`ssl://host:8883` |
| `ClientID` | 自动生成 | 空值时用 UUID 去横线 |
| `Qos` | 1 | 大于 2 时回退为 1 |
| `Timeout` | 30000ms | 连接与发布等待上限 |
| `KeepAlive` | 60000ms | 心跳间隔 |
| `SubscribeTopics` | 空 | 初始化即订阅的主题 |
| `TLS.CAFile` | 空 | 自签 CA，配置后替换系统根证书池 |
| `TLS.CertFile` / `TLS.KeyFile` | 空 | 双向认证，必须成对配置 |
| `TLS.ServerName` | 空 | 域名与连接地址不一致时手工指定 |
| `TLS.InsecureSkipVerify` | false | 仅限排障临时开启 |

TLS 配置错误直接返回 error，不会降级为明文连接。

## 变更说明

- `Publish` 恢复原样发布：不再按 ctx 自动往业务 JSON 追加顶层 `headers`，第三方协议（如 DJI）与严格 schema 不受影响。
- 新增 `PublishWithTrace`：用 `{"headers":...,"otel_payload":...}` 信封携带 trace，业务 payload 原样嵌套，消费侧自动解封。
- 旧的 `Message{topic,payload,headers}` 包装仍**不兼容**：仍在发 `{"topic":...,"payload":"<base64>"}` 的客户端需要切换到 `PublishWithTrace`。

## 验证

```bash
go build ./common/mqttx/...
go test ./common/mqttx/... -count=1
go test -race ./common/mqttx/... -count=1
```

## 端到端验证（需要真实 Broker）

`e2e_test.go` 带 `e2e` 构建标签，默认不参与 CI，需要本地或测试环境有可用 Broker：

```bash
MQTT_E2E_BROKER=tcp://127.0.0.1:1883 \
MQTT_E2E_USERNAME=... MQTT_E2E_PASSWORD=... \
go test -tags e2e -run TestE2E -v -count=1 ./common/mqttx
```

覆盖三条链路：

1. `Publish` → `AddHandler`：消费端拿到与发送完全一致的业务字节；
2. `PublishWithTrace`：线上报文是 `{"headers":...,"otel_payload":...}` 信封，handler 拿到原始报文，ctx 续接同一 traceId；
3. 广播 `BroadcastReply`：执行节点续接请求 traceId，ack 线上报文带 `otel_payload` 信封，请求方解封后进入 handler 的 traceId 与请求一致；
4. 广播 tid 异步响应：并发请求的 ack 乱序到达时仍按 `tid` 关联到各自请求；`Broadcast` fire-and-forget 的 ack 异步回到请求方，traceId 连续。
