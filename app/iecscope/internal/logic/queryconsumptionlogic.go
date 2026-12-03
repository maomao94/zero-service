package logic

import (
	"context"
	"sort"
	"time"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"
	"zero-service/common/tsdbx"

	"github.com/doug-martin/goqu/v9"
	"github.com/zeromicro/go-zero/core/logx"
)

// QueryConsumptionLogic 累计量统计。
type QueryConsumptionLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewQueryConsumptionLogic 创建累计量统计。
func NewQueryConsumptionLogic(ctx context.Context, svcCtx *svc.ServiceContext) *QueryConsumptionLogic {
	return &QueryConsumptionLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// consumptionAgg 单个分组单个窗口的累计量聚合中间结果。
type consumptionAgg struct {
	ts          time.Time
	stationID   string
	linkID      string
	pointID     string
	consumption float64
	sampleCount int64
	pointSet    map[string]struct{}
	reset       bool
}

// QueryConsumption 按窗口统计累计量差值（用电量等）。
//
// 窗口差值 = LAST(counter_reading) - FIRST(counter_reading)；
// 复位（差值为负）、进位或人工调整的窗口差值丢弃并标记 counter_reset。
func (l *QueryConsumptionLogic) QueryConsumption(in *iecscope.QueryConsumptionReq) (*iecscope.QueryConsumptionRes, error) {
	filter, err := parseScope(in.GetScope())
	if err != nil {
		return nil, err
	}
	// 接口只统计累计量点位，类型固定，调用方无需传 point_type。
	info, err := parsePointType(iecscope.PointType_POINT_TYPE_COUNTER)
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
		return nil, paramMissing("累计量统计必须提供 startTime 与 endTime")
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
	if group == iecscope.EnergyGroup_ENERGY_GROUP_POINT && len(filter.pointIDs) == 0 {
		return nil, paramMissing("group_by=POINT 时 scope.point_ids 必填")
	}
	if err := validateStatsWindows(start, end, interval, group, len(filter.pointIDs)); err != nil {
		return nil, err
	}
	pageSize, err := normalizePageSize(in.GetPageSize(), defaultEnergyPageSize, maxEnergyPageSize)
	if err != nil {
		return nil, err
	}
	cursor, err := decodePrefixedCursor(in.GetPageToken(), "c:")
	if err != nil {
		return nil, err
	}

	aggs := map[string]*consumptionAgg{}
	if err := l.collect(info, filter, group, start, end, interval, aggs); err != nil {
		return nil, err
	}

	items := make([]windowItem[*iecscope.ConsumptionSample], 0, len(aggs))
	for _, agg := range aggs {
		items = append(items, windowItem[*iecscope.ConsumptionSample]{
			key: energyKey(agg.ts, agg.stationID, agg.linkID, agg.pointID),
			value: &iecscope.ConsumptionSample{
				Ts:           formatSecondTime(agg.ts),
				StationId:    agg.stationID,
				LinkId:       agg.linkID,
				PointId:      agg.pointID,
				Consumption:  agg.consumption,
				SampleCount:  agg.sampleCount,
				PointCount:   int64(len(agg.pointSet)),
				CounterReset: agg.reset,
			},
		})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].key < items[j].key })
	samples, nextPageToken := paginateWindowItems(items, cursor, "c:", pageSize)
	return &iecscope.QueryConsumptionRes{
		Samples:       samples,
		NextPageToken: nextPageToken,
	}, nil
}

// collect 采集每个点位每个窗口的累计量首末值，窗口差值在 Go 侧汇总。
func (l *QueryConsumptionLogic) collect(info pointTypeInfo, filter scopeFilter, group iecscope.EnergyGroup, start, end time.Time, interval time.Duration, aggs map[string]*consumptionAgg) error {
	selects := append(pointTags(),
		tsdbx.WStart().As("ts"),
		goqu.L("FIRST(counter_reading)").As("first_value"),
		goqu.L("LAST(counter_reading)").As("last_value"),
		goqu.L("COUNT(*)").As("sample_count"),
		goqu.L("MAX(CAST(has_carry AS INT))").As("has_carry"),
		goqu.L("MAX(CAST(is_adjusted AS INT))").As("is_adjusted"),
	)
	query := l.svcCtx.DB.From(info.stable).Select(selects...)
	query = filter.apply(query)
	query = applyTimeRange(query, start, end)
	suffix := tsdbx.PartitionByTBNameClause + " " + energyIntervalClause(interval)
	rows, err := l.svcCtx.DB.RunSuffix(l.ctx, query, suffix)
	if err != nil {
		return dbError(err)
	}
	for _, row := range rows {
		first := rowFloat(row, "first_value")
		last := rowFloat(row, "last_value")
		delta := last - first
		reset := delta < 0 || rowInt64(row, "has_carry") > 0 || rowInt64(row, "is_adjusted") > 0
		pointID := pointIDOfRow(row)
		agg := ensureConsumptionAgg(aggs, group, rowTime(row, "ts"), rowString(row, "station_id"), rowString(row, "link_id"), pointID)
		agg.sampleCount += rowInt64(row, "sample_count")
		agg.pointSet[pointID] = struct{}{}
		if reset {
			agg.reset = true
		} else {
			agg.consumption += delta
		}
	}
	return nil
}

// ensureConsumptionAgg 获取或初始化分组窗口聚合。
func ensureConsumptionAgg(aggs map[string]*consumptionAgg, group iecscope.EnergyGroup, ts time.Time, stationID, linkID, pointID string) *consumptionAgg {
	key, groupedStation, groupedLink, groupedPoint := energyGroupKey(group, stationID, linkID, pointID)
	fullKey := formatBucketKey(ts) + "|" + key
	agg, ok := aggs[fullKey]
	if !ok {
		agg = &consumptionAgg{
			ts:        ts,
			stationID: groupedStation,
			linkID:    groupedLink,
			pointID:   groupedPoint,
			pointSet:  map[string]struct{}{},
		}
		aggs[fullKey] = agg
	}
	return agg
}
