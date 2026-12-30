package logic

import (
	"context"
	"fmt"
	"time"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"
	"zero-service/common/dbx"
	"zero-service/common/tsdbx"
	"zero-service/model"

	"github.com/doug-martin/goqu/v9"
	"github.com/zeromicro/go-zero/core/logx"
)

// QueryAnalogStatsLogic 模拟量统计。
type QueryAnalogStatsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewQueryAnalogStatsLogic 创建模拟量统计。
func NewQueryAnalogStatsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *QueryAnalogStatsLogic {
	return &QueryAnalogStatsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// QueryAnalogStats 按窗口统计模拟量均值/极值/条数。
//
// NONE/STATION/LINK/DEVICE 分组直接下推 TDengine（PARTITION BY tag + INTERVAL），
// 均值/极值/条数均是线性可下推聚合，无需 Go 侧二次聚合；point_count 因
// TDengine 3.3 不支持 COUNT(DISTINCT TBNAME)，单独用 PARTITION BY TBNAME
// 统计去重点位数。
func (l *QueryAnalogStatsLogic) QueryAnalogStats(in *iecscope.QueryAnalogStatsReq) (*iecscope.QueryAnalogStatsRes, error) {
	filter, err := parseScope(in.GetScope())
	if err != nil {
		return nil, err
	}
	info, err := parseAnalogPointType(in.GetPointType())
	if err != nil {
		return nil, err
	}
	start, err := parseTimeParam("startTime", in.GetStartTime())
	if err != nil {
		return nil, err
	}
	end, err := parseTimeParam("endTime", in.GetEndTime())
	if err != nil {
		return nil, err
	}
	if start.IsZero() || end.IsZero() {
		return nil, paramMissing("模拟量统计必须提供 startTime 与 endTime")
	}
	interval, err := parseDurationParam("interval", in.GetInterval(), 0)
	if err != nil {
		return nil, err
	}
	if err := validateStatsInterval(interval); err != nil {
		return nil, err
	}
	group, err := parseEnergyGroup(in.GetGroupBy())
	if err != nil {
		return nil, err
	}
	// 聚合级接口拒绝 POINT 分组，引导调用方使用点位级接口 QueryPointAnalogStats。
	if group == EnergyGroup_ENERGY_GROUP_POINT {
		return nil, paramInvalid("group_by=POINT 不支持，请改用 QueryPointAnalogStats 接口")
	}
	if err := validateStatsWindows(start, end, interval, group, 0); err != nil {
		return nil, err
	}
	// 聚合级模拟量统计无法像点位级那样预先知道范围点位数；通过 TDengine
	// 标签元数据低成本估算匹配点位数，在真正扫描时序数据前拦截过大的时间范围。
	if spanHours := end.Sub(start).Hours(); spanHours > 0 {
		if pointCount, err := l.countScopePoints(info, filter, spanHours); err != nil {
			l.Logger.Errorf("countScopePoints failed | 跳过模拟量扫描范围校验: %v", err)
		} else if pointCount > 0 && float64(pointCount)*spanHours > maxAnalogScanPointHours {
			return nil, paramRange(
				"模拟量聚合查询范围过大：点位数 %d × 时间跨度 %.1f 小时超过上限 %d，请缩小时间范围或增加场站/链路/设备/点位筛选",
				pointCount, spanHours, maxAnalogScanPointHours,
			)
		}
	}
	pageSize, err := normalizePageSize(in.GetPageSize(), defaultEnergyPageSize, maxEnergyPageSize)
	if err != nil {
		return nil, err
	}
	offset, err := decodeOffset(in.GetPageToken())
	if err != nil {
		return nil, err
	}
	if offset > maxEnergyOffset {
		return nil, paramRange("pageToken 偏移不能超过 %d", maxEnergyOffset)
	}

	rows, err := l.collect(info, filter, group, start, end, interval, pageSize, offset)
	if err != nil {
		return nil, err
	}

	// LIMIT 取 pageSize+1 用于探测下一页，多出的探测行不返回。
	rows, hasMore := dbx.TrimProbeRows(rows, pageSize)
	// point_count 只为当前页涉及的窗口补齐，避免每次把全部「分组 × 窗口」拉回 Go；
	// 分页按 _wstart 升序，当前页窗口连续时只扫描这段更短的时间范围。
	pointCounts := map[string]int64{}
	if len(rows) > 0 {
		innerStart, innerEnd := start, end
		firstTs := valueTime(rows[0].Ts)
		lastTs := valueTime(rows[len(rows)-1].Ts)
		for _, row := range rows[1:] {
			ts := valueTime(row.Ts)
			if !ts.IsZero() && (firstTs.IsZero() || ts.Before(firstTs)) {
				firstTs = ts
			}
			if !ts.IsZero() && (lastTs.IsZero() || ts.After(lastTs)) {
				lastTs = ts
			}
		}
		if !firstTs.IsZero() && firstTs.After(innerStart) {
			innerStart = firstTs
		}
		if !lastTs.IsZero() {
			pageEnd := lastTs.Add(interval)
			if pageEnd.Before(innerEnd) {
				innerEnd = pageEnd
			}
		}
		pointCounts, err = l.collectPointCounts(info, filter, group, innerStart, innerEnd, interval)
		if err != nil {
			return nil, err
		}
	}
	deviceKeys := make([]model.DeviceKey, 0, len(rows))
	for _, row := range rows {
		deviceKeys = append(deviceKeys, model.DeviceKey{Station: row.StationID, DeviceId: row.DeviceID})
	}
	devices, deviceErr := l.svcCtx.IecDeviceStore.FindByKeys(l.ctx, deviceKeys)
	if deviceErr != nil {
		// 设备名称只是展示增强，查询失败不阻断统计结果。
		logx.WithContext(l.ctx).Errorf("load device names failed | 查询设备名称失败, error: %v", deviceErr)
	}
	samples := make([]*iecscope.AnalogSample, 0, len(rows))
	for _, row := range rows {
		ts := valueTime(row.Ts)
		stationID := row.StationID
		linkID := row.LinkID
		pointID := row.PointID
		deviceID := row.DeviceID
		count := valueInt64(row.SampleCount)
		avg := valueFloat(row.Avg)
		firstValue := valueFloat(row.FirstValue)
		lastValue := valueFloat(row.LastValue)
		if count == 0 {
			avg = 0
			firstValue = 0
			lastValue = 0
		}
		samples = append(samples, &iecscope.AnalogSample{
			Ts:           formatSecondTime(ts),
			StationId:    stationID,
			LinkId:       linkID,
			PointId:      pointID,
			Avg:          avg,
			Max:          valueFloat(row.Max),
			Min:          valueFloat(row.Min),
			FirstValue:   firstValue,
			LastValue:    lastValue,
			Delta:        lastValue - firstValue,
			SampleCount:  count,
			PointCount:   pointCounts[energyKey(ts, stationID, linkID, pointID, deviceID)],
			DeviceId:     deviceID,
			DeviceName:   devices[model.DeviceKey{Station: stationID, DeviceId: deviceID}].DeviceName,
			BusinessType: row.BusinessType,
		})
	}
	nextPageToken := dbx.NextOffsetToken(offset, pageSize, hasMore)
	return &iecscope.QueryAnalogStatsRes{
		Samples:       samples,
		NextPageToken: nextPageToken,
	}, nil
}

// countScopePoints 通过 TDengine 元数据估算过滤范围内的点位数（不扫描时序数据）。
// 显式 point_ids 直接按去重后的请求数量返回；先用 ins_tables 的全超表子表数判断，
// 即使全部点位参与也不超扫描上限时跳过耗时的 ins_tags 透视；
// 仅范围过滤且全量点位会超上限时，才按标签过滤真正点位数。
func (l *QueryAnalogStatsLogic) countScopePoints(info pointTypeInfo, filter scopeFilter, spanHours float64) (int, error) {
	if len(filter.pointIDs) > 0 {
		return len(filter.pointIDs), nil
	}
	total, err := l.countStablePoints(info)
	if err != nil {
		return 0, err
	}
	if spanHours > 0 && total > 0 && float64(total)*spanHours <= maxAnalogScanPointHours {
		return total, nil
	}
	if !filter.hasRangeFilter() {
		return total, nil
	}
	return l.countFilteredScopePoints(info, filter)
}

// countStablePoints 统计指定超表的全部子表数（等同最大点位数），information_schema.ins_tables 只读元数据。
func (l *QueryAnalogStatsLogic) countStablePoints(info pointTypeInfo) (int, error) {
	query := l.svcCtx.DB.SelectFrom("information_schema.ins_tables").
		Select(goqu.L("COUNT(*)").As("point_count")).
		Where(goqu.C("db_name").Eq(l.svcCtx.DB.DBName()), goqu.C("stable_name").Eq(info.stable))
	var rows []statRow
	if err := l.svcCtx.DB.ScanStructs(l.ctx, query, &rows); err != nil {
		return 0, err
	}
	if len(rows) == 0 {
		return 0, nil
	}
	return int(valueInt64(rows[0].PointCount)), nil
}

// countFilteredScopePoints 把 ins_tags 透视成每个子表一行后按范围标签计数。
func (l *QueryAnalogStatsLogic) countFilteredScopePoints(info pointTypeInfo, filter scopeFilter) (int, error) {
	inner := l.svcCtx.DB.SelectFrom("information_schema.ins_tags").
		Select(
			goqu.C("table_name"),
			goqu.L("MAX(CASE WHEN tag_name = ? THEN tag_value END)", "tag_station").As("tag_station"),
			goqu.L("MAX(CASE WHEN tag_name = ? THEN tag_value END)", "tag_link_id").As("tag_link_id"),
			goqu.L("MAX(CASE WHEN tag_name = ? THEN tag_value END)", "tag_point_id").As("tag_point_id"),
			goqu.L("MAX(CASE WHEN tag_name = ? THEN tag_value END)", "tag_device_id").As("tag_device_id"),
			goqu.L("MAX(CASE WHEN tag_name = ? THEN tag_value END)", "tag_business_type").As("tag_business_type"),
		).
		Where(goqu.C("db_name").Eq(l.svcCtx.DB.DBName()), goqu.C("stable_name").Eq(info.stable)).
		GroupBy(goqu.C("table_name"))
	outer := filter.apply(
		l.svcCtx.DB.FromSub(inner, "t").Select(goqu.L("COUNT(*)").As("point_count")),
	)
	var rows []statRow
	if err := l.svcCtx.DB.ScanStructs(l.ctx, outer, &rows); err != nil {
		return 0, err
	}
	if len(rows) == 0 {
		return 0, nil
	}
	return int(valueInt64(rows[0].PointCount)), nil
}

// collect 按分组维度下推 PARTITION BY tag + INTERVAL，TDengine 完成均值/极值/条数聚合。
//
// TDengine 3.x 的窗口子句不允许与 GROUP BY 组合，分组窗口聚合统一用
// PARTITION BY tag；整个聚合、排序与分页在数据库侧完成（TDengine 3.3.8.8
// 实测窗口聚合带 ORDER BY 时 LIMIT/OFFSET 全局生效），返回行数 = 当前页大小
// +1，Go 侧只做探测行裁剪，不做内存排序与切片。
func (l *QueryAnalogStatsLogic) collect(info pointTypeInfo, filter scopeFilter, group EnergyGroup, start, end time.Time, interval time.Duration, pageSize, offset int) ([]statRow, error) {
	col := info.valueColumn
	// 通用聚合列：AVG/MAX/MIN 跳过 NULL，COUNT(值列) 保持口径一致。
	aggCols := []any{
		tsdbx.WStart().As("ts"),
		goqu.L(fmt.Sprintf("AVG(CAST(%s AS DOUBLE))", col)).As("avg_value"),
		goqu.L(fmt.Sprintf("MAX(CAST(%s AS DOUBLE))", col)).As("max_value"),
		goqu.L(fmt.Sprintf("MIN(CAST(%s AS DOUBLE))", col)).As("min_value"),
		goqu.L(fmt.Sprintf("FIRST(CAST(%s AS DOUBLE))", col)).As("first_value"),
		goqu.L(fmt.Sprintf("LAST(CAST(%s AS DOUBLE))", col)).As("last_value"),
		goqu.L(fmt.Sprintf("COUNT(%s)", col)).As("sample_count"),
	}

	var selects []any
	var partitionCols []string
	switch group {
	case EnergyGroup_ENERGY_GROUP_STATION:
		selects = append([]any{goqu.C("tag_station").As("station_id")}, aggCols...)
		partitionCols = []string{"tag_station"}
	case EnergyGroup_ENERGY_GROUP_LINK:
		selects = append([]any{
			goqu.C("tag_station").As("station_id"),
			goqu.C("tag_link_id").As("link_id"),
		}, aggCols...)
		partitionCols = []string{"tag_station", "tag_link_id"}
	case EnergyGroup_ENERGY_GROUP_DEVICE:
		selects = append([]any{
			goqu.C("tag_station").As("station_id"),
			goqu.C("tag_device_id").As("device_id"),
			goqu.L("MAX(tag_business_type)").As("business_type"),
		}, aggCols...)
		partitionCols = []string{"tag_station", "tag_device_id"}
	default: // NONE：整表汇总，不加分组列。
		selects = aggCols
	}

	query := l.svcCtx.DB.From(info.stable).Select(selects...)
	query = filter.apply(query)
	query = applyTimeRange(query, start, end)
	suffix := tsdbx.PageSuffix(partitionClause(partitionCols, energyIntervalClause(interval)), partitionCols, pageSize, offset)

	var rows []statRow
	if err := l.svcCtx.DB.ScanStructsSuffix(l.ctx, query, suffix, &rows); err != nil {
		return nil, dbError(err)
	}
	return rows, nil
}

// collectPointCounts 统计每个分组每个窗口的去重点位数。
//
// TDengine 3.3 不支持 COUNT(DISTINCT ...)（TBNAME 与 tag 列均报错），改为两层
// 查询：内层 PARTITION BY TBNAME + INTERVAL 每点位每窗口一行，外层按分组维度
// GROUP BY + COUNT(*) 即为去重点位数（TDengine 3.3.8.8 真库验证通过）。
// 内层窗口查询必须携带至少一个聚合函数（否则报 No valid function in window
// query），这里附加 COUNT(*)，其值不参与 point_count 计算。
// 内层中间行不出库，外层结果为 分组数 × 窗口数 行，行数受 validateStatsWindows
// 上限约束，整表拉回仅用于 PointCount 填充。
func (l *QueryAnalogStatsLogic) collectPointCounts(info pointTypeInfo, filter scopeFilter, group EnergyGroup, start, end time.Time, interval time.Duration) (map[string]int64, error) {
	innerCols := []any{goqu.C("tag_point_id")}
	switch group {
	case EnergyGroup_ENERGY_GROUP_STATION:
		innerCols = append(innerCols, goqu.C("tag_station"))
	case EnergyGroup_ENERGY_GROUP_LINK:
		innerCols = append(innerCols, goqu.C("tag_station"), goqu.C("tag_link_id"))
	case EnergyGroup_ENERGY_GROUP_DEVICE:
		innerCols = append(innerCols, goqu.C("tag_station"), goqu.C("tag_device_id"))
	}
	innerCols = append(innerCols, tsdbx.WStart().As("ts"), goqu.L("COUNT(*)").As("cnt"))
	inner := l.svcCtx.DB.From(info.stable).Select(innerCols...)
	inner = filter.apply(inner)
	inner = applyTimeRange(inner, start, end)
	// 时间等条件由 goqu 默认渲染内联转义（无占位符），内层 SQL 可安全拼接
	// TDengine 专有子句后作为外层子查询来源。
	innerSQL, _, err := inner.ToSQL()
	if err != nil {
		return nil, dbError(err)
	}
	innerExpr := goqu.L("(" + innerSQL + " " +
		tsdbx.PartitionByTBNameClause + " " + energyIntervalClause(interval) + ") AS inner_query")

	var outerCols []any
	var groupCols []any
	switch group {
	case EnergyGroup_ENERGY_GROUP_STATION:
		outerCols = append(outerCols, goqu.C("tag_station").As("station_id"))
		groupCols = []any{goqu.C("tag_station")}
	case EnergyGroup_ENERGY_GROUP_LINK:
		outerCols = append(outerCols, goqu.C("tag_station").As("station_id"), goqu.C("tag_link_id").As("link_id"))
		groupCols = []any{goqu.C("tag_station"), goqu.C("tag_link_id")}
	case EnergyGroup_ENERGY_GROUP_DEVICE:
		outerCols = append(outerCols, goqu.C("tag_station").As("station_id"), goqu.C("tag_device_id").As("device_id"))
		groupCols = []any{goqu.C("tag_station"), goqu.C("tag_device_id")}
	}
	outerCols = append(outerCols, goqu.C("ts"), goqu.L("COUNT(*)").As("point_count"))
	groupCols = append(groupCols, goqu.C("ts"))

	outer := l.svcCtx.DB.FromLiteral(innerExpr).Select(outerCols...).GroupBy(groupCols...)
	var rows []statRow
	if err := l.svcCtx.DB.ScanStructs(l.ctx, outer, &rows); err != nil {
		return nil, dbError(err)
	}
	counts := make(map[string]int64, len(rows))
	for _, row := range rows {
		ts := valueTime(row.Ts)
		stationID := row.StationID
		linkID := row.LinkID
		deviceID := row.DeviceID
		counts[energyKey(ts, stationID, linkID, "", deviceID)] = valueInt64(row.PointCount)
	}
	return counts, nil
}

// parseAnalogPointType 解析模拟量统计的点位类型，仅允许三种模拟量。
func parseAnalogPointType(pointType PointType) (pointTypeInfo, error) {
	switch pointType {
	case PointType_POINT_TYPE_MEASURED_SCALED,
		PointType_POINT_TYPE_MEASURED_NORMAL,
		PointType_POINT_TYPE_MEASURED_FLOAT:
		return parsePointType(pointType)
	default:
		return pointTypeInfo{}, paramInvalid("pointType 仅支持 MEASURED_SCALED / MEASURED_NORMAL / MEASURED_FLOAT")
	}
}
