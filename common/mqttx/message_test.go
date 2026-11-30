package mqttx

import (
	"encoding/json"
	"testing"
)

func TestTraceMessageRoundTrip(t *testing.T) {
	headers := map[string]string{"traceparent": testSpanTraceparent()}
	// 业务字段原样保留，只在外层增加 headers
	const payload = `{"a":1, "msg":"hi"}`

	encoded, ok := TraceMessage{Headers: headers, OtelPayload: []byte(payload)}.Encode()
	if !ok {
		t.Fatal("Encode returned false")
	}
	want := `{"headers":{"traceparent":"` + testSpanTraceparent() + `"},"otel_payload":` + payload + `}`
	if string(encoded) != want {
		t.Fatalf("envelope = %q, want %q", string(encoded), want)
	}

	var fields map[string]json.RawMessage
	if err := json.Unmarshal(encoded, &fields); err != nil {
		t.Fatalf("envelope is not valid json: %v", err)
	}
	if len(fields) != 2 || fields["headers"] == nil || fields["otel_payload"] == nil {
		t.Fatalf("envelope fields = %v, want exactly headers and otel_payload", fields)
	}

	msg, ok := DecodeTraceMessage(encoded)
	if !ok {
		t.Fatal("DecodeTraceMessage returned false")
	}
	if string(msg.OtelPayload) != payload {
		t.Fatalf("OtelPayload = %q, want %q", msg.OtelPayload, payload)
	}
	if msg.Headers["traceparent"] != testSpanTraceparent() {
		t.Fatalf("Headers = %+v, want traceparent %q", msg.Headers, testSpanTraceparent())
	}
}

// 业务报文里出现信封关键字段文本时也不能影响解码：只认最外层结构。
func TestTraceMessagePayloadMayContainEnvelopeText(t *testing.T) {
	const payload = `{"note":"send ,\"otel_payload\": yourself","n":2}`
	encoded, ok := TraceMessage{Headers: map[string]string{"traceparent": "x"}, OtelPayload: []byte(payload)}.Encode()
	if !ok {
		t.Fatal("Encode returned false")
	}

	msg, ok := DecodeTraceMessage(encoded)
	if !ok {
		t.Fatal("DecodeTraceMessage returned false")
	}
	if string(msg.OtelPayload) != payload {
		t.Fatalf("OtelPayload = %q, want %q", msg.OtelPayload, payload)
	}
}

func TestTraceMessageEncodeRejectsEmpty(t *testing.T) {
	headers := map[string]string{"traceparent": "x"}
	if _, ok := (TraceMessage{OtelPayload: []byte(`{"a":1}`)}).Encode(); ok {
		t.Fatal("empty headers must not be encoded")
	}
	if _, ok := (TraceMessage{Headers: headers}).Encode(); ok {
		t.Fatal("empty payload must not be encoded")
	}
}

func TestDecodeTraceMessageRejectsNonEnvelope(t *testing.T) {
	cases := map[string][]byte{
		"plain business payload":       []byte(`{"a":1}`),
		"headers only":                 []byte(`{"headers":{"traceparent":"x"}}`),
		"otel_payload without headers": []byte(`{"otel_payload":{"a":1}}`),
		"non-string headers":           []byte(`{"headers":{"a":1},"otel_payload":{"a":1}}`),
		"binary payload":               {0x00, 0x01, 0x02},
	}
	for name, payload := range cases {
		if msg, ok := DecodeTraceMessage(payload); ok {
			t.Fatalf("%s: DecodeTraceMessage = %+v, want false", name, msg)
		}
	}
}
