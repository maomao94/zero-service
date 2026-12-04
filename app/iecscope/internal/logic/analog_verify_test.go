package logic

import (
	"context"
	"testing"

	"zero-service/app/iecscope/iecscope"
)

func TestAnalogStatsPointCount(t *testing.T) {
	svcCtx := newIntegrationContext(t)
	l := NewQueryAnalogStatsLogic(context.Background(), svcCtx)

	res, err := l.QueryAnalogStats(&iecscope.QueryAnalogStatsReq{
		Scope:     &iecscope.Scope{StationId: "330KV"},
		PointType: pointTypePtr(iecscope.PointType_POINT_TYPE_MEASURED_FLOAT),
		StartTime: "2026-12-04 00:00:00",
		EndTime:   "2026-12-05 00:00:00",
		Interval:  "1h",
		GroupBy:   iecscope.EnergyGroup_ENERGY_GROUP_STATION,
		PageSize:  50,
	})
	if err != nil {
		t.Fatalf("analog stats: %v", err)
	}
	for _, s := range res.GetSamples() {
		t.Logf("ts=%s station=%s avg=%v max=%v min=%v sample_count=%d point_count=%d",
			s.GetTs(), s.GetStationId(), s.GetAvg(), s.GetMax(), s.GetMin(), s.GetSampleCount(), s.GetPointCount())
	}
	if len(res.GetSamples()) == 0 {
		t.Fatal("no samples")
	}
	for _, s := range res.GetSamples() {
		if s.GetPointCount() == 0 {
			t.Fatalf("point_count should be > 0 for station with data, ts=%s", s.GetTs())
		}
	}
}
