package logic

import (
	"context"
	"testing"

	"zero-service/app/iecscope/iecscope"
)

// TestCompleteCoverage 完整覆盖所有接口，确保 SQL 条件闭环且逻辑正确。
// 连接 1.213 时序库进行实际测试。
func TestCompleteCoverage(t *testing.T) {
	svcCtx := newIntegrationContext(t)
	ctx := context.Background()

	// ========== 目录与字典接口 ==========

	// 1. ListStations - 站点目录
	t.Run("ListStations", func(t *testing.T) {
		stations, err := NewListStationsLogic(ctx, svcCtx).ListStations(&iecscope.ListStationsReq{})
		if err != nil {
			t.Fatalf("ListStations failed: %v", err)
		}
		if len(stations.GetItems()) == 0 {
			t.Skip("时序库没有站点数据")
		}
		for _, station := range stations.GetItems() {
			if station.GetStationId() == "" {
				t.Fatal("站点 ID 为空")
			}
			if station.GetLinkCount() < 0 || station.GetPointCount() < 0 {
				t.Fatalf("站点统计数据异常: %+v", station)
			}
		}
		t.Logf("✓ 站点数: %d", len(stations.GetItems()))
	})

	// 2. ListStations - 按站点 ID 精确过滤
	t.Run("ListStations_Filter", func(t *testing.T) {
		allStations, _ := NewListStationsLogic(ctx, svcCtx).ListStations(&iecscope.ListStationsReq{})
		if len(allStations.GetItems()) == 0 {
			t.Skip("无站点数据")
		}
		targetStation := allStations.GetItems()[0].GetStationId()

		filtered, err := NewListStationsLogic(ctx, svcCtx).ListStations(&iecscope.ListStationsReq{
			StationId: targetStation,
		})
		if err != nil {
			t.Fatalf("ListStations(filter) failed: %v", err)
		}
		if len(filtered.GetItems()) != 1 {
			t.Fatalf("过滤后应只有 1 个站点，实际 %d", len(filtered.GetItems()))
		}
		if filtered.GetItems()[0].GetStationId() != targetStation {
			t.Fatal("过滤结果不匹配")
		}
		t.Logf("✓ 站点过滤: %s", targetStation)
	})

	// 3. ListLinks - 装置目录
	t.Run("ListLinks", func(t *testing.T) {
		stations, _ := NewListStationsLogic(ctx, svcCtx).ListStations(&iecscope.ListStationsReq{})
		if len(stations.GetItems()) == 0 {
			t.Skip("无站点数据")
		}
		stationID := stations.GetItems()[0].GetStationId()

		links, err := NewListLinksLogic(ctx, svcCtx).ListLinks(&iecscope.ListLinksReq{
			StationId: stationID,
		})
		if err != nil {
			t.Fatalf("ListLinks failed: %v", err)
		}
		if len(links.GetItems()) == 0 {
			t.Skip("站点下没有装置")
		}
		for _, link := range links.GetItems() {
			if link.GetLinkKey() == "" || link.GetLinkId() == "" {
				t.Fatal("装置 key/id 为空")
			}
			if link.GetStationId() != stationID {
				t.Fatalf("装置站点 ID 不匹配: want %s, got %s", stationID, link.GetStationId())
			}
		}
		t.Logf("✓ 装置数: %d", len(links.GetItems()))
	})

	// 4. ListLinks - 按 link_key 精确过滤
	t.Run("ListLinks_Filter", func(t *testing.T) {
		allLinks, _ := NewListLinksLogic(ctx, svcCtx).ListLinks(&iecscope.ListLinksReq{})
		if len(allLinks.GetItems()) == 0 {
			t.Skip("无装置数据")
		}
		targetLinkKey := allLinks.GetItems()[0].GetLinkKey()

		filtered, err := NewListLinksLogic(ctx, svcCtx).ListLinks(&iecscope.ListLinksReq{
			LinkKey: targetLinkKey,
		})
		if err != nil {
			t.Fatalf("ListLinks(filter) failed: %v", err)
		}
		if len(filtered.GetItems()) != 1 {
			t.Fatalf("过滤后应只有 1 个装置，实际 %d", len(filtered.GetItems()))
		}
		if filtered.GetItems()[0].GetLinkKey() != targetLinkKey {
			t.Fatal("过滤结果不匹配")
		}
		t.Logf("✓ 装置过滤: %s", targetLinkKey)
	})

	// 5. ListPoints - 点位管理（关键字搜索、设备过滤、业务类型过滤）
	t.Run("ListPoints_AllFilters", func(t *testing.T) {
		stations, _ := NewListStationsLogic(ctx, svcCtx).ListStations(&iecscope.ListStationsReq{})
		if len(stations.GetItems()) == 0 {
			t.Skip("无站点数据")
		}
		stationID := stations.GetItems()[0].GetStationId()

		// 基础查询
		points, err := NewListPointsLogic(ctx, svcCtx).ListPoints(&iecscope.ListPointsReq{
			StationId: stationID,
			PageSize:  10,
			PageNum:   1,
		})
		if err != nil {
			t.Fatalf("ListPoints failed: %v", err)
		}
		if len(points.GetItems()) == 0 {
			t.Skip("站点下没有点位")
		}
		t.Logf("✓ 点位总数: %d", points.GetTotal())

		// 关键字搜索
		if len(points.GetItems()) > 0 {
			firstPoint := points.GetItems()[0]
			keyword := firstPoint.GetPointId()[:10] // 取前 10 个字符作为关键字

			searched, err := NewListPointsLogic(ctx, svcCtx).ListPoints(&iecscope.ListPointsReq{
				StationId: stationID,
				Keyword:   keyword,
				PageSize:  10,
			})
			if err != nil {
				t.Fatalf("ListPoints(keyword) failed: %v", err)
			}
			t.Logf("✓ 关键字搜索 '%s': %d 条", keyword, searched.GetTotal())
		}

		// 设备 ID 过滤
		if len(points.GetItems()) > 0 && points.GetItems()[0].GetDeviceId() != "" {
			deviceID := points.GetItems()[0].GetDeviceId()

			filtered, err := NewListPointsLogic(ctx, svcCtx).ListPoints(&iecscope.ListPointsReq{
				StationId: stationID,
				DeviceId:  deviceID,
				PageSize:  10,
			})
			if err != nil {
				t.Fatalf("ListPoints(device) failed: %v", err)
			}
			if len(filtered.GetItems()) == 0 {
				t.Fatal("设备过滤后无结果")
			}
			for _, point := range filtered.GetItems() {
				if point.GetDeviceId() != deviceID {
					t.Fatalf("设备 ID 过滤失败: want %s, got %s", deviceID, point.GetDeviceId())
				}
			}
			t.Logf("✓ 设备过滤 '%s': %d 条", deviceID, filtered.GetTotal())
		}

		// 装置（链路）多选过滤
		if len(points.GetItems()) > 0 && points.GetItems()[0].GetLinkId() != "" {
			linkID := points.GetItems()[0].GetLinkId()

			filtered, err := NewListPointsLogic(ctx, svcCtx).ListPoints(&iecscope.ListPointsReq{
				StationId: stationID,
				LinkIds:   []string{linkID},
				PageSize:  10,
			})
			if err != nil {
				t.Fatalf("ListPoints(link_ids) failed: %v", err)
			}
			if len(filtered.GetItems()) == 0 {
				t.Fatal("装置过滤后无结果")
			}
			for _, point := range filtered.GetItems() {
				if point.GetLinkId() != linkID {
					t.Fatalf("装置过滤失败: want %s, got %s", linkID, point.GetLinkId())
				}
			}
			t.Logf("✓ 装置过滤 '%s': %d 条", linkID, filtered.GetTotal())
		}

		// 业务类型过滤
		if len(points.GetItems()) > 0 && points.GetItems()[0].GetBusinessType() != "" {
			businessType := points.GetItems()[0].GetBusinessType()

			filtered, err := NewListPointsLogic(ctx, svcCtx).ListPoints(&iecscope.ListPointsReq{
				StationId:    stationID,
				BusinessType: businessType,
				PageSize:     10,
			})
			if err != nil {
				t.Fatalf("ListPoints(business_type) failed: %v", err)
			}
			if len(filtered.GetItems()) == 0 {
				t.Fatal("业务类型过滤后无结果")
			}
			for _, point := range filtered.GetItems() {
				if point.GetBusinessType() != businessType {
					t.Fatalf("业务类型过滤失败: want %s, got %s", businessType, point.GetBusinessType())
				}
			}
			t.Logf("✓ 业务类型过滤 '%s': %d 条", businessType, filtered.GetTotal())
		}
	})

	// 6. ListBusinessTypes - 业务类型字典
	t.Run("ListBusinessTypes", func(t *testing.T) {
		types, err := NewListBusinessTypesLogic(ctx, svcCtx).ListBusinessTypes(&iecscope.ListBusinessTypesReq{})
		if err != nil {
			t.Fatalf("ListBusinessTypes failed: %v", err)
		}
		if len(types.GetItems()) == 0 {
			t.Skip("无业务类型数据")
		}
		for _, item := range types.GetItems() {
			if item.GetCode() == "" || item.GetName() == "" {
				t.Fatalf("业务类型字段为空: %+v", item)
			}
			// 默认只返回启用的
			if !item.GetEnabled() {
				t.Fatalf("默认查询返回了停用项: %+v", item)
			}
		}
		t.Logf("✓ 业务类型数: %d", len(types.GetItems()))

		// 包含停用项
		allTypes, err := NewListBusinessTypesLogic(ctx, svcCtx).ListBusinessTypes(&iecscope.ListBusinessTypesReq{
			IncludeDisabled: true,
		})
		if err != nil {
			t.Fatalf("ListBusinessTypes(include_disabled) failed: %v", err)
		}
		if len(allTypes.GetItems()) < len(types.GetItems()) {
			t.Fatal("包含停用项后数量反而减少")
		}
		t.Logf("✓ 业务类型数（含停用）: %d", len(allTypes.GetItems()))
	})

	// 7. ListDevices - 设备下拉
	t.Run("ListDevices", func(t *testing.T) {
		stations, _ := NewListStationsLogic(ctx, svcCtx).ListStations(&iecscope.ListStationsReq{})
		if len(stations.GetItems()) == 0 {
			t.Skip("无站点数据")
		}
		stationID := stations.GetItems()[0].GetStationId()

		devices, err := NewListDevicesLogic(ctx, svcCtx).ListDevices(&iecscope.ListDevicesReq{
			StationId: stationID,
			PageSize:  10,
			PageNum:   1,
		})
		if err != nil {
			t.Fatalf("ListDevices failed: %v", err)
		}
		if len(devices.GetItems()) == 0 {
			t.Skip("站点下没有设备")
		}
		for _, device := range devices.GetItems() {
			if device.GetDeviceId() == "" || device.GetStationId() != stationID {
				t.Fatalf("设备字段异常: %+v", device)
			}
			if device.GetPointCount() < 0 {
				t.Fatalf("设备点位数异常: %+v", device)
			}
		}
		t.Logf("✓ 设备数: %d", devices.GetTotal())

		// 按 device_ids 过滤（只返回这些设备）
		deviceIDs := []string{devices.GetItems()[0].GetDeviceId()}
		filteredDevices, err := NewListDevicesLogic(ctx, svcCtx).ListDevices(&iecscope.ListDevicesReq{
			StationId: stationID,
			DeviceIds: deviceIDs,
			PageSize:  10,
		})
		if err != nil {
			t.Fatalf("ListDevices(device_ids) failed: %v", err)
		}
		if filteredDevices.GetTotal() != 1 || len(filteredDevices.GetItems()) != 1 ||
			filteredDevices.GetItems()[0].GetDeviceId() != deviceIDs[0] {
			t.Fatalf("按设备过滤结果异常: %+v", filteredDevices)
		}
		t.Logf("✓ 按设备过滤: %d 条", filteredDevices.GetTotal())

		// 关键字搜索
		if len(devices.GetItems()) > 0 {
			keyword := devices.GetItems()[0].GetDeviceId()[:5]

			searched, err := NewListDevicesLogic(ctx, svcCtx).ListDevices(&iecscope.ListDevicesReq{
				StationId: stationID,
				Keyword:   keyword,
				PageSize:  10,
			})
			if err != nil {
				t.Fatalf("ListDevices(keyword) failed: %v", err)
			}
			t.Logf("✓ 设备关键字搜索 '%s': %d 条", keyword, searched.GetTotal())
		}

		// 按 link_ids 过滤
		links, _ := NewListLinksLogic(ctx, svcCtx).ListLinks(&iecscope.ListLinksReq{StationId: stationID})
		if len(links.GetItems()) > 0 {
			linkIDs := []string{links.GetItems()[0].GetLinkId()}

			filtered, err := NewListDevicesLogic(ctx, svcCtx).ListDevices(&iecscope.ListDevicesReq{
				StationId: stationID,
				LinkIds:   linkIDs,
				PageSize:  10,
			})
			if err != nil {
				t.Fatalf("ListDevices(link_ids) failed: %v", err)
			}
			t.Logf("✓ 按装置过滤设备: %d 条", filtered.GetTotal())
		}

		// 按 point_ids 过滤（只返回包含这些点位的设备）
		points, _ := NewListPointsLogic(ctx, svcCtx).ListPoints(&iecscope.ListPointsReq{
			StationId: stationID,
			PageSize:  5,
		})
		if len(points.GetItems()) > 0 {
			pointIDs := make([]string, 0, len(points.GetItems()))
			for _, p := range points.GetItems() {
				pointIDs = append(pointIDs, p.GetPointId())
			}

			filtered, err := NewListDevicesLogic(ctx, svcCtx).ListDevices(&iecscope.ListDevicesReq{
				StationId: stationID,
				PointIds:  pointIDs,
				PageSize:  10,
			})
			if err != nil {
				t.Fatalf("ListDevices(point_ids) failed: %v", err)
			}
			t.Logf("✓ 按点位过滤设备: %d 条", filtered.GetTotal())
		}
	})

	// 8. ListTables - 超表目录（摘要）+ DescribeTable - 超表详情
	t.Run("ListTables", func(t *testing.T) {
		tables, err := NewListTablesLogic(ctx, svcCtx).ListTables(&iecscope.ListTablesReq{})
		if err != nil {
			t.Fatalf("ListTables failed: %v", err)
		}
		if len(tables.GetTables()) == 0 {
			t.Fatal("应返回所有超表，但结果为空")
		}
		if tables.GetDatabase() == "" {
			t.Fatal("目录响应缺少库名")
		}

		for _, table := range tables.GetTables() {
			if table.GetStable() == "" {
				t.Fatal("超表名为空")
			}
			if table.GetComment() == "" {
				t.Fatalf("超表 %s 缺少业务注释", table.GetStable())
			}
			if table.GetColumnCount() == 0 {
				t.Fatalf("超表 %s 列数为 0", table.GetStable())
			}
			if table.GetTagCount() == 0 {
				t.Fatalf("超表 %s 标签数为 0", table.GetStable())
			}
		}
		t.Logf("✓ 超表数: %d", len(tables.GetTables()))

		// 关键字过滤：表名精确命中
		targetStable := "iec_single_point"
		single, err := NewListTablesLogic(ctx, svcCtx).ListTables(&iecscope.ListTablesReq{
			Keyword: targetStable,
		})
		if err != nil {
			t.Fatalf("ListTables(keyword) failed: %v", err)
		}
		if len(single.GetTables()) != 1 {
			t.Fatalf("关键字查询应返回 1 个超表，实际 %d", len(single.GetTables()))
		}
		if single.GetTables()[0].GetStable() != targetStable {
			t.Fatalf("超表名不匹配: want %s, got %s", targetStable, single.GetTables()[0].GetStable())
		}

		// 详情：结构 + 注释 + 主值列
		detail, err := NewDescribeTableLogic(ctx, svcCtx).DescribeTable(&iecscope.DescribeTableReq{Stable: targetStable})
		if err != nil {
			t.Fatalf("DescribeTable failed: %v", err)
		}
		if detail.GetSummary().GetStable() != targetStable {
			t.Fatalf("详情超表名不匹配: %s", detail.GetSummary().GetStable())
		}
		if len(detail.GetColumns()) == 0 || len(detail.GetTags()) == 0 {
			t.Fatal("详情缺少列或标签定义")
		}
		if detail.GetColumns()[0].GetKind() != "timestamp" {
			t.Fatalf("首列不是时间戳: %s", detail.GetColumns()[0].GetKind())
		}
		if detail.GetColumns()[0].GetComment() == "" {
			t.Fatal("列缺少业务注释")
		}
		valueCount := 0
		for _, column := range detail.GetColumns() {
			if column.GetIsValue() {
				valueCount++
			}
		}
		if valueCount != 1 {
			t.Fatalf("主值列应恰好 1 个，实际 %d", valueCount)
		}
		t.Logf("✓ 详情 %s: columns=%d tags=%d ddl=%d bytes",
			targetStable, len(detail.GetColumns()), len(detail.GetTags()), len(detail.GetDdl()))

		// 未知超表应返回参数错误
		if _, err := NewDescribeTableLogic(ctx, svcCtx).DescribeTable(&iecscope.DescribeTableReq{Stable: "not_exists"}); err == nil {
			t.Fatal("未知超表应返回错误")
		}
	})

	// 9. GetDataDictionary - 数据字典
	t.Run("GetDataDictionary", func(t *testing.T) {
		dict, err := NewGetDataDictionaryLogic(ctx, svcCtx).GetDataDictionary(&iecscope.GetDataDictionaryReq{})
		if err != nil {
			t.Fatalf("GetDataDictionary failed: %v", err)
		}
		if len(dict.GetCategories()) == 0 {
			t.Fatal("字典分类为空")
		}

		// 检查分类结构
		categoryMap := make(map[string]*iecscope.DictionaryCategory)
		for _, category := range dict.GetCategories() {
			if category.GetCode() == "" || category.GetName() == "" {
				t.Fatalf("字典分类字段为空: %+v", category)
			}
			if len(category.GetItems()) == 0 {
				t.Fatalf("字典分类 %s 没有字典项", category.GetCode())
			}
			categoryMap[category.GetCode()] = category
		}
		t.Logf("✓ 字典分类数: %d", len(dict.GetCategories()))

		// 验证必需的分类
		requiredCategories := []string{"point_type", "asdu_type", "quality_qds"}
		for _, code := range requiredCategories {
			if _, ok := categoryMap[code]; !ok {
				t.Fatalf("缺少必需的字典分类: %s", code)
			}
		}

		// 精确查询单个分类
		filtered, err := NewGetDataDictionaryLogic(ctx, svcCtx).GetDataDictionary(&iecscope.GetDataDictionaryReq{
			CategoryCodes: []string{"point_type"},
		})
		if err != nil {
			t.Fatalf("GetDataDictionary(filter) failed: %v", err)
		}
		if len(filtered.GetCategories()) != 1 {
			t.Fatalf("过滤后应只有 1 个分类，实际 %d", len(filtered.GetCategories()))
		}
		if filtered.GetCategories()[0].GetCode() != "point_type" {
			t.Fatal("过滤结果不匹配")
		}
		t.Logf("✓ 精确查询字典分类: point_type")
	})

	// ========== 数据查询接口边界场景 ==========

	stations, _ := NewListStationsLogic(ctx, svcCtx).ListStations(&iecscope.ListStationsReq{})
	if len(stations.GetItems()) == 0 {
		t.Log("无站点数据，跳过数据查询测试")
		return
	}
	stationID := stations.GetItems()[0].GetStationId()

	// 10. QueryLatest - 多种过滤组合
	t.Run("QueryLatest_Combinations", func(t *testing.T) {
		floatType := iecscope.PointType_POINT_TYPE_MEASURED_FLOAT

		// 只指定站点
		byStation, err := NewQueryLatestLogic(ctx, svcCtx).QueryLatest(&iecscope.QueryLatestReq{
			Scope:     &iecscope.Scope{StationId: stationID},
			PointType: floatType,
			PageSize:  5,
		})
		if err != nil {
			t.Fatalf("QueryLatest(station) failed: %v", err)
		}
		t.Logf("✓ 按站点查询: %d 条", len(byStation.GetItems()))

		// 指定点位集合
		points, _ := NewListPointsLogic(ctx, svcCtx).ListPoints(&iecscope.ListPointsReq{
			StationId: stationID,
			PageSize:  3,
		})
		if len(points.GetItems()) > 0 {
			pointIDs := make([]string, 0, len(points.GetItems()))
			for _, p := range points.GetItems() {
				pointIDs = append(pointIDs, p.GetPointId())
			}

			byPoints, err := NewQueryLatestLogic(ctx, svcCtx).QueryLatest(&iecscope.QueryLatestReq{
				Scope:     &iecscope.Scope{PointIds: pointIDs},
				PointType: floatType,
				PageSize:  10,
			})
			if err != nil {
				t.Fatalf("QueryLatest(point_ids) failed: %v", err)
			}
			if len(byPoints.GetItems()) > len(pointIDs) {
				t.Fatalf("返回条数 %d 超过指定点位数 %d", len(byPoints.GetItems()), len(pointIDs))
			}
			t.Logf("✓ 按点位集合查询: 请求 %d 个，返回 %d 条", len(pointIDs), len(byPoints.GetItems()))
		}

		// 设备过滤
		devices, _ := NewListDevicesLogic(ctx, svcCtx).ListDevices(&iecscope.ListDevicesReq{
			StationId: stationID,
			PageSize:  1,
		})
		if len(devices.GetItems()) > 0 {
			deviceID := devices.GetItems()[0].GetDeviceId()

			byDevice, err := NewQueryLatestLogic(ctx, svcCtx).QueryLatest(&iecscope.QueryLatestReq{
				Scope:     &iecscope.Scope{StationId: stationID, DeviceIds: []string{deviceID}},
				PointType: floatType,
				PageSize:  5,
			})
			if err != nil {
				t.Fatalf("QueryLatest(device) failed: %v", err)
			}
			t.Logf("✓ 按设备查询: %d 条", len(byDevice.GetItems()))
		}

		// 业务类型过滤
		if len(points.GetItems()) > 0 && points.GetItems()[0].GetBusinessType() != "" {
			businessType := points.GetItems()[0].GetBusinessType()

			byBusinessType, err := NewQueryLatestLogic(ctx, svcCtx).QueryLatest(&iecscope.QueryLatestReq{
				Scope:     &iecscope.Scope{StationId: stationID, BusinessTypes: []string{businessType}},
				PointType: floatType,
				PageSize:  5,
			})
			if err != nil {
				t.Fatalf("QueryLatest(business_type) failed: %v", err)
			}
			t.Logf("✓ 按业务类型查询: %d 条", len(byBusinessType.GetItems()))
		}

		// 记录始终携带完整 body_raw
		if len(byStation.GetItems()) > 0 && byStation.GetItems()[0].GetRecord().GetBodyRaw() == "" {
			t.Fatal("记录未返回 body_raw")
		}
	})

	// 11. QuerySeries - 正序分页
	t.Run("QuerySeries_AscPagination", func(t *testing.T) {
		points, _ := NewListPointsLogic(ctx, svcCtx).ListPoints(&iecscope.ListPointsReq{
			StationId: stationID,
			PageSize:  1,
		})
		if len(points.GetItems()) == 0 {
			t.Skip("无点位数据")
		}
		pointID := points.GetItems()[0].GetPointId()
		pointInfo, pointFound, pointErr := resolvePointInfo(ctx, svcCtx.DB, pointID)
		if pointErr != nil || !pointFound {
			t.Skipf("无法解析点位类型: %v", pointErr)
		}

		// 正序分页查询
		var allPoints []*iecscope.SeriesPoint
		pageToken := ""
		for page := 0; page < 3; page++ {
			res, err := NewQuerySeriesLogic(ctx, svcCtx).QuerySeries(&iecscope.QuerySeriesReq{
				PointType: pointInfo.pointType,
				PointId:   pointID,
				StartTime: "2026-12-04 10:00:00",
				EndTime:   "2026-12-04 12:00:00",
				PageSize:  10,
				PageToken: pageToken,
				Desc:      false,
			})
			if err != nil {
				t.Fatalf("QuerySeries(asc page %d) failed: %v", page, err)
			}
			allPoints = append(allPoints, res.GetPoints()...)
			pageToken = res.GetNextPageToken()
			if pageToken == "" {
				break
			}
		}
		t.Logf("✓ 正序分页: 共 %d 个点", len(allPoints))

		// 验证时间递增
		for i := 1; i < len(allPoints); i++ {
			if allPoints[i].GetTs() < allPoints[i-1].GetTs() {
				t.Fatal("正序分页时间戳未递增")
			}
		}
	})

	// 12. QueryRecords - 倒序分页
	t.Run("QueryRecords_DescPagination", func(t *testing.T) {
		points, _ := NewListPointsLogic(ctx, svcCtx).ListPoints(&iecscope.ListPointsReq{
			StationId: stationID,
			PageSize:  1,
		})
		if len(points.GetItems()) == 0 {
			t.Skip("无点位数据")
		}
		pointID := points.GetItems()[0].GetPointId()
		pointInfo, pointFound, pointErr := resolvePointInfo(ctx, svcCtx.DB, pointID)
		if pointErr != nil || !pointFound {
			t.Skipf("无法解析点位类型: %v", pointErr)
		}

		// 倒序分页查询
		var allRecords []*iecscope.PointRecord
		pageToken := ""
		for page := 0; page < 3; page++ {
			res, err := NewQueryRecordsLogic(ctx, svcCtx).QueryRecords(&iecscope.QueryRecordsReq{
				PointType: pointInfo.pointType,
				PointIds:  []string{pointID},
				StartTime: "2026-12-04 10:00:00",
				EndTime:   "2026-12-04 12:00:00",
				PageSize:  10,
				PageToken: pageToken,
				Desc:      true,
			})
			if err != nil {
				t.Fatalf("QueryRecords(desc page %d) failed: %v", page, err)
			}
			allRecords = append(allRecords, res.GetRecords()...)
			pageToken = res.GetNextPageToken()
			if pageToken == "" {
				break
			}
		}
		t.Logf("✓ 倒序分页: 共 %d 条记录", len(allRecords))

		// 验证时间递减
		for i := 1; i < len(allRecords); i++ {
			if allRecords[i].GetTs() > allRecords[i-1].GetTs() {
				t.Fatal("倒序分页时间戳未递减")
			}
		}
	})

	// 13. QueryTypeStats - 指定 point_ids 过滤
	t.Run("QueryTypeStats_WithPointIDs", func(t *testing.T) {
		points, _ := NewListPointsLogic(ctx, svcCtx).ListPoints(&iecscope.ListPointsReq{
			StationId: stationID,
			PageSize:  5,
		})
		if len(points.GetItems()) == 0 {
			t.Skip("无点位数据")
		}

		pointIDs := make([]string, 0, len(points.GetItems()))
		for _, p := range points.GetItems() {
			pointIDs = append(pointIDs, p.GetPointId())
		}

		stats, err := NewQueryTypeStatsLogic(ctx, svcCtx).QueryTypeStats(&iecscope.QueryTypeStatsReq{
			Scope:     &iecscope.Scope{PointIds: pointIDs},
			StartTime: "2026-12-04 10:00:00",
			EndTime:   "2026-12-04 12:00:00",
		})
		if err != nil {
			t.Fatalf("QueryTypeStats(point_ids) failed: %v", err)
		}
		t.Logf("✓ 指定点位集合类型统计: %d 种类型", len(stats.GetItems()))
	})

	// 14. QueryPointStats - 不同排序方式的游标不能混用
	t.Run("QueryPointStats_CursorOrderMismatch", func(t *testing.T) {
		floatType := iecscope.PointType_POINT_TYPE_MEASURED_FLOAT

		// 获取按数据量排序的第一页
		page1, err := NewQueryPointStatsLogic(ctx, svcCtx).QueryPointStats(&iecscope.QueryPointStatsReq{
			Scope:     &iecscope.Scope{StationId: stationID},
			PointType: floatType,
			StartTime: "2026-12-04 10:00:00",
			EndTime:   "2026-12-04 12:00:00",
			Order:     iecscope.PointStatsOrder_POINT_STATS_ORDER_DATA_COUNT_DESC,
			PageSize:  2,
		})
		if err != nil {
			t.Fatalf("QueryPointStats(page1) failed: %v", err)
		}
		if page1.GetNextPageToken() == "" {
			t.Skip("只有一页数据，无法测试游标混用")
		}

		// 尝试用不同排序方式使用该游标（应该报错）
		_, err = NewQueryPointStatsLogic(ctx, svcCtx).QueryPointStats(&iecscope.QueryPointStatsReq{
			Scope:     &iecscope.Scope{StationId: stationID},
			PointType: floatType,
			StartTime: "2026-12-04 10:00:00",
			EndTime:   "2026-12-04 12:00:00",
			Order:     iecscope.PointStatsOrder_POINT_STATS_ORDER_LAST_TS_ASC, // 切换排序
			PageSize:  2,
			PageToken: page1.GetNextPageToken(), // 使用前一种排序的游标
		})
		if err == nil {
			t.Fatal("不同排序方式使用游标应该报错，但成功了")
		}
		t.Logf("✓ 游标排序方式不匹配检测正常: %v", err)
	})

	// 15. QueryConsumption - 不同分组维度
	t.Run("QueryConsumption_AllGroups", func(t *testing.T) {
		groups := []iecscope.EnergyGroup{
			iecscope.EnergyGroup_ENERGY_GROUP_NONE,
			iecscope.EnergyGroup_ENERGY_GROUP_STATION,
			iecscope.EnergyGroup_ENERGY_GROUP_LINK,
			iecscope.EnergyGroup_ENERGY_GROUP_DEVICE,
		}

		for _, group := range groups {
			res, err := NewQueryConsumptionLogic(ctx, svcCtx).QueryConsumption(&iecscope.QueryConsumptionReq{
				Scope:     &iecscope.Scope{StationId: stationID},
				StartTime: "2026-12-04 10:00:00",
				EndTime:   "2026-12-04 11:00:00",
				Interval:  "1h",
				GroupBy:   group,
				PageSize:  10,
			})
			if err != nil {
				t.Fatalf("QueryConsumption(%v) failed: %v", group, err)
			}

			// 验证分组字段
			for _, sample := range res.GetSamples() {
				switch group {
				case iecscope.EnergyGroup_ENERGY_GROUP_DEVICE:
					if sample.GetDeviceId() == "" {
						t.Fatalf("DEVICE 分组但 device_id 为空: %+v", sample)
					}
				case iecscope.EnergyGroup_ENERGY_GROUP_LINK:
					if sample.GetLinkId() == "" {
						t.Fatalf("LINK 分组但 link_id 为空: %+v", sample)
					}
				case iecscope.EnergyGroup_ENERGY_GROUP_STATION:
					if sample.GetStationId() == "" {
						t.Fatalf("STATION 分组但 station_id 为空: %+v", sample)
					}
				}
				// QueryConsumption 中 point_id 应该恒为空
				if sample.GetPointId() != "" {
					t.Fatalf("QueryConsumption 返回了 point_id（应该为空）: %+v", sample)
				}
			}
			t.Logf("✓ 累计量统计 %v: %d 条", group, len(res.GetSamples()))
		}
	})

	// 16. QueryAnalogStats - 不同分组维度
	t.Run("QueryAnalogStats_AllGroups", func(t *testing.T) {
		floatType := iecscope.PointType_POINT_TYPE_MEASURED_FLOAT
		groups := []iecscope.EnergyGroup{
			iecscope.EnergyGroup_ENERGY_GROUP_NONE,
			iecscope.EnergyGroup_ENERGY_GROUP_STATION,
			iecscope.EnergyGroup_ENERGY_GROUP_LINK,
			iecscope.EnergyGroup_ENERGY_GROUP_DEVICE,
		}

		for _, group := range groups {
			res, err := NewQueryAnalogStatsLogic(ctx, svcCtx).QueryAnalogStats(&iecscope.QueryAnalogStatsReq{
				Scope:     &iecscope.Scope{StationId: stationID},
				PointType: floatType,
				StartTime: "2026-12-04 10:00:00",
				EndTime:   "2026-12-04 11:00:00",
				Interval:  "1h",
				GroupBy:   group,
				PageSize:  10,
			})
			if err != nil {
				t.Fatalf("QueryAnalogStats(%v) failed: %v", group, err)
			}

			// 验证分组字段和统计值
			for _, sample := range res.GetSamples() {
				if sample.GetAvg() < sample.GetMin() || sample.GetAvg() > sample.GetMax() {
					t.Fatalf("avg 不在 [min, max] 范围内: %+v", sample)
				}
				// QueryAnalogStats 中 point_id 应该恒为空
				if sample.GetPointId() != "" {
					t.Fatalf("QueryAnalogStats 返回了 point_id（应该为空）: %+v", sample)
				}
			}
			t.Logf("✓ 模拟量统计 %v: %d 条", group, len(res.GetSamples()))
		}
	})

	// 17. QueryCountStats - 不同时间粒度
	t.Run("QueryCountStats_AllGranularities", func(t *testing.T) {
		floatType := iecscope.PointType_POINT_TYPE_MEASURED_FLOAT

		testCases := []struct {
			granularity iecscope.TimeGranularity
			startTime   string
			endTime     string
			expectMin   int // 预期最少有这么多桶
		}{
			{
				granularity: iecscope.TimeGranularity_TIME_GRANULARITY_HOUR,
				startTime:   "2026-12-04 10:00:00",
				endTime:     "2026-12-04 12:00:00",
				expectMin:   2,
			},
			{
				granularity: iecscope.TimeGranularity_TIME_GRANULARITY_DAY,
				startTime:   "2026-12-01 00:00:00",
				endTime:     "2026-12-03 00:00:00",
				expectMin:   2,
			},
			{
				granularity: iecscope.TimeGranularity_TIME_GRANULARITY_MONTH,
				startTime:   "2026-11-01 00:00:00",
				endTime:     "2026-12-31 23:59:59",
				expectMin:   2,
			},
		}

		for _, tc := range testCases {
			res, err := NewQueryCountStatsLogic(ctx, svcCtx).QueryCountStats(&iecscope.QueryCountStatsReq{
				Scope:       &iecscope.Scope{StationId: stationID},
				PointType:   floatType,
				StartTime:   tc.startTime,
				EndTime:     tc.endTime,
				Granularity: tc.granularity,
				GroupBy:     iecscope.EnergyGroup_ENERGY_GROUP_NONE,
			})
			if err != nil {
				t.Fatalf("QueryCountStats(%v) failed: %v", tc.granularity, err)
			}

			// 验证时间桶完整性
			if len(res.GetSamples()) < tc.expectMin {
				t.Fatalf("时间桶数 %d < 预期最少 %d", len(res.GetSamples()), tc.expectMin)
			}

			// 验证时间桶递增且 bucket 格式正确
			for i, sample := range res.GetSamples() {
				if sample.GetTs() == "" || sample.GetBucket() == "" {
					t.Fatalf("时间桶字段为空: %+v", sample)
				}
				if i > 0 && sample.GetTs() <= res.GetSamples()[i-1].GetTs() {
					t.Fatal("时间桶未递增")
				}
			}
			t.Logf("✓ 计数统计 %v: %d 个桶", tc.granularity, len(res.GetSamples()))
		}
	})

	// 18. QueryRaw - SQL 安全校验
	t.Run("QueryRaw_Security", func(t *testing.T) {
		// 合法查询
		valid, err := NewQueryRawLogic(ctx, svcCtx).QueryRaw(&iecscope.QueryRawReq{
			Sql:     "SELECT COUNT(*) FROM iec104.iec_single_point",
			MaxRows: 10,
		})
		if err != nil {
			t.Fatalf("QueryRaw(valid) failed: %v", err)
		}
		if len(valid.GetRows()) == 0 {
			t.Fatal("合法查询无结果")
		}
		t.Logf("✓ 合法查询: %d 行，耗时 %dms", len(valid.GetRows()), valid.GetElapsedMs())

		// 非法查询（应拒绝）
		invalidQueries := []string{
			"DROP TABLE iec_single_point",                    // 写操作
			"UPDATE iec_single_point SET value=1",            // 写操作
			"SELECT * FROM information_schema.xxx",           // 系统库
			"SELECT * FROM iec_single_point; DROP TABLE xxx", // 多语句
		}

		for _, sql := range invalidQueries {
			_, err := NewQueryRawLogic(ctx, svcCtx).QueryRaw(&iecscope.QueryRawReq{
				Sql:     sql,
				MaxRows: 10,
			})
			if err == nil {
				t.Fatalf("非法 SQL 应该被拒绝，但成功了: %s", sql)
			}
			t.Logf("✓ 拒绝非法 SQL: %s", sql)
		}
	})
}
