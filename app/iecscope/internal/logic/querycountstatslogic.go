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
	"github.com/zeromicro/go-zero/core/mr"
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
// 计数是纯 COUNT(*)，跨维度分组与时间桶（含自然月/年）直接下推 TDengine
// （PARTITION BY tag + INTERVAL），依赖连接时区 Asia/Shanghai 对齐自然边界。
// 结果按 [start_time, end_time] 完整铺满时间桶：无数据的桶补零返回 count=0，
// 前端可直接画连续折线。group_by=STATION/LINK/DEVICE 的分组由数据驱动，仅填充
// 有数据的分组；group_by=NONE/POINT 全量填充。
// 结果集 = 分组数 × 完整时间桶数，由补零逻辑构造，因此本接口不分页；
// 输出按时间桶升序、分组按组键升序的构造序生成，顺序确定且无需对全量样本排序。
func (l *QueryCountStatsLogic) QueryCountStats(in *iecscope.QueryCountStatsReq) (*iecscope.QueryCountStatsRes, error) {
	filter, err := parseScope(in.GetScope())
	if err != nil {
		return nil, err
	}
	info, err := parsePointType(in.GetPointType())
	if err != nil {
		return nil, err
	}
	start, err := parseStartTimeParam("startTime", in.GetStartTime())
	if err != nil {
		return nil, err
	}
	end, err := parseEndTimeParam("endTime", in.GetEndTime())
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
	if group == EnergyGroup_ENERGY_GROUP_POINT && len(filter.pointIDs) == 0 {
		return nil, paramMissing("group_by=POINT 时 scope.point_ids 必填")
	}
	// 按点位分组统一从关系库点位映射补齐场站、链路、设备 ID 与点位名称。
	// 映射查询只依赖请求中的 point_ids，可与 TDengine 聚合查询并行；补零点位没有
	// 时序标签，与有数据的点位共用同一份映射。
	var (
		rows          []statRow
		rowsErr       error
		pointMappings map[string]model.IecDevicePointMapping
		mappingErr    error
	)
	mr.FinishVoid(
		func() {
			rows, rowsErr = l.collect(info, filter, group, granularity, start, end)
		},
		func() {
			if group != EnergyGroup_ENERGY_GROUP_POINT {
				return
			}
			pointMappings, mappingErr = l.svcCtx.DevicePointMappingStore.FindPointMappingsByPointIDs(l.ctx, filter.pointIDs)
		},
	)
	if rowsErr != nil {
		return nil, rowsErr
	}
	if mappingErr != nil {
		logx.WithContext(l.ctx).Errorf("load point mappings failed | 查询点位映射失败, error: %v", mappingErr)
		pointMappings = nil
	}

	// 1) SQL 已按最终时间桶聚合，这里只建立索引并收集分组维度，不再累加。
	data := make(map[string]int64, len(rows))
	groups := make(map[string]countGroup)
	for _, row := range rows {
		ts := countBucketStart(valueTime(row.Ts), granularity)
		stationID := row.StationID
		linkID := row.LinkID
		pointID := row.PointID
		deviceID := row.DeviceID
		fullKey := energyKey(ts, stationID, linkID, pointID, deviceID)
		data[fullKey] = valueInt64(row.Cnt)
		gk, gs, gl, gp, gd := energyGroupKey(group, stationID, linkID, pointID, deviceID)
		if _, ok := groups[gk]; !ok {
			groups[gk] = countGroup{stationID: gs, linkID: gl, pointID: gp, deviceID: gd}
		}
	}

	// 2) 补零：生成完整桶序列 × 分组，无数据桶 count=0。
	buckets := countBuckets(start, end, granularity)
	fillGroups := fillCountGroups(group, filter.pointIDs, groups)
	for i := range fillGroups {
		applyPointGroupMeta(&fillGroups[i], pointMappings)
	}

	// 按点位分组从映射拿到 device_id，与设备分组一起在此批量补齐设备名称。
	deviceKeys := make([]model.DeviceKey, 0, len(fillGroups))
	seenDeviceKeys := make(map[model.DeviceKey]struct{}, len(fillGroups))
	for _, g := range fillGroups {
		if g.deviceID == "" {
			continue
		}
		key := model.DeviceKey{Station: g.stationID, DeviceId: g.deviceID}
		if _, ok := seenDeviceKeys[key]; ok {
			continue
		}
		seenDeviceKeys[key] = struct{}{}
		deviceKeys = append(deviceKeys, key)
	}
	devices, deviceErr := l.svcCtx.IecDeviceStore.FindByKeys(l.ctx, deviceKeys)
	if deviceErr != nil {
		logx.WithContext(l.ctx).Errorf("load device names failed | 查询设备名称失败, error: %v", deviceErr)
	}
	for i := range fillGroups {
		g := &fillGroups[i]
		if g.deviceID != "" {
			g.deviceName = devices[model.DeviceKey{Station: g.stationID, DeviceId: g.deviceID}].DeviceName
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
			// 按点位分组的 device_id 只作展示字段，不参与聚合键；时序查询未按设备分组。
			deviceKeyID := ""
			if group == EnergyGroup_ENERGY_GROUP_DEVICE {
				deviceKeyID = g.deviceID
			}
			key := energyKey(ts, g.stationID, g.linkID, g.pointID, deviceKeyID)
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

// applyPointGroupMeta 为按点位分组回填关系库中的场站、链路、设备与点位名称。
// 时序数据驱动出的分组优先保留时序标签，仅补齐缺失的维度。
func applyPointGroupMeta(g *countGroup, mappings map[string]model.IecDevicePointMapping) {
	if g == nil || g.pointID == "" {
		return
	}
	mapping, ok := mappings[g.pointID]
	if !ok {
		return
	}
	if g.stationID == "" {
		g.stationID = mapping.Station
	}
	if g.linkID == "" {
		g.linkID = mapping.LinkId
	}
	if g.deviceID == "" {
		g.deviceID = mapping.DeviceId
	}
	if g.pointName == "" {
		g.pointName = mapping.PointName.String
	}
}

// fillCountGroups 确定补零要遍历的分组集合。
func fillCountGroups(group EnergyGroup, pointIDs []string, groups map[string]countGroup) []countGroup {
	switch group {
	case EnergyGroup_ENERGY_GROUP_NONE:
		return []countGroup{{}}
	case EnergyGroup_ENERGY_GROUP_POINT:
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

// collect 按分组维度下推 PARTITION BY tag + INTERVAL，返回最终时间桶计数。
//
// 小时使用固定窗口；天/月/年使用 TDengine 自然时间单位窗口，按连接时区
// （DSN 固定 Asia/Shanghai）直接对齐本地自然日/月/年边界。
func (l *QueryCountStatsLogic) collect(info pointTypeInfo, filter scopeFilter, group EnergyGroup, granularity TimeGranularity, start, end time.Time) ([]statRow, error) {
	spec := buildCountStatsQuerySpec(group)
	query := l.svcCtx.DB.From(info.stable).Select(spec.selects...)
	query = filter.apply(query)
	query = applyTimeRange(query, start, end)
	var rows []statRow
	suffix := partitionClause(spec.partitionCols, countIntervalClause(granularity))
	if err := l.svcCtx.DB.ScanStructsSuffix(l.ctx, query, suffix, &rows); err != nil {
		return nil, dbError(err)
	}
	return rows, nil
}

// countStatsQuerySpec 描述计数统计不同分组维度的查询列与分组键。
type countStatsQuerySpec struct {
	// selects 按时间窗口聚合的 SELECT 列。
	selects []any
	// partitionCols 内层 PARTITION BY 的标签列。
	partitionCols []string
}

// buildCountStatsQuerySpec 按分组维度生成计数统计查询规格。
func buildCountStatsQuerySpec(group EnergyGroup) countStatsQuerySpec {
	spec := countStatsQuerySpec{
		selects: []any{
			tsdbx.WStart().As("ts"),
			goqu.L("COUNT(*)").As("cnt"),
		},
	}
	switch group {
	case EnergyGroup_ENERGY_GROUP_STATION:
		spec.selects = append([]any{goqu.C("tag_station").As("station_id")}, spec.selects...)
		spec.partitionCols = []string{"tag_station"}
	case EnergyGroup_ENERGY_GROUP_LINK:
		spec.selects = append([]any{
			goqu.C("tag_station").As("station_id"),
			goqu.C("tag_link_id").As("link_id"),
		}, spec.selects...)
		spec.partitionCols = []string{"tag_station", "tag_link_id"}
	case EnergyGroup_ENERGY_GROUP_POINT:
		spec.selects = append([]any{
			goqu.C("tag_point_id").As("point_id"),
			goqu.C("tag_station").As("station_id"),
			goqu.C("tag_link_id").As("link_id"),
		}, spec.selects...)
		spec.partitionCols = []string{"tag_point_id", "tag_station", "tag_link_id"}
	case EnergyGroup_ENERGY_GROUP_DEVICE:
		spec.selects = append([]any{
			goqu.C("tag_station").As("station_id"),
			goqu.C("tag_device_id").As("device_id"),
		}, spec.selects...)
		spec.partitionCols = []string{"tag_station", "tag_device_id"}
	}
	return spec
}
