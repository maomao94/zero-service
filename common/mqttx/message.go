package mqttx

import (
	"bytes"
	"encoding/json"
)

// TraceMessage 是 MQTT 通道承载 OTel 上下文的固定信封：
//
//	{"headers":{"traceparent":"..."},"otel_payload":<业务原始报文>}
//
// MQTT 3.1.1 没有 header 位，trace 头只能进消息体；信封把 trace 与业务报文分开，
// OtelPayload 保存发送侧原始报文，业务字段与取值不因链路追踪发生变化。
//
// 约定：PublishWithTrace 传入的必须是原始业务报文，信封由客户端生成，调用方不要自行封装。
type TraceMessage struct {
	Headers map[string]string `json:"headers"`
	// OtelPayload 是业务原始报文，必须是合法 JSON（项目内 MQTT 报文本身即为 JSON）。
	OtelPayload json.RawMessage `json:"otel_payload"`
}

// traceEnvelopePrefix 是信封序列化后的固定前缀，用于零解析识别普通业务报文。
var traceEnvelopePrefix = []byte(`{"headers":`)

// Encode 生成信封字节：只拼接固定外壳与 headers，业务报文按原字节嵌入，
// 不解析业务报文（调用方需保证 OtelPayload 是合法 JSON）。
// Headers 或 OtelPayload 为空时返回 false，调用方应退化为普通发布。
func (m TraceMessage) Encode() ([]byte, bool) {
	if len(m.Headers) == 0 || len(m.OtelPayload) == 0 {
		return nil, false
	}

	encodedHeaders, err := json.Marshal(m.Headers)
	if err != nil {
		return nil, false
	}

	// 按业务报文长度预分配，外壳部分交给 append 扩容，避免 CodeQL 判定分配大小可能溢出。
	out := make([]byte, 0, len(m.OtelPayload))
	out = append(out, traceEnvelopePrefix...)
	out = append(out, encodedHeaders...)
	out = append(out, `,"otel_payload":`...)
	out = append(out, m.OtelPayload...)
	out = append(out, '}')
	return out, true
}

// DecodeTraceMessage 识别并解析信封；非信封或结构不完整时返回 false，
// 调用方应按普通报文处理。解出的 OtelPayload 原样交给业务 handler。
func DecodeTraceMessage(payload []byte) (TraceMessage, bool) {
	var msg TraceMessage
	if !bytes.HasPrefix(payload, traceEnvelopePrefix) {
		return msg, false
	}
	if err := json.Unmarshal(payload, &msg); err != nil || len(msg.Headers) == 0 || len(msg.OtelPayload) == 0 {
		return TraceMessage{}, false
	}
	return msg, true
}
