package logic

import (
	"context"
	"testing"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"
)

// TestStorageStatsLogicsRejectInvalidParams 校验非法参数在访问数据库前被拦截。
func TestStorageStatsLogicsRejectInvalidParams(t *testing.T) {
	ctx := context.Background()
	svcCtx := &svc.ServiceContext{}

	stableLogic := NewListStableStatsLogic(ctx, svcCtx)
	if _, err := stableLogic.ListStableStats(&iecscope.ListStableStatsReq{Stable: "iec_single_point;drop"}); err == nil {
		t.Fatal("stable 含非法字符应返回错误")
	}
	if _, err := stableLogic.ListStableStats(&iecscope.ListStableStatsReq{Stable: "1_stable"}); err == nil {
		t.Fatal("stable 以数字开头应返回错误")
	}

	metricsLogic := NewGetStableDataMetricsLogic(ctx, svcCtx)
	if _, err := metricsLogic.GetStableDataMetrics(&iecscope.GetStableDataMetricsReq{Stable: "iec_single_point;drop"}); err == nil {
		t.Fatal("数据指标 stable 含非法字符应返回错误")
	}
	if _, err := metricsLogic.GetStableDataMetrics(&iecscope.GetStableDataMetricsReq{MetricsTimeoutMs: 30_000}); err == nil {
		t.Fatal("metricsTimeoutMs 超过上限应返回错误")
	}
}
