package logic

import (
	"context"
	"testing"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"
)

// TestGetStorageStatsRejectsInvalidParams 校验非法参数在访问数据库前被拦截。
func TestGetStorageStatsRejectsInvalidParams(t *testing.T) {
	ctx := context.Background()
	logic := NewGetStorageStatsLogic(ctx, &svc.ServiceContext{})

	if _, err := logic.GetStorageStats(&iecscope.GetStorageStatsReq{Stable: "iec_single_point;drop"}); err == nil {
		t.Fatal("stable 含非法字符应返回错误")
	}
	if _, err := logic.GetStorageStats(&iecscope.GetStorageStatsReq{Stable: "1_stable"}); err == nil {
		t.Fatal("stable 以数字开头应返回错误")
	}
	if _, err := logic.GetStorageStats(&iecscope.GetStorageStatsReq{MetricsTimeoutMs: 10_000}); err == nil {
		t.Fatal("metricsTimeoutMs 超过上限应返回错误")
	}
}
