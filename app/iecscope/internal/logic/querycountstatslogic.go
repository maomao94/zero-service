package logic

import (
	"context"
	"sort"
	"time"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"
	"zero-service/common/tsdbx"
	"zero-service/model"

	"github.com/doug-martin/goqu/v9"
	"github.com/zeromicro/go-zero/core/logx"
)

// QueryCountStatsLogic 计数统计。
type QueryCountStatsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewQueryCountStatsLogic 创建计数统计。
func NewQueryCountStatsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *QueryCountStatsLogic {
	return &QueryCountStatsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// countGroup 计数统计的分组维度（不含时间桶）。
type countGroup struct {
	stationID  string
	linkID     string
	pointID    string
	deviceID   string
	deviceName string
	pointName  string
}

// sortKey 返回分组维度的稳定排序键，供构造序生成使用。
func (g countGroup) sortKey() string {
	return g.stationID + "\x00" + g.linkID + "\x00" + g.pointID + "\x00" + g.deviceID
}

// QueryCountStats 按时间粒度统计窗口内记录条数。
//
// 计数是纯 COUNT(*)，跨维度分组直接下推 TDengine（PARTITION BY tag + INTERVAL）。
// 结果按 [start_time, end_time] 完整铺满时间桶：无数据的桶补零返回 count=0，
// 前端可直接画连续折线。group_by=STATION/LINK/DEVICE 的分组由数据驱动，仅填充
// 有数据的分组；group_by=NONE/POINT 全量填充。
// 结果集 = 分组数 × 完整时间桶数，由补零逻辑构造，行数受 validateCountWindows
// 上限约束，因此本接口不分页；输出按时间桶升序、分组按组键升序的构造序生成，
// 顺序确定且无需对全量样本排序。
func (l *QueryCountStatsLogic) QueryCountStats(in *iecscope.QueryCountStatsReq) (*iecscope.QueryCountStatsRes, error) {
	filter, err := parseScope(in.GetScope())
	if err != nil {
		return nil, err
	}
	info, err := parsePointType(in.GetPointType())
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
		return nil, paramMissing("计数统计必须提供 startTime 与 endTime")
	}
	granularity, err := parseTimeGranularity(in.GetGranularity())
	if err != nil {
		return nil, err
	}
	group, err := parseEnergyGroup(in.GetGroupBy())
	if err != nil {
		return nil, err
	}
	if group == iecscope.EnergyGroup_ENERGY_GROUP_POINT && len(filter.pointIDs) == 0 {
		return nil, paramMissing("group_by=POINT 时 scope.point_ids 必填")
	}
	if err := validateCountWindows(start, end, granularity, group, len(filter.pointIDs)); err != nil {
		return nil, err
	}

	rows, err := l.collect(info, filter, group, granularity, start, end)
	if err != nil {
		return nil, err
	}

	// 1) 按 (分组, 时间桶) 聚合计数，并记录去重后的分组维度。
	// 月/年粒度 SQL 侧按天窗口展开，这里把天桶归并到月/年桶并累加计数。
	data := make(map[string]int64, len(rows))
	groups := make(map[string]countGroup)
	for _, row := range rows {
		ts := countBucketStart(valueTime(row.Ts), granularity)
		stationID := row.StationID
		linkID := row.LinkID
		pointID := row.PointID
		deviceID := row.DeviceID
		fullKey := energyKey(ts, stationID, linkID, pointID, deviceID)
		data[fullKey] += valueInt64(row.Cnt)
		gk, gs, gl, gp, gd := energyGroupKey(group, stationID, linkID, pointID, deviceID)
		if _, ok := groups[gk]; !ok {
			groups[gk] = countGroup{stationID: gs, linkID: gl, pointID: gp, deviceID: gd}
		}
	}

	// 设备名称、点位名称来自关系库；按分组去重后批量查询。
	deviceKeys := make([]model.DeviceKey, 0, len(groups))
	pointIDs := append([]string{}, filter.pointIDs...)
	for _, g := range groups {
		if g.deviceID != "" {
			deviceKeys = append(deviceKeys, deviceKeyOf(g.stationID, g.deviceID))
		}
		if g.pointID != "" {
			pointIDs = append(pointIDs, g.pointID)
		}
	}
	names := deviceNameMap(l.ctx, l.svcCtx, deviceKeys)
	pointNames := pointNameMap(l.ctx, l.svcCtx, pointIDs)
	for key, g := range groups {
		if g.deviceID != "" {
			g.deviceName = names[deviceKeyOf(g.stationID, g.deviceID)]
		}
		if g.pointID != "" {
			g.pointName = pointNames[g.pointID]
		}
		groups[key] = g
	}

	// 2) 补零：生成完整桶序列 × 分组，无数据桶 count=0。
	buckets := countBuckets(start, end, granularity)
	fillGroups := fillCountGroups(group, filter.pointIDs, groups)
	// 无数据点位由 point_ids 补零构造，名称同样从关系库回填。
	for i := range fillGroups {
		if fillGroups[i].pointName == "" && fillGroups[i].pointID != "" {
			fillGroups[i].pointName = pointNames[fillGroups[i].pointID]
		}
	}
	// 3) 按构造序生成：外层时间桶升序，内层分组按组键升序，与旧排序键
	// （时间在前、分组维度在后）语义一致，顺序确定，无需对全量样本排序。
	sort.Slice(fillGroups, func(i, j int) bool {
		return fillGroups[i].sortKey() < fillGroups[j].sortKey()
	})
	samples := make([]*iecscope.CountSample, 0, len(buckets)*len(fillGroups))
	for _, ts := range buckets {
		for _, g := range fillGroups {
			key := energyKey(ts, g.stationID, g.linkID, g.pointID, g.deviceID)
			samples = append(samples, &iecscope.CountSample{
				Ts:         formatSecondTime(ts),
				Bucket:     formatBucketLabel(ts, granularity),
				StationId:  g.stationID,
				LinkId:     g.linkID,
				PointId:    g.pointID,
				DeviceId:   g.deviceID,
				DeviceName: g.deviceName,
				PointName:  g.pointName,
				Count:      data[key],
			})
		}
	}
	return &iecscope.QueryCountStatsRes{
		Samples: samples,
	}, nil
}

// fillCountGroups 确定补零要遍历的分组集合。
func fillCountGroups(group iecscope.EnergyGroup, pointIDs []string, groups map[string]countGroup) []countGroup {
	switch group {
	case iecscope.EnergyGroup_ENERGY_GROUP_NONE:
		return []countGroup{{}}
	case iecscope.EnergyGroup_ENERGY_GROUP_POINT:
		out := make([]countGroup, 0, len(pointIDs))
		for _, pointID := range pointIDs {
			if g, ok := groups["p:"+pointID]; ok {
				out = append(out, g)
			} else {
				out = append(out, countGroup{pointID: pointID})
			}
		}
		return out
	default: // STATION / LINK / DEVICE：分组由数据驱动，仅填充有数据的分组。
		out := make([]countGroup, 0, len(groups))
		for _, g := range groups {
			out = append(out, g)
		}
		return out
	}
}

// collect 按分组维度下推 PARTITION BY tag + INTERVAL，TDengine 直接返回分组×窗口的计数。
//
// TDengine 3.x 的窗口子句不允许与 GROUP BY 组合，分组窗口聚合统一用 PARTITION BY tag。
func (l *QueryCountStatsLogic) collect(info pointTypeInfo, filter scopeFilter, group iecscope.EnergyGroup, granularity iecscope.TimeGranularity, start, end time.Time) ([]statRow, error) {
	selects := []any{
		tsdbx.WStart().As("ts"),
		goqu.L("COUNT(*)").As("cnt"),
	}
	var partitionCols []string
	switch group {
	case iecscope.EnergyGroup_ENERGY_GROUP_STATION:
		selects = append([]any{goqu.C("tag_station").As("station_id")}, selects...)
		partitionCols = []string{"tag_station"}
	case iecscope.EnergyGroup_ENERGY_GROUP_LINK:
		selects = append([]any{
			goqu.C("tag_station").As("station_id"),
			goqu.C("tag_link_id").As("link_id"),
		}, selects...)
		partitionCols = []string{"tag_station", "tag_link_id"}
	case iecscope.EnergyGroup_ENERGY_GROUP_POINT:
		selects = append([]any{
			goqu.C("tag_point_id").As("point_id"),
			goqu.C("tag_station").As("station_id"),
			goqu.C("tag_link_id").As("link_id"),
		}, selects...)
		partitionCols = []string{"tag_point_id", "tag_station", "tag_link_id"}
	case iecscope.EnergyGroup_ENERGY_GROUP_DEVICE:
		selects = append([]any{
			goqu.C("tag_station").As("station_id"),
			goqu.C("tag_device_id").As("device_id"),
		}, selects...)
		partitionCols = []string{"tag_station", "tag_device_id"}
	}

	query := l.svcCtx.DB.From(info.stable).Select(selects...)
	query = filter.apply(query)
	query = applyTimeRange(query, start, end)
	var rows []statRow
	if err := l.svcCtx.DB.ScanStructsSuffix(l.ctx, query, partitionClause(partitionCols, countIntervalClause(granularity)), &rows); err != nil {
		return nil, dbError(err)
	}
	return rows, nil
}
