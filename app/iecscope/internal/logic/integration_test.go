package logic

import (
	"context"
	"os"
	"testing"
	"time"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/config"
	"zero-service/app/iecscope/internal/svc"
	"zero-service/common/carbonx"
	"zero-service/common/dbx"
	"zero-service/common/gormx"
	"zero-service/common/iec104/util"
	"zero-service/common/tsdbx"
	"zero-service/model"
)

// newIntegrationContext 创建连接真实 TDengine 与关系库的测试上下文。
// 需同时设置 IEC_SCOPE_TEST_DSN 与 IEC_SCOPE_TEST_RELATION_DSN，CI 默认跳过。
func newIntegrationContext(t *testing.T) *svc.ServiceContext {
	t.Helper()
	dsn := os.Getenv("IEC_SCOPE_TEST_DSN")
	if dsn == "" {
		t.Skip("IEC_SCOPE_TEST_DSN 未设置，跳过集成测试")
	}
	relationDSN := os.Getenv("IEC_SCOPE_TEST_RELATION_DSN")
	if relationDSN == "" {
		t.Skip("IEC_SCOPE_TEST_RELATION_DSN 未设置，跳过集成测试")
	}
	db, err := tsdbx.NewDB(tsdbx.Config{
		Type:     string(tsdbx.TypeTDengine),
		DBName:   "iec104",
		TaosConf: dbx.TaosConf{DataSource: dsn},
	})
	if err != nil {
		t.Fatalf("new db: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	relationDB := gormx.MustOpenWithConf(gormx.Config{DataSource: relationDSN})
	relationDB.MustAutoMigrate(&model.IecDevice{}, &model.IecDevicePointMapping{}, &model.IecBusinessType{}, &model.IecLink{})
	t.Cleanup(func() {
		if sqlDB, err := relationDB.DB.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	return &svc.ServiceContext{
		Config:                  config.Config{Tsdb: tsdbx.Config{DBName: "iec104"}, RawQueryEnabled: true},
		DB:                      db,
		RelationDB:              relationDB,
		BusinessTypeStore:       model.NewBusinessTypeStore(relationDB),
		DevicePointMappingStore: model.NewDevicePointMappingStore(relationDB),
		IecLinkStore:            model.NewIecLinkStore(relationDB),
		IecDeviceStore:          model.NewIecDeviceStore(relationDB),
	}
}

// TestIntegrationQueries 对真实 TDengine 跑一遍全部查询接口。
func TestIntegrationQueries(t *testing.T) {
	svcCtx := newIntegrationContext(t)
	ctx := context.Background()

	stations, err := NewListStationsLogic(ctx, svcCtx).ListStations(&iecscope.ListStationsReq{})
	if err != nil {
		t.Fatalf("ListStations: %v", err)
	}
	if len(stations.GetItems()) == 0 {
		t.Skip("时序库没有站点数据")
	}
	station := stations.GetItems()[0]
	t.Logf("station=%s links=%d points=%d",
		station.GetStationId(), station.GetLinkCount(), station.GetPointCount())

	links, err := NewListLinksLogic(ctx, svcCtx).ListLinks(&iecscope.ListLinksReq{StationId: station.GetStationId()})
	if err != nil {
		t.Fatalf("ListLinks: %v", err)
	}
	if len(links.GetItems()) == 0 {
		t.Skip("站点下没有装置")
	}
	link := links.GetItems()[0]
	t.Logf("link=%s points=%d", link.GetLinkKey(), link.GetPointCount())

	points, err := NewListPointsLogic(ctx, svcCtx).ListPoints(&iecscope.ListPointsReq{
		StationId: station.GetStationId(),
		PageSize:  20,
	})
	if err != nil {
		t.Fatalf("ListPoints: %v", err)
	}
	if len(points.GetItems()) == 0 {
		t.Skip("站点下没有点位")
	}
	first := points.GetItems()[0]
	floatPt := iecscope.PointType_POINT_TYPE_MEASURED_FLOAT
	t.Logf("point=%s", first.GetPointId())

	latest, err := NewQueryLatestLogic(ctx, svcCtx).QueryLatest(&iecscope.QueryLatestReq{
		Scope: &iecscope.Scope{
			PointIds: []string{first.GetPointId()},
		},
		PointType: floatPt,
	})
	if err != nil {
		t.Fatalf("QueryLatest: %v", err)
	}
	if len(latest.GetItems()) != 1 {
		t.Fatalf("QueryLatest items=%d, want 1", len(latest.GetItems()))
	}
	latestRecord := latest.GetItems()[0].GetRecord()
	t.Logf("latest found=%v ts=%s body=%T", latestRecord != nil, latestRecord.GetTs(), latestRecord.GetBody())

	now := time.Now()
	start := carbonx.FormatDateTime(now.Add(-24 * time.Hour))
	end := carbonx.FormatDateTime(now)

	series, err := NewQuerySeriesLogic(ctx, svcCtx).QuerySeries(&iecscope.QuerySeriesReq{
		PointType: floatPt,
		PointId:   first.GetPointId(),
		StartTime: start,
		EndTime:   end,
		PageSize:  10,
	})
	if err != nil {
		t.Fatalf("QuerySeries: %v", err)
	}
	t.Logf("series points=%d", len(series.GetPoints()))

	records, err := NewQueryRecordsLogic(ctx, svcCtx).QueryRecords(&iecscope.QueryRecordsReq{
		PointType: floatPt,
		PointIds:  []string{first.GetPointId()},
		StartTime: start,
		EndTime:   end,
		PageSize:  10,
	})
	if err != nil {
		t.Fatalf("QueryRecords: %v", err)
	}
	t.Logf("records=%d", len(records.GetRecords()))

	typeStats, err := NewQueryTypeStatsLogic(ctx, svcCtx).QueryTypeStats(&iecscope.QueryTypeStatsReq{
		Scope:     &iecscope.Scope{StationId: station.GetStationId()},
		StartTime: start,
		EndTime:   end,
	})
	if err != nil {
		t.Fatalf("QueryTypeStats: %v", err)
	}
	t.Logf("type stats=%d", len(typeStats.GetItems()))

	pointStats, err := NewQueryPointStatsLogic(ctx, svcCtx).QueryPointStats(&iecscope.QueryPointStatsReq{
		Scope:     &iecscope.Scope{StationId: station.GetStationId()},
		PointType: floatPt,
		StartTime: start,
		EndTime:   end,
		PageSize:  5,
	})
	if err != nil {
		t.Fatalf("QueryPointStats: %v", err)
	}
	t.Logf("point stats=%d", len(pointStats.GetItems()))

	analog, err := NewQueryAnalogStatsLogic(ctx, svcCtx).QueryAnalogStats(&iecscope.QueryAnalogStatsReq{
		Scope:     &iecscope.Scope{StationId: station.GetStationId()},
		PointType: iecscope.PointType_POINT_TYPE_MEASURED_FLOAT,
		StartTime: start,
		EndTime:   end,
		Interval:  "1h",
		GroupBy:   iecscope.EnergyGroup_ENERGY_GROUP_STATION,
		PageSize:  10,
	})
	if err != nil {
		t.Fatalf("QueryAnalogStats: %v", err)
	}
	t.Logf("analog samples=%d", len(analog.GetSamples()))

	countStats, err := NewQueryCountStatsLogic(ctx, svcCtx).QueryCountStats(&iecscope.QueryCountStatsReq{
		Scope:       &iecscope.Scope{StationId: station.GetStationId()},
		PointType:   iecscope.PointType_POINT_TYPE_MEASURED_FLOAT,
		StartTime:   start,
		EndTime:     end,
		Granularity: iecscope.TimeGranularity_TIME_GRANULARITY_DAY,
		GroupBy:     iecscope.EnergyGroup_ENERGY_GROUP_STATION,
	})
	if err != nil {
		t.Fatalf("QueryCountStats: %v", err)
	}
	t.Logf("count stats samples=%d", len(countStats.GetSamples()))

	countNone, err := NewQueryCountStatsLogic(ctx, svcCtx).QueryCountStats(&iecscope.QueryCountStatsReq{
		Scope:       &iecscope.Scope{StationId: station.GetStationId()},
		PointType:   iecscope.PointType_POINT_TYPE_MEASURED_FLOAT,
		StartTime:   start,
		EndTime:     end,
		Granularity: iecscope.TimeGranularity_TIME_GRANULARITY_HOUR,
		GroupBy:     iecscope.EnergyGroup_ENERGY_GROUP_NONE,
	})
	if err != nil {
		t.Fatalf("QueryCountStats none: %v", err)
	}
	t.Logf("count stats none samples=%d", len(countNone.GetSamples()))

	// 单点（BOOL 主值）降采样：验证 BOOL 会 CAST 成数值聚合
	singlePoints, err := NewListPointsLogic(ctx, svcCtx).ListPoints(&iecscope.ListPointsReq{
		StationId: station.GetStationId(),
		PageSize:  1,
	})
	if err != nil {
		t.Fatalf("ListPoints single: %v", err)
	}
	if len(singlePoints.GetItems()) > 0 {
		singlePointID := singlePoints.GetItems()[0].GetPointId()
		singleInfo, singleFound, singleErr := resolvePointInfo(ctx, svcCtx.DB, singlePointID)
		if singleErr != nil {
			t.Fatalf("resolve single point type: %v", singleErr)
		}
		if singleFound {
			singleDownsample, err := NewQuerySeriesLogic(ctx, svcCtx).QuerySeries(&iecscope.QuerySeriesReq{
				PointType: singleInfo.pointType,
				PointId:   singlePointID,
				StartTime: start,
				EndTime:   end,
				PageSize:  10,
				Downsample: &iecscope.Downsample{
					Interval: "1h",
					Func:     iecscope.AggregateFunc_AGG_FUNC_AVG,
				},
			})
			if err != nil {
				t.Fatalf("QuerySeries single downsample: %v", err)
			}
			t.Logf("single downsample points=%d", len(singleDownsample.GetPoints()))
		}
	}

	// 第二页点位管理（常规分页）
	if points.GetTotal() > 20 {
		secondPage, err := NewListPointsLogic(ctx, svcCtx).ListPoints(&iecscope.ListPointsReq{
			StationId: station.GetStationId(),
			PageSize:  20,
			PageNum:   2,
		})
		if err != nil {
			t.Fatalf("ListPoints page2: %v", err)
		}
		if len(secondPage.GetItems()) == 0 {
			t.Fatal("ListPoints page2 empty")
		}
		if secondPage.GetItems()[0].GetPointId() == first.GetPointId() {
			t.Fatal("ListPoints page2 repeated first page point")
		}
		t.Logf("points page2=%d", len(secondPage.GetItems()))
	}

	// 按装置取最新快照
	latestByLink, err := NewQueryLatestLogic(ctx, svcCtx).QueryLatest(&iecscope.QueryLatestReq{
		Scope:     &iecscope.Scope{LinkIds: []string{util.LinkIDFromKey(link.GetLinkKey())}},
		PointType: floatPt,
		PageSize:  5,
	})
	if err != nil {
		t.Fatalf("QueryLatest by link: %v", err)
	}
	t.Logf("latest by link=%d", len(latestByLink.GetItems()))

	// 短浮点点位：降采样曲线 + 按数据量排序 + 断流排序 + 按装置能效
	floatPoints, err := NewListPointsLogic(ctx, svcCtx).ListPoints(&iecscope.ListPointsReq{
		StationId: station.GetStationId(),
		PageSize:  1,
	})
	if err != nil {
		t.Fatalf("ListPoints float: %v", err)
	}
	if len(floatPoints.GetItems()) > 0 {
		floatPoint := floatPoints.GetItems()[0]
		downsampled, err := NewQuerySeriesLogic(ctx, svcCtx).QuerySeries(&iecscope.QuerySeriesReq{
			PointType: floatPt,
			PointId:   floatPoint.GetPointId(),
			StartTime: start,
			EndTime:   end,
			PageSize:  10,
			Downsample: &iecscope.Downsample{
				Interval: "1h",
				Func:     iecscope.AggregateFunc_AGG_FUNC_AVG,
			},
		})
		if err != nil {
			t.Fatalf("QuerySeries downsample: %v", err)
		}
		t.Logf("downsample points=%d", len(downsampled.GetPoints()))
	}

	top, err := NewQueryPointStatsLogic(ctx, svcCtx).QueryPointStats(&iecscope.QueryPointStatsReq{
		Scope:     &iecscope.Scope{StationId: station.GetStationId()},
		PointType: floatPt,
		StartTime: start,
		EndTime:   end,
		Order:     iecscope.PointStatsOrder_POINT_STATS_ORDER_DATA_COUNT_DESC,
		PageSize:  3,
	})
	if err != nil {
		t.Fatalf("QueryPointStats top: %v", err)
	}
	t.Logf("top points=%d", len(top.GetItems()))

	stale, err := NewQueryPointStatsLogic(ctx, svcCtx).QueryPointStats(&iecscope.QueryPointStatsReq{
		Scope:        &iecscope.Scope{StationId: station.GetStationId()},
		PointType:    floatPt,
		StartTime:    start,
		EndTime:      end,
		LastTsBefore: end,
		Order:        iecscope.PointStatsOrder_POINT_STATS_ORDER_LAST_TS_ASC,
		PageSize:     3,
	})
	if err != nil {
		t.Fatalf("QueryPointStats stale: %v", err)
	}
	t.Logf("stale points=%d", len(stale.GetItems()))

	analogByLink, err := NewQueryAnalogStatsLogic(ctx, svcCtx).QueryAnalogStats(&iecscope.QueryAnalogStatsReq{
		Scope:     &iecscope.Scope{StationId: station.GetStationId()},
		PointType: iecscope.PointType_POINT_TYPE_MEASURED_FLOAT,
		StartTime: start,
		EndTime:   end,
		Interval:  "24h",
		GroupBy:   iecscope.EnergyGroup_ENERGY_GROUP_LINK,
		PageSize:  10,
	})
	if err != nil {
		t.Fatalf("QueryAnalogStats by link: %v", err)
	}
	t.Logf("analog by link samples=%d", len(analogByLink.GetSamples()))

	// 累计量统计：表可能为空，只校验查询路径
	consumption, err := NewQueryConsumptionLogic(ctx, svcCtx).QueryConsumption(&iecscope.QueryConsumptionReq{
		Scope:     &iecscope.Scope{StationId: station.GetStationId()},
		StartTime: start,
		EndTime:   end,
		Interval:  "1h",
		GroupBy:   iecscope.EnergyGroup_ENERGY_GROUP_NONE,
		PageSize:  10,
	})
	if err != nil {
		t.Fatalf("QueryConsumption: %v", err)
	}
	t.Logf("consumption samples=%d", len(consumption.GetSamples()))

	// 活跃点位/数据量/首末时间已从目录接口移除（依赖 TDengine 全表扫描），不再断言。

	raw, err := NewQueryRawLogic(ctx, svcCtx).QueryRaw(&iecscope.QueryRawReq{
		Sql:     "SELECT COUNT(*) AS point_count FROM iec104.iec_single_point",
		MaxRows: 10,
	})
	if err != nil {
		t.Fatalf("QueryRaw: %v", err)
	}
	if len(raw.GetRows()) != 1 || len(raw.GetColumns()) != 1 {
		t.Fatalf("QueryRaw rows=%d columns=%d", len(raw.GetRows()), len(raw.GetColumns()))
	}
	if raw.GetColumns()[0].GetType() != iecscope.RawColumnType_RAW_COLUMN_TYPE_BIGINT {
		t.Fatalf("QueryRaw column type = %v", raw.GetColumns()[0].GetType())
	}
	t.Logf("raw columns=%v rows=%v elapsed=%dms", raw.GetColumns(), raw.GetRows(), raw.GetElapsedMs())

	dict, err := NewGetDataDictionaryLogic(ctx, svcCtx).GetDataDictionary(&iecscope.GetDataDictionaryReq{})
	if err != nil {
		t.Fatalf("GetDataDictionary: %v", err)
	}
	if len(dict.GetCategories()) == 0 {
		t.Fatalf("GetDataDictionary categories=%d", len(dict.GetCategories()))
	}
	t.Logf("dictionary categories=%d", len(dict.GetCategories()))
}
