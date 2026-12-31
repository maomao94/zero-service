package logic

import (
	"context"
	"sort"
	"time"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"
	"zero-service/model"

	"github.com/doug-martin/goqu/v9"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/mr"
)

// QuerySinglePointAlarmCountStatsLogic 单点告警计数统计。
type QuerySinglePointAlarmCountStatsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewQuerySinglePointAlarmCountStatsLogic 创建单点告警计数统计。
func NewQuerySinglePointAlarmCountStatsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *QuerySinglePointAlarmCountStatsLogic {
	return &QuerySinglePointAlarmCountStatsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// QuerySinglePointAlarmCountStats 按时间粒度统计窗口内单点告警事件条数。
//
// 直接查询告警事件超表 iec_alarm_event_single_point（流内已固定过滤 cot=3 且
// tag_business_type='alarm'），按分组维度下推 PARTITION BY tag + INTERVAL；
// 时间桶按 [start_time, end_time] 完整铺满，无数据桶返回 count=0。
// 结果集 = 分组数 × 完整时间桶数，不分页，输出顺序与 QueryCountStats 一致。
func (l *QuerySinglePointAlarmCountStatsLogic) QuerySinglePointAlarmCountStats(in *iecscope.QuerySinglePointAlarmCountStatsReq) (*iecscope.QuerySinglePointAlarmCountStatsRes, error) {
	filter, err := parseScope(in.GetScope())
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
		return nil, paramMissing("单点告警计数统计必须提供 startTime 与 endTime")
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

	var (
		rows          []statRow
		rowsErr       error
		pointMappings map[string]model.IecDevicePointMapping
		mappingErr    error
	)
	mr.FinishVoid(
		func() {
			rows, rowsErr = l.collect(filter, in.IoaValue, group, granularity, start, end)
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
		logx.WithContext(l.ctx).Errorf("load alarm point mappings failed | 查询告警点位映射失败, error: %v", mappingErr)
		pointMappings = nil
	}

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

	buckets := countBuckets(start, end, granularity)
	fillGroups := fillCountGroups(group, filter.pointIDs, groups)
	for i := range fillGroups {
		applyPointGroupMeta(&fillGroups[i], pointMappings)
	}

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
		logx.WithContext(l.ctx).Errorf("load alarm device names failed | 查询告警设备名称失败, error: %v", deviceErr)
	}
	for i := range fillGroups {
		g := &fillGroups[i]
		if g.deviceID != "" {
			g.deviceName = devices[model.DeviceKey{Station: g.stationID, DeviceId: g.deviceID}].DeviceName
		}
	}

	sort.Slice(fillGroups, func(i, j int) bool {
		return fillGroups[i].sortKey() < fillGroups[j].sortKey()
	})
	samples := make([]*iecscope.CountSample, 0, len(buckets)*len(fillGroups))
	for _, ts := range buckets {
		for _, g := range fillGroups {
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
	return &iecscope.QuerySinglePointAlarmCountStatsRes{
		Samples: samples,
	}, nil
}

// collect 按分组维度下推 PARTITION BY tag + INTERVAL 统计告警事件条数。
func (l *QuerySinglePointAlarmCountStatsLogic) collect(filter scopeFilter, ioaValue *bool, group EnergyGroup, granularity TimeGranularity, start, end time.Time) ([]statRow, error) {
	spec := buildCountStatsQuerySpec(group)
	query := l.svcCtx.DB.From(singlePointAlarmEventStable).Select(spec.selects...)
	query = filter.apply(query)
	query = applyTimeRange(query, start, end)
	if ioaValue != nil {
		if *ioaValue {
			query = query.Where(goqu.L("ioa_value = TRUE"))
		} else {
			query = query.Where(goqu.L("ioa_value = FALSE"))
		}
	}
	var rows []statRow
	suffix := partitionClause(spec.partitionCols, countIntervalClause(granularity))
	if err := l.svcCtx.DB.ScanStructsSuffix(l.ctx, query, suffix, &rows); err != nil {
		return nil, dbError(err)
	}
	return rows, nil
}
