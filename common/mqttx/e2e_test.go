//go:build e2e

// Package mqttx_test 提供 mqttx 的端到端验证，覆盖发布订阅、trace 信封与广播 ack 链路。
//
// 运行方式（本地需先启动 MQTT Broker）：
//
//	MQTT_E2E_BROKER=tcp://127.0.0.1:1883 go test -tags e2e -run TestE2E -v -count=1 ./common/mqttx
//
// 需要认证时追加 MQTT_E2E_USERNAME / MQTT_E2E_PASSWORD。
package mqttx_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	oteltrace "go.opentelemetry.io/otel/trace"

	"zero-service/common/mqttx"
	"zero-service/common/mqttx/broadcast"
)

const e2eTimeout = 10 * time.Second

// ==================== Broker 与客户端 ====================

// e2eBroker 返回测试 Broker 地址，默认本机 1883；不可达时直接失败并给出明确原因。
func e2eBroker(t *testing.T) string {
	t.Helper()
	broker := os.Getenv("MQTT_E2E_BROKER")
	if broker == "" {
		broker = "tcp://127.0.0.1:1883"
	}
	u, err := url.Parse(broker)
	if err != nil || u.Host == "" {
		t.Fatalf("MQTT_E2E_BROKER 非法: %q", broker)
	}
	conn, err := net.DialTimeout("tcp", u.Host, 2*time.Second)
	if err != nil {
		t.Fatalf("MQTT Broker 不可达 %s: %v", broker, err)
	}
	_ = conn.Close()
	return broker
}

// e2eConfig 生成带独立 ClientID 的配置，避免多客户端互相踢下线。
func e2eConfig(broker, role string) mqttx.MqttConfig {
	return mqttx.MqttConfig{
		Broker:   []string{broker},
		ClientID: fmt.Sprintf("mqttx-e2e-%s-%d", role, time.Now().UnixNano()),
		Username: os.Getenv("MQTT_E2E_USERNAME"),
		Password: os.Getenv("MQTT_E2E_PASSWORD"),
		Qos:      1,
		Timeout:  5000,
	}
}

func mustClient(t *testing.T, broker, role string) mqttx.Client {
	t.Helper()
	cli, err := mqttx.NewClient(e2eConfig(broker, role))
	if err != nil {
		t.Fatalf("创建 mqttx client(%s) 失败: %v", role, err)
	}
	t.Cleanup(cli.Close)
	return cli
}

// broadcastPair 是两个集群节点：A 负责请求并等待 ack，B 负责执行并回 ack。
type broadcastPair struct {
	nodeA    mqttx.Client
	bcA      broadcast.Broadcaster
	bcB      broadcast.Broadcaster
	ackTopic string
}

func newBroadcastPair(t *testing.T, broker, prefix string) broadcastPair {
	t.Helper()
	nodeA := mustClient(t, broker, "node-a")
	nodeB := mustClient(t, broker, "node-b")
	opts := []broadcast.BroadcasterOption{
		broadcast.WithPrefix(prefix),
		broadcast.WithReplyTTL(e2eTimeout),
	}
	return broadcastPair{
		nodeA:    nodeA,
		bcA:      broadcast.NewBroadcaster(nodeA, "node-a", opts...),
		bcB:      broadcast.NewBroadcaster(nodeB, "node-b", opts...),
		ackTopic: broadcast.BroadcastAckTopic(prefix, "node-a"),
	}
}

// ==================== trace 与消费捕获 ====================

// tracePair 生成固定且互不相同的 traceID/spanID，便于断言跨进程传播。
func tracePair(seed uint64) (traceID, spanID string) {
	return fmt.Sprintf("%032x", seed), fmt.Sprintf("%016x", seed)
}

// withTestSpan 构造固定 trace/span 的上下文。
func withTestSpan(t *testing.T, traceID, spanID string) context.Context {
	t.Helper()
	tid, err := oteltrace.TraceIDFromHex(traceID)
	if err != nil {
		t.Fatalf("非法 traceID %q: %v", traceID, err)
	}
	sid, err := oteltrace.SpanIDFromHex(spanID)
	if err != nil {
		t.Fatalf("非法 spanID %q: %v", spanID, err)
	}
	return oteltrace.ContextWithSpanContext(context.Background(), oteltrace.NewSpanContext(oteltrace.SpanContextConfig{
		TraceID:    tid,
		SpanID:     sid,
		TraceFlags: oteltrace.FlagsSampled,
	}))
}

type captured struct {
	payload []byte
	traceID string
}

func captureInto(ch chan<- captured) mqttx.ConsumeHandler {
	return mqttx.ConsumeHandlerFunc(func(ctx context.Context, payload []byte, _, _ string) error {
		ch <- captured{
			payload: append([]byte(nil), payload...),
			traceID: oteltrace.SpanContextFromContext(ctx).TraceID().String(),
		}
		return nil
	})
}

func waitCaptured(t *testing.T, ch <-chan captured) captured {
	t.Helper()
	select {
	case got := <-ch:
		return got
	case <-time.After(e2eTimeout):
		t.Fatal("等待消费消息超时")
		return captured{}
	}
}

// ==================== 线上信封 ====================

// envelopeWire 是 trace 信封的线上结构。
type envelopeWire struct {
	Headers     map[string]string `json:"headers"`
	OtelPayload json.RawMessage   `json:"otel_payload"`
}

func parseEnvelope(t *testing.T, raw []byte) envelopeWire {
	t.Helper()
	var wire envelopeWire
	if err := json.Unmarshal(raw, &wire); err != nil {
		t.Fatalf("线上报文不是合法信封: %v, raw=%s", err, raw)
	}
	if len(wire.Headers) == 0 || wire.OtelPayload == nil {
		t.Fatalf("线上报文缺少 headers/otel_payload: %s", raw)
	}
	return wire
}

func assertTraceparent(t *testing.T, wire envelopeWire, wantTraceID string) {
	t.Helper()
	got := wire.Headers["traceparent"]
	if got == "" {
		t.Fatalf("headers 缺少 traceparent: %+v", wire.Headers)
	}
	if !strings.Contains(got, wantTraceID) {
		t.Fatalf("traceparent 未携带期望 traceId=%s: %s", wantTraceID, got)
	}
}

func assertEnvelope(t *testing.T, raw []byte, payload, traceID string) {
	t.Helper()
	wire := parseEnvelope(t, raw)
	assertTraceparent(t, wire, traceID)
	if string(wire.OtelPayload) != payload {
		t.Fatalf("otel_payload = %q, 期望原始报文 %q", string(wire.OtelPayload), payload)
	}
}

// ackBody 是广播 ack 的业务 body。
type ackBody struct {
	Tid          string `json:"tId"`
	Method       string `json:"method"`
	Success      bool   `json:"success"`
	ResponseBody string `json:"responseBody"`
}

func parseAckWire(t *testing.T, raw []byte) (envelopeWire, ackBody) {
	t.Helper()
	wire := parseEnvelope(t, raw)
	var body ackBody
	if err := json.Unmarshal(wire.OtelPayload, &body); err != nil {
		t.Fatalf("ack otel_payload 不是合法 ack body: %v, raw=%s", err, wire.OtelPayload)
	}
	return wire, body
}

// ==================== 线上报文旁路抓包 ====================

type rawMessage struct {
	topic   string
	payload []byte
}

// newSniffer 用裸 paho 客户端旁路订阅，抓取线上原始字节（mqttx 消费端会解封，拿不到原始信封）。
func newSniffer(t *testing.T, broker, role string, patterns ...string) <-chan rawMessage {
	t.Helper()
	opts := mqtt.NewClientOptions().
		AddBroker(broker).
		SetClientID(fmt.Sprintf("mqttx-e2e-sniffer-%s-%d", role, time.Now().UnixNano()))
	if user := os.Getenv("MQTT_E2E_USERNAME"); user != "" {
		opts.SetUsername(user).SetPassword(os.Getenv("MQTT_E2E_PASSWORD"))
	}

	ch := make(chan rawMessage, 32)
	cli := mqtt.NewClient(opts)
	token := cli.Connect()
	if !token.WaitTimeout(e2eTimeout) {
		t.Fatal("sniffer 连接超时")
	}
	if err := token.Error(); err != nil {
		t.Fatalf("sniffer 连接失败: %v", err)
	}
	t.Cleanup(func() { cli.Disconnect(200) })

	for _, pattern := range patterns {
		sub := cli.Subscribe(pattern, 1, func(_ mqtt.Client, msg mqtt.Message) {
			ch <- rawMessage{topic: msg.Topic(), payload: append([]byte(nil), msg.Payload()...)}
		})
		if !sub.WaitTimeout(e2eTimeout) {
			t.Fatalf("sniffer 订阅超时: %s", pattern)
		}
		if err := sub.Error(); err != nil {
			t.Fatalf("sniffer 订阅失败 %s: %v", pattern, err)
		}
	}
	return ch
}

func waitRaw(t *testing.T, ch <-chan rawMessage) rawMessage {
	t.Helper()
	select {
	case msg := <-ch:
		return msg
	case <-time.After(e2eTimeout):
		t.Fatal("等待线上报文超时")
		return rawMessage{}
	}
}

// ==================== 用例 ====================

func TestE2E(t *testing.T) {
	broker := e2eBroker(t)

	// 使用 W3C TraceContext 传播器，保证 Inject/Extract 生效
	oldProp := otel.GetTextMapPropagator()
	otel.SetTextMapPropagator(propagation.TraceContext{})
	t.Cleanup(func() { otel.SetTextMapPropagator(oldProp) })

	prefix := "mqttx-e2e/" + strconv.FormatInt(time.Now().UnixNano(), 36)
	const payload = `{"a":1, "msg":"你好"}`

	t.Run("发布订阅保持原始字节", func(t *testing.T) {
		topic := prefix + "/plain"
		consumer := mustClient(t, broker, "consumer")
		producer := mustClient(t, broker, "producer")

		got := make(chan captured, 1)
		if err := consumer.AddHandler(topic, captureInto(got)); err != nil {
			t.Fatalf("订阅失败: %v", err)
		}
		if err := producer.Publish(context.Background(), topic, []byte(payload)); err != nil {
			t.Fatalf("Publish 失败: %v", err)
		}

		msg := waitCaptured(t, got)
		if string(msg.payload) != payload {
			t.Fatalf("消费 payload = %q, 期望 %q", msg.payload, payload)
		}
		t.Logf("PASS 发布订阅 payload 原样到达: %s", msg.payload)
	})

	t.Run("PublishWithTrace 信封与消费解封", func(t *testing.T) {
		topic := prefix + "/trace"
		consumer := mustClient(t, broker, "consumer")
		producer := mustClient(t, broker, "producer")
		sniffer := newSniffer(t, broker, "trace", topic)

		got := make(chan captured, 1)
		if err := consumer.AddHandler(topic, captureInto(got)); err != nil {
			t.Fatalf("订阅失败: %v", err)
		}

		traceID, spanID := tracePair(0xe2e01)
		returned, err := producer.PublishWithTrace(withTestSpan(t, traceID, spanID), topic, []byte(payload))
		if err != nil {
			t.Fatalf("PublishWithTrace 失败: %v", err)
		}
		if returned != traceID {
			t.Fatalf("返回 traceId = %q, 期望 %q", returned, traceID)
		}

		raw := waitRaw(t, sniffer)
		assertEnvelope(t, raw.payload, payload, traceID)
		t.Logf("PASS 线上信封: %s", raw.payload)

		msg := waitCaptured(t, got)
		if string(msg.payload) != payload {
			t.Fatalf("handler payload = %q, 期望原始报文 %q", msg.payload, payload)
		}
		if msg.traceID != traceID {
			t.Fatalf("handler traceId = %q, 期望 %q", msg.traceID, traceID)
		}
		t.Logf("PASS 消费解封: payload=%s traceId=%s", msg.payload, msg.traceID)
	})

	t.Run("广播 ack 携带 otel_payload 链路", func(t *testing.T) {
		pair := newBroadcastPair(t, broker, prefix+"/cluster")

		execTrace := make(chan string, 1)
		pair.bcB.AddExecutor("e2e.echo", func(ctx context.Context, _ string, body []byte) ([]byte, error) {
			execTrace <- oteltrace.SpanContextFromContext(ctx).TraceID().String()
			return append([]byte("ack:"), body...), nil
		})
		if err := pair.bcB.AddBroadcastHandler(); err != nil {
			t.Fatalf("注册广播 handler 失败: %v", err)
		}

		ackCh := make(chan captured, 1)
		if err := pair.nodeA.AddHandler(pair.ackTopic, captureInto(ackCh)); err != nil {
			t.Fatalf("订阅 ack 主题失败: %v", err)
		}
		sniffer := newSniffer(t, broker, "ack", pair.ackTopic)

		traceID, spanID := tracePair(0xe2e02)
		reqBody := []byte(`{"cmd":"ping", "n":1}`)
		result, err := pair.bcA.BroadcastReply(withTestSpan(t, traceID, spanID), "e2e.echo", reqBody, e2eTimeout)
		if err != nil {
			t.Fatalf("BroadcastReply 失败: %v", err)
		}
		if want := "ack:" + string(reqBody); string(result) != want {
			t.Fatalf("广播结果 = %q, 期望 %q", result, want)
		}

		select {
		case gotTrace := <-execTrace:
			if gotTrace != traceID {
				t.Fatalf("执行节点 traceId = %q, 期望 %q", gotTrace, traceID)
			}
			t.Logf("PASS 广播执行节点续接 traceId=%s", gotTrace)
		case <-time.After(e2eTimeout):
			t.Fatal("等待执行节点回调超时")
		}

		raw := waitRaw(t, sniffer)
		wire, ack := parseAckWire(t, raw.payload)
		assertTraceparent(t, wire, traceID)
		if ack.Tid == "" || !ack.Success {
			t.Fatalf("ack body 不符合预期: %+v", ack)
		}
		t.Logf("PASS ack 线上信封: %s", raw.payload)

		ackMsg := waitCaptured(t, ackCh)
		if ackMsg.traceID != traceID {
			t.Fatalf("ack 消费 traceId = %q, 期望 %q", ackMsg.traceID, traceID)
		}
		if !strings.Contains(string(ackMsg.payload), `"success":true`) {
			t.Fatalf("ack 解封后 body 异常: %s", ackMsg.payload)
		}
		t.Logf("PASS ack 解封后到达请求方: traceId=%s body=%s", ackMsg.traceID, ackMsg.payload)
	})

	t.Run("广播 tid 并发乱序 ack 按 tid 关联", func(t *testing.T) {
		pair := newBroadcastPair(t, broker, prefix+"/tid")

		// asyncReq 的 delay_ms 用于制造 ack 乱序
		type asyncReq struct {
			ID      string `json:"id"`
			DelayMS int    `json:"delay_ms"`
		}
		type execRecord struct {
			id      string
			traceID string
		}
		execSeen := make(chan execRecord, 2)
		pair.bcB.AddExecutor("e2e.delay", func(ctx context.Context, _ string, body []byte) ([]byte, error) {
			var req asyncReq
			if err := json.Unmarshal(body, &req); err != nil {
				return nil, err
			}
			time.Sleep(time.Duration(req.DelayMS) * time.Millisecond)
			execSeen <- execRecord{req.ID, oteltrace.SpanContextFromContext(ctx).TraceID().String()}
			return []byte("resp:" + req.ID), nil
		})
		if err := pair.bcB.AddBroadcastHandler(); err != nil {
			t.Fatalf("注册广播 handler 失败: %v", err)
		}

		sniffer := newSniffer(t, broker, "tid", pair.ackTopic)
		traceA, spanA := tracePair(0xe2e0a)
		traceB, spanB := tracePair(0xe2e0b)

		type callResult struct {
			id  string
			res string
			err error
		}
		results := make(chan callResult, 2)
		call := func(id string, delayMS int, ctx context.Context) {
			body := []byte(fmt.Sprintf(`{"id":%q,"delay_ms":%d}`, id, delayMS))
			res, err := pair.bcA.BroadcastReply(ctx, "e2e.delay", body, e2eTimeout)
			results <- callResult{id: id, res: string(res), err: err}
		}
		// a 延迟 400ms、b 延迟 20ms：ack 会乱序到达，必须按 tid 关联而不是按到达顺序
		go call("a", 400, withTestSpan(t, traceA, spanA))
		go call("b", 20, withTestSpan(t, traceB, spanB))

		got := make(map[string]string, 2)
		for range 2 {
			select {
			case r := <-results:
				if r.err != nil {
					t.Fatalf("id=%s 广播失败: %v", r.id, r.err)
				}
				got[r.id] = r.res
			case <-time.After(e2eTimeout):
				t.Fatal("等待广播结果超时")
			}
		}
		if got["a"] != "resp:a" || got["b"] != "resp:b" {
			t.Fatalf("并发广播结果串了: %+v", got)
		}
		t.Logf("PASS 并发广播按 tid 关联结果: a=%q b=%q", got["a"], got["b"])

		seen := make(map[string]string, 2)
		for range 2 {
			select {
			case s := <-execSeen:
				seen[s.id] = s.traceID
			case <-time.After(e2eTimeout):
				t.Fatal("等待执行节点回调超时")
			}
		}
		if seen["a"] != traceA || seen["b"] != traceB {
			t.Fatalf("执行节点 trace 串了: %+v, 期望 a=%s b=%s", seen, traceA, traceB)
		}
		t.Logf("PASS 执行节点 trace 隔离: a=%s b=%s", seen["a"], seen["b"])

		wantTrace := map[string]string{"resp:a": traceA, "resp:b": traceB}
		tids := make(map[string]struct{}, 2)
		order := make([]string, 0, 2)
		for range 2 {
			raw := waitRaw(t, sniffer)
			wire, ack := parseAckWire(t, raw.payload)
			if ack.Tid == "" || !ack.Success {
				t.Fatalf("ack body 不符合预期: %+v", ack)
			}
			want, ok := wantTrace[ack.ResponseBody]
			if !ok {
				t.Fatalf("未知 ack responseBody: %q", ack.ResponseBody)
			}
			assertTraceparent(t, wire, want)
			tids[ack.Tid] = struct{}{}
			order = append(order, ack.ResponseBody)
		}
		if len(tids) != 2 {
			t.Fatalf("两个 ack 的 tid 未区分: %+v", tids)
		}
		if order[0] != "resp:b" {
			t.Fatalf("期望后发先至 (b 先回)，实际顺序: %v", order)
		}
		t.Logf("PASS ack 乱序到达且 tid 独立: order=%v tids=%d", order, len(tids))
	})

	t.Run("广播 fire-and-forget 异步 ack", func(t *testing.T) {
		pair := newBroadcastPair(t, broker, prefix+"/ff")

		pair.bcB.AddExecutor("e2e.ff", func(_ context.Context, _ string, body []byte) ([]byte, error) {
			var req struct {
				ID string `json:"id"`
			}
			if err := json.Unmarshal(body, &req); err != nil {
				return nil, err
			}
			return []byte("resp:" + req.ID), nil
		})
		if err := pair.bcB.AddBroadcastHandler(); err != nil {
			t.Fatalf("注册广播 handler 失败: %v", err)
		}

		ackCh := make(chan captured, 1)
		if err := pair.nodeA.AddHandler(pair.ackTopic, captureInto(ackCh)); err != nil {
			t.Fatalf("订阅 ack 主题失败: %v", err)
		}

		traceID, spanID := tracePair(0xe2e0c)
		// 不等待 ack，直接返回；ack 由执行节点异步回包
		if err := pair.bcA.Broadcast(withTestSpan(t, traceID, spanID), "e2e.ff", []byte(`{"id":"ff"}`)); err != nil {
			t.Fatalf("Broadcast 失败: %v", err)
		}

		ackMsg := waitCaptured(t, ackCh)
		if ackMsg.traceID != traceID {
			t.Fatalf("异步 ack traceId = %q, 期望 %q", ackMsg.traceID, traceID)
		}
		if !strings.Contains(string(ackMsg.payload), `"responseBody":"resp:ff"`) {
			t.Fatalf("异步 ack body 异常: %s", ackMsg.payload)
		}
		t.Logf("PASS fire-and-forget 异步 ack: traceId=%s body=%s", ackMsg.traceID, ackMsg.payload)
	})
}
