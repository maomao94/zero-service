package logic

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"zero-service/app/iecscope/iecscope"
	"zero-service/common/dbx"
	"zero-service/common/iec104/rawpoint"
	"zero-service/common/tsdbx"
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
		StationId: station,
		PageSize:  5,
	})
	if err != nil || len(floatPoints.GetItems()) == 0 {
		t.Fatalf("ListPoints(float): %v, points=%d", err, len(floatPoints.GetItems()))
	}
	floatIDs := make([]string, 0, len(floatPoints.GetItems()))
	for _, point := range floatPoints.GetItems() {
		floatIDs = append(floatIDs, point.GetPointId())
	}

	// 1) 点位级模拟量：每点位每窗口一行，point_count 恒为 1。
	analog, err := NewQueryPointAnalogStatsLogic(ctx, svcCtx).QueryPointAnalogStats(&iecscope.QueryPointAnalogStatsReq{
		Scope:     &iecscope.Scope{PointIds: floatIDs, StationId: station},
		PointType: floatType,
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
			PointType:   floatType,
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
		PointType:   floatType,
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

	// 2.1) 月/年粒度使用自然时间单位窗口，汇总结果必须与小时粒度一致。
	countTotal := func(granularity iecscope.TimeGranularity) (int64, int) {
		res, err := NewQueryCountStatsLogic(ctx, svcCtx).QueryCountStats(&iecscope.QueryCountStatsReq{
			Scope:       &iecscope.Scope{StationId: station},
			PointType:   floatType,
			StartTime:   startTime,
			EndTime:     endTime,
			Granularity: granularity,
			GroupBy:     iecscope.EnergyGroup_ENERGY_GROUP_NONE,
		})
		if err != nil {
			t.Fatalf("QueryCountStats(%v): %v", granularity, err)
		}
		var total int64
		for _, sample := range res.GetSamples() {
			if sample.GetBucket() == "" || sample.GetTs() == "" {
				t.Fatalf("QueryCountStats(%v) bucket/ts empty: %+v", granularity, sample)
			}
			total += sample.GetCount()
		}
		return total, len(res.GetSamples())
	}
	hourTotal, _ := countTotal(iecscope.TimeGranularity_TIME_GRANULARITY_HOUR)
	monthTotal, monthBuckets := countTotal(iecscope.TimeGranularity_TIME_GRANULARITY_MONTH)
	yearTotal, yearBuckets := countTotal(iecscope.TimeGranularity_TIME_GRANULARITY_YEAR)
	if monthBuckets != 1 || yearBuckets != 1 {
		t.Fatalf("month/year buckets = %d/%d, want 1/1 for %s~%s", monthBuckets, yearBuckets, startTime, endTime)
	}
	if monthTotal != hourTotal || yearTotal != hourTotal {
		t.Fatalf("month/year count total = %d/%d, want hour total %d", monthTotal, yearTotal, hourTotal)
	}

	// 3) 设备过滤：两类设备都存在，按 device_id 过滤后只能返回该设备。
	deviceStats, err := NewQueryAnalogStatsLogic(ctx, svcCtx).QueryAnalogStats(&iecscope.QueryAnalogStatsReq{
		Scope:     &iecscope.Scope{DeviceIds: []string{"device-analog-1"}},
		PointType: floatType,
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
	counterPoints, err := NewListPointsLogic(ctx, svcCtx).ListPoints(&iecscope.ListPointsReq{
		StationId: station,
		PageSize:  3,
	})
	if err != nil || len(counterPoints.GetItems()) == 0 {
		t.Fatalf("ListPoints(counter): %v, points=%d", err, len(counterPoints.GetItems()))
	}
	counterIDs := make([]string, 0, len(counterPoints.GetItems()))
	for _, point := range counterPoints.GetItems() {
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
		PointType: floatType,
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
			PointType: floatType,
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

// TestIntegrationCountStatsCalendarBoundaries 验证自然日/月/年窗口按
// Asia/Shanghai 本地边界切分，而不是按 UTC 或服务器时区切分。
func TestIntegrationCountStatsCalendarBoundaries(t *testing.T) {
	svcCtx := newIntegrationContext(t)
	ctx := context.Background()

	schema, ok := rawpoint.SchemaOf(rawpoint.StableMeasuredValueFloat)
	if !ok {
		t.Fatal("rawpoint schema not found for iec_measured_value_float")
	}
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	station := "scope_boundary_" + suffix
	tableName := "mf_scope_boundary_" + suffix
	t.Cleanup(func() {
		_, _ = svcCtx.DB.ExecSQL(context.Background(), "DROP TABLE IF EXISTS iec104."+tableName)
	})

	writer, err := tsdbx.New(tsdbx.Config{
		Type:     string(tsdbx.TypeTDengine),
		DBName:   "iec104",
		TaosConf: dbx.TaosConf{DataSource: os.Getenv("IEC_SCOPE_TEST_DSN")},
	}, rawpoint.Schemas()...)
	if err != nil {
		t.Fatalf("new tsdb writer: %v", err)
	}

	tags := []any{
		station,
		"h_" + suffix,
		1,
		1,
		"p_" + suffix + "_1_1",
		"__unassigned__",
		"__unassigned__",
	}
	timestamps := []string{
		"2026-11-30 23:59:59",
		"2026-12-01 00:00:00",
		"2025-12-31 23:59:59",
		"2026-01-01 00:00:00",
		"2026-12-01 23:59:59",
		"2026-12-02 00:00:00",
	}
	points := make([]tsdbx.Point, 0, len(timestamps))
	for i, ts := range timestamps {
		values := make([]any, len(schema.Columns))
		for j, col := range schema.Columns {
			switch col.Name {
			case "ts":
				values[j] = ts
			case "ioa_value":
				values[j] = float64(i + 1)
			default:
				switch col.Kind {
				case tsdbx.KindString:
					values[j] = ""
				case tsdbx.KindInt:
					values[j] = 0
				case tsdbx.KindFloat:
					values[j] = 0.0
				case tsdbx.KindBool:
					values[j] = false
				default:
					t.Fatalf("unsupported schema column %s kind %s", col.Name, col.Kind)
				}
			}
		}
		points = append(points, tsdbx.Point{
			Stable: schema.Stable,
			Table:  tableName,
			Tags:   append([]any(nil), tags...),
			Values: values,
		})
	}
	if _, err := writer.Write(ctx, points); err != nil {
		_ = writer.Close()
		t.Fatalf("write boundary points: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close tsdb writer: %v", err)
	}

	assertBuckets := func(granularity iecscope.TimeGranularity, startTime, endTime string, want map[string]int64) {
		t.Helper()
		res, err := NewQueryCountStatsLogic(ctx, svcCtx).QueryCountStats(&iecscope.QueryCountStatsReq{
			Scope:       &iecscope.Scope{StationId: station},
			PointType:   iecscope.PointType_POINT_TYPE_MEASURED_FLOAT,
			StartTime:   startTime,
			EndTime:     endTime,
			Granularity: granularity,
			GroupBy:     iecscope.EnergyGroup_ENERGY_GROUP_NONE,
		})
		if err != nil {
			t.Fatalf("QueryCountStats(%v, %s~%s): %v", granularity, startTime, endTime, err)
		}
		got := make(map[string]int64, len(res.GetSamples()))
		for _, sample := range res.GetSamples() {
			got[sample.GetBucket()] = sample.GetCount()
		}
		if len(got) != len(want) {
			t.Fatalf("QueryCountStats(%v, %s~%s) buckets = %v, want %v",
				granularity, startTime, endTime, got, want)
		}
		for bucket, count := range want {
			if got[bucket] != count {
				t.Fatalf("QueryCountStats(%v, %s~%s) bucket %s count = %d, want %d",
					granularity, startTime, endTime, bucket, got[bucket], count)
			}
		}
	}

	assertBuckets(
		iecscope.TimeGranularity_TIME_GRANULARITY_MONTH,
		"2026-11-30 23:59:59",
		"2026-12-01 00:00:00",
		map[string]int64{"2026-11": 1, "2026-12": 1},
	)
	assertBuckets(
		iecscope.TimeGranularity_TIME_GRANULARITY_YEAR,
		"2025-12-31 23:59:59",
		"2026-01-01 00:00:00",
		map[string]int64{"2025": 1, "2026": 1},
	)
	assertBuckets(
		iecscope.TimeGranularity_TIME_GRANULARITY_DAY,
		"2026-12-01 23:59:59",
		"2026-12-02 00:00:00",
		map[string]int64{"2026-12-01": 1, "2026-12-02": 1},
	)
}
