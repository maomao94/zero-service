package iec104

import (
	"context"
	"testing"

	oteltrace "go.opentelemetry.io/otel/trace"
)

// TestTraceIdFromContext 校验从 ctx 提取的 traceId 与 SpanContext 一致。
// 传播头已从 ASDU 业务 JSON 移除，这里只保证 traceId 日志关联字段仍然可用。
func TestTraceIdFromContext(t *testing.T) {
	traceID := oteltrace.TraceID{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}
	spanID := oteltrace.SpanID{17, 18, 19, 20, 21, 22, 23, 24}
	ctx := oteltrace.ContextWithSpanContext(context.Background(), oteltrace.NewSpanContext(oteltrace.SpanContextConfig{
		TraceID:    traceID,
		SpanID:     spanID,
		TraceFlags: oteltrace.FlagsSampled,
	}))

	if got := TraceIdFromContext(ctx); got != "0102030405060708090a0b0c0d0e0f10" {
		t.Fatalf("unexpected traceId: %q", got)
	}
}
