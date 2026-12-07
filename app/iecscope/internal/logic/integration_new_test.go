package logic

import (
	"context"
	"testing"

	"zero-service/app/iecscope/iecscope"
)

// TestIntegrationPointLevelAndFilters 覆盖点位级统计、设备分组、过滤条件与
// 降采样倒序分页，确保 SQL 过滤条件和游标边界在真实 TDengine 上闭环。
func TestIntegrationPointLevelAndFilters(t *testing.T) {
	svcCtx := newIntegrationContext(t)
	ctx := context.Background()

	stations, err := NewListStationsLogic(ctx, svcCtx).ListStations(&iecscope.ListStationsReq{})
	if err != nil || len(stations.GetItems()) == 0 {
		t.Fatalf("ListStations: %v, items=%d", err, len(stations.GetItems()))
	}
	station := stations.GetItems()[0].GetStationId()
	const (
		startTime = "2026-12-04 10:00:00"
		endTime   = "2026-12-04 12:30:00"
	)

	floatType := iecscope.PointType_POINT_TYPE_MEASURED_FLOAT
	floatPoints, err := NewListPointsLogic(ctx, svcCtx).ListPoints(&iecscope.ListPointsReq{
		Scope:     &iecscope.Scope{StationId: station},
		PointType: ptPtr(floatType),
		PageSize:  5,
	})
	if err != nil || len(floatPoints.GetPoints()) == 0 {
		t.Fatalf("ListPoints(float): %v, points=%d", err, len(floatPoints.GetPoints()))
	}
	floatIDs := make([]string, 0, len(floatPoints.GetPoints()))
	for _, point := range floatPoints.GetPoints() {
		floatIDs = append(floatIDs, point.GetPointId())
	}

	// 1) 点位级模拟量：每点位每窗口一行，point_count 恒为 1。
	analog, err := NewQueryPointAnalogStatsLogic(ctx, svcCtx).QueryPointAnalogStats(&iecscope.QueryPointAnalogStatsReq{
		Scope:     &iecscope.Scope{PointIds: floatIDs, StationId: station},
		PointType: ptPtr(floatType),
		StartTime: startTime,
		EndTime:   endTime,
		Interval:  "1h",
		PageSize:  200,
	})
	if err != nil {
		t.Fatalf("QueryPointAnalogStats: %v", err)
	}
	if len(analog.GetSamples()) != len(floatIDs)*3 {
		t.Fatalf("point analog samples = %d, want %d (points x 3 windows)", len(analog.GetSamples()), len(floatIDs)*3)
	}
	wanted := make(map[string]struct{}, len(floatIDs))
	for _, id := range floatIDs {
		wanted[id] = struct{}{}
	}
	for _, sample := range analog.GetSamples() {
		if _, ok := wanted[sample.GetPointId()]; !ok {
			t.Fatalf("unexpected point id %q", sample.GetPointId())
		}
		if sample.GetPointCount() != 1 || sample.GetSampleCount() == 0 {
			t.Fatalf("point-level sample invalid: %+v", sample)
		}
		if sample.GetAvg() < sample.GetMin() || sample.GetAvg() > sample.GetMax() {
			t.Fatalf("avg not within [min,max]: %+v", sample)
		}
	}

	// 2) 计数统计按分组维度：NONE/STATION/LINK/DEVICE/POINT 均能返回完整时间桶。
	for _, group := range []iecscope.EnergyGroup{
		iecscope.EnergyGroup_ENERGY_GROUP_NONE,
		iecscope.EnergyGroup_ENERGY_GROUP_STATION,
		iecscope.EnergyGroup_ENERGY_GROUP_LINK,
		iecscope.EnergyGroup_ENERGY_GROUP_DEVICE,
	} {
		res, err := NewQueryCountStatsLogic(ctx, svcCtx).QueryCountStats(&iecscope.QueryCountStatsReq{
			Scope:       &iecscope.Scope{StationId: station},
			PointType:   ptPtr(floatType),
			StartTime:   startTime,
			EndTime:     endTime,
			Granularity: iecscope.TimeGranularity_TIME_GRANULARITY_HOUR,
			GroupBy:     group,
		})
		if err != nil {
			t.Fatalf("QueryCountStats(%v): %v", group, err)
		}
		if len(res.GetSamples()) == 0 {
			t.Fatalf("QueryCountStats(%v) returned no samples", group)
		}
		for _, sample := range res.GetSamples() {
			if sample.GetBucket() == "" || sample.GetTs() == "" {
				t.Fatalf("QueryCountStats(%v) bucket/ts empty: %+v", group, sample)
			}
			if group == iecscope.EnergyGroup_ENERGY_GROUP_DEVICE && sample.GetDeviceId() == "" {
				t.Fatalf("device group sample without device id: %+v", sample)
			}
		}
	}

	pointCount, err := NewQueryCountStatsLogic(ctx, svcCtx).QueryCountStats(&iecscope.QueryCountStatsReq{
		Scope:       &iecscope.Scope{PointIds: floatIDs},
		PointType:   ptPtr(floatType),
		StartTime:   startTime,
		EndTime:     endTime,
		Granularity: iecscope.TimeGranularity_TIME_GRANULARITY_HOUR,
		GroupBy:     iecscope.EnergyGroup_ENERGY_GROUP_POINT,
	})
	if err != nil {
		t.Fatalf("QueryCountStats(POINT): %v", err)
	}
	if len(pointCount.GetSamples()) != len(floatIDs)*3 {
		t.Fatalf("point count samples = %d, want %d", len(pointCount.GetSamples()), len(floatIDs)*3)
	}

	// 3) 设备过滤：两类设备都存在，按 device_id 过滤后只能返回该设备。
	deviceStats, err := NewQueryAnalogStatsLogic(ctx, svcCtx).QueryAnalogStats(&iecscope.QueryAnalogStatsReq{
		Scope:     &iecscope.Scope{DeviceIds: []string{"device-analog-1"}},
		PointType: ptPtr(floatType),
		StartTime: startTime,
		EndTime:   endTime,
		Interval:  "1h",
		GroupBy:   iecscope.EnergyGroup_ENERGY_GROUP_DEVICE,
		PageSize:  50,
	})
	if err != nil {
		t.Fatalf("QueryAnalogStats(DEVICE): %v", err)
	}
	if len(deviceStats.GetSamples()) == 0 {
		t.Fatal("QueryAnalogStats(DEVICE) returned no samples for device-analog-1")
	}
	for _, sample := range deviceStats.GetSamples() {
		if sample.GetDeviceId() != "device-analog-1" || sample.GetBusinessType() == "" {
			t.Fatalf("device filter not applied: %+v", sample)
		}
	}

	// 4) 点位级累计量 + 聚合级设备分组。
	counterType := iecscope.PointType_POINT_TYPE_COUNTER
	counterPoints, err := NewListPointsLogic(ctx, svcCtx).ListPoints(&iecscope.ListPointsReq{
		Scope:     &iecscope.Scope{StationId: station},
		PointType: ptPtr(counterType),
		PageSize:  3,
	})
	if err != nil || len(counterPoints.GetPoints()) == 0 {
		t.Fatalf("ListPoints(counter): %v, points=%d", err, len(counterPoints.GetPoints()))
	}
	counterIDs := make([]string, 0, len(counterPoints.GetPoints()))
	for _, point := range counterPoints.GetPoints() {
		counterIDs = append(counterIDs, point.GetPointId())
	}
	consumption, err := NewQueryPointConsumptionLogic(ctx, svcCtx).QueryPointConsumption(&iecscope.QueryPointConsumptionReq{
		Scope:     &iecscope.Scope{PointIds: counterIDs},
		StartTime: "2026-12-04 10:00:00",
		EndTime:   "2026-12-04 11:00:00",
		Interval:  "1h",
		PageSize:  50,
	})
	if err != nil {
		t.Fatalf("QueryPointConsumption: %v", err)
	}
	if len(consumption.GetSamples()) != len(counterIDs) {
		t.Fatalf("point consumption samples = %d, want %d", len(consumption.GetSamples()), len(counterIDs))
	}
	for _, sample := range consumption.GetSamples() {
		if sample.GetPointCount() != 1 || sample.GetSampleCount() == 0 {
			t.Fatalf("point consumption sample invalid: %+v", sample)
		}
	}

	deviceConsumption, err := NewQueryConsumptionLogic(ctx, svcCtx).QueryConsumption(&iecscope.QueryConsumptionReq{
		Scope:     &iecscope.Scope{StationId: station},
		StartTime: "2026-12-04 10:00:00",
		EndTime:   "2026-12-04 11:00:00",
		Interval:  "1h",
		GroupBy:   iecscope.EnergyGroup_ENERGY_GROUP_DEVICE,
		PageSize:  50,
	})
	if err != nil {
		t.Fatalf("QueryConsumption(DEVICE): %v", err)
	}
	if len(deviceConsumption.GetSamples()) == 0 {
		t.Fatal("QueryConsumption(DEVICE) returned no samples")
	}
	for _, sample := range deviceConsumption.GetSamples() {
		if sample.GetDeviceId() == "" {
			t.Fatalf("device consumption sample without device id: %+v", sample)
		}
	}

	// 5) 降采样倒序分页：每页 1 个窗口，翻页结果必须与一次性正序查询完全一致，
	//    不能因游标边界把上一窗口截断成只有起点一条记录。
	seriesBase := &iecscope.QuerySeriesReq{
		PointId:   floatIDs[0],
		StartTime: startTime,
		EndTime:   endTime,
		PageSize:  100,
		Downsample: &iecscope.Downsample{
			Interval: "1h",
			Func:     iecscope.AggregateFunc_AGG_FUNC_COUNT,
		},
	}
	full, err := NewQuerySeriesLogic(ctx, svcCtx).QuerySeries(seriesBase)
	if err != nil {
		t.Fatalf("QuerySeries(full): %v", err)
	}
	if len(full.GetPoints()) != 3 {
		t.Fatalf("full downsample points = %d, want 3", len(full.GetPoints()))
	}
	expected := make(map[string]float64, len(full.GetPoints()))
	for _, point := range full.GetPoints() {
		expected[point.GetTs()] = point.GetValue()
	}

	pageToken := ""
	matched := 0
	for page := 0; page < 5; page++ {
		res, err := NewQuerySeriesLogic(ctx, svcCtx).QuerySeries(&iecscope.QuerySeriesReq{
			PointId:   floatIDs[0],
			StartTime: startTime,
			EndTime:   endTime,
			PageSize:  1,
			PageToken: pageToken,
			Desc:      true,
			Downsample: &iecscope.Downsample{
				Interval: "1h",
				Func:     iecscope.AggregateFunc_AGG_FUNC_COUNT,
			},
		})
		if err != nil {
			t.Fatalf("QuerySeries(page %d): %v", page, err)
		}
		for _, point := range res.GetPoints() {
			want, ok := expected[point.GetTs()]
			if !ok {
				t.Fatalf("unexpected paginated window %q", point.GetTs())
			}
			if point.GetValue() != want {
				t.Fatalf("window %q count = %v, want %v", point.GetTs(), point.GetValue(), want)
			}
			matched++
		}
		pageToken = res.GetNextPageToken()
		if pageToken == "" {
			break
		}
	}
	if matched != len(expected) {
		t.Fatalf("desc pagination matched %d windows, want %d", matched, len(expected))
	}
}
