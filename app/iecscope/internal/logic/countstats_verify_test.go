package logic

import (
	"context"
	"testing"

	"zero-service/app/iecscope/iecscope"
)

func TestCountStatsBucketsAndZeroFill(t *testing.T) {
	svcCtx := newIntegrationContext(t)
	l := NewQueryCountStatsLogic(context.Background(), svcCtx)

	// 年粒度：跨 2024~2026，验证桶标签格式化 + 无数据桶补零。
	res, err := l.QueryCountStats(&iecscope.QueryCountStatsReq{
		Scope:       &iecscope.Scope{StationId: "330KV"},
		PointType:   pointTypePtr(iecscope.PointType_POINT_TYPE_MEASURED_FLOAT),
		StartTime:   "2024-01-01 00:00:00",
		EndTime:     "2026-12-31 23:59:59",
		Granularity: iecscope.TimeGranularity_TIME_GRANULARITY_YEAR,
		GroupBy:     iecscope.EnergyGroup_ENERGY_GROUP_NONE,
		PageSize:    100,
	})
	if err != nil {
		t.Fatalf("year count stats: %v", err)
	}
	for _, s := range res.GetSamples() {
		t.Logf("YEAR ts=%s bucket=%s count=%d", s.GetTs(), s.GetBucket(), s.GetCount())
	}
	if len(res.GetSamples()) != 3 {
		t.Fatalf("year buckets = %d, want 3 (2024/2025/2026)", len(res.GetSamples()))
	}
	if res.GetSamples()[0].GetBucket() != "2024" || res.GetSamples()[1].GetBucket() != "2025" || res.GetSamples()[2].GetBucket() != "2026" {
		t.Fatalf("year bucket labels = %q,%q,%q", res.GetSamples()[0].GetBucket(), res.GetSamples()[1].GetBucket(), res.GetSamples()[2].GetBucket())
	}
	if res.GetSamples()[0].GetCount() != 0 || res.GetSamples()[1].GetCount() != 0 {
		t.Fatalf("2024/2025 should be zero-filled: %d,%d", res.GetSamples()[0].GetCount(), res.GetSamples()[1].GetCount())
	}
	if res.GetSamples()[2].GetCount() == 0 {
		t.Fatalf("2026 should have data, got 0")
	}

	// 月粒度：跨 2026-11 ~ 2026-12，验证月标签。
	resMonth, err := l.QueryCountStats(&iecscope.QueryCountStatsReq{
		Scope:       &iecscope.Scope{StationId: "330KV"},
		PointType:   pointTypePtr(iecscope.PointType_POINT_TYPE_MEASURED_FLOAT),
		StartTime:   "2026-11-01 00:00:00",
		EndTime:     "2026-12-31 23:59:59",
		Granularity: iecscope.TimeGranularity_TIME_GRANULARITY_MONTH,
		GroupBy:     iecscope.EnergyGroup_ENERGY_GROUP_NONE,
		PageSize:    100,
	})
	if err != nil {
		t.Fatalf("month count stats: %v", err)
	}
	for _, s := range resMonth.GetSamples() {
		t.Logf("MONTH ts=%s bucket=%s count=%d", s.GetTs(), s.GetBucket(), s.GetCount())
	}
	if len(resMonth.GetSamples()) != 2 {
		t.Fatalf("month buckets = %d, want 2 (2026-11/2026-12)", len(resMonth.GetSamples()))
	}
	if resMonth.GetSamples()[0].GetBucket() != "2026-11" || resMonth.GetSamples()[1].GetBucket() != "2026-12" {
		t.Fatalf("month labels = %q,%q", resMonth.GetSamples()[0].GetBucket(), resMonth.GetSamples()[1].GetBucket())
	}
	if resMonth.GetSamples()[0].GetCount() != 0 {
		t.Fatalf("2026-11 should be zero-filled, got %d", resMonth.GetSamples()[0].GetCount())
	}
	if resMonth.GetSamples()[1].GetCount() == 0 {
		t.Fatalf("2026-12 should have data")
	}
}
