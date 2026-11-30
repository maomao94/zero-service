package iec104

import (
	"context"

	"github.com/wendy512/go-iecp5/asdu"
	ztrace "github.com/zeromicro/go-zero/core/trace"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	oteltrace "go.opentelemetry.io/otel/trace"
)

var tracer = otel.Tracer(ztrace.TraceName)

type FrameTraceOptions struct {
	Host      string
	Port      int
	StationId string
}

// StartRecvSpan 从站推送帧到主站客户端，spanKind=Consumer。
func StartRecvSpan(ctx context.Context, packet *asdu.ASDU, opts FrameTraceOptions) (context.Context, oteltrace.Span) {
	ctx, span := tracer.Start(ctx, "iec104-recv-frame", oteltrace.WithSpanKind(oteltrace.SpanKindConsumer))
	span.SetAttributes(
		attribute.String("iec.station_id", opts.StationId),
		attribute.String("iec.host", opts.Host),
		attribute.Int("iec.port", opts.Port),
		attribute.Int("iec.type_id", int(packet.Type)),
		attribute.Int("iec.coa", int(packet.CommonAddr)),
	)
	return ctx, span
}

// StartForwardSpan 主站转发到下游客端，spanKind=Producer。
func StartForwardSpan(ctx context.Context) (context.Context, oteltrace.Span) {
	return tracer.Start(ctx, "iec104-forward-chunk", oteltrace.WithSpanKind(oteltrace.SpanKindProducer))
}

// TraceIdFromContext 返回 ctx 中的 OTel trace ID，仅用于日志关联。
// W3C 传播上下文由各通道传输层承载（Kafka record headers、gRPC metadata），
// ASDU 业务 JSON 不再携带传播头。
func TraceIdFromContext(ctx context.Context) string {
	return ztrace.TraceIDFromContext(ctx)
}
