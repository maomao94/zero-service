package logic

import (
	"context"
	"testing"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"
)

// TestQuerySinglePointAlarmCountStatsValidations 校验单点告警计数统计在访问数据库前完成参数校验。
func TestQuerySinglePointAlarmCountStatsValidations(t *testing.T) {
	ctx := context.Background()
	svcCtx := &svc.ServiceContext{}
	l := NewQuerySinglePointAlarmCountStatsLogic(ctx, svcCtx)

	if _, err := l.QuerySinglePointAlarmCountStats(&iecscope.QuerySinglePointAlarmCountStatsReq{}); err == nil {
		t.Fatal("缺少起止时间应返回错误")
	}
	if _, err := l.QuerySinglePointAlarmCountStats(&iecscope.QuerySinglePointAlarmCountStatsReq{
		StartTime:   "2026-12-30 00:00:00",
		EndTime:     "2026-12-31 00:00:00",
		Granularity: TimeGranularity_TIME_GRANULARITY_DAY,
		GroupBy:     EnergyGroup_ENERGY_GROUP_POINT,
	}); err == nil {
		t.Fatal("按点位分组缺少 pointIds 应返回错误")
	}
	if _, err := l.QuerySinglePointAlarmCountStats(&iecscope.QuerySinglePointAlarmCountStatsReq{
		StartTime:   "2026-12-30 00:00:00",
		EndTime:     "2026-12-31 00:00:00",
		Granularity: 99,
	}); err == nil {
		t.Fatal("非法 granularity 应返回错误")
	}
	if _, err := l.QuerySinglePointAlarmCountStats(&iecscope.QuerySinglePointAlarmCountStatsReq{
		StartTime:   "2026-12-30 00:00:00",
		EndTime:     "2026-12-31 00:00:00",
		Granularity: TimeGranularity_TIME_GRANULARITY_DAY,
		GroupBy:     99,
	}); err == nil {
		t.Fatal("非法 groupBy 应返回错误")
	}
}
