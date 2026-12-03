package logic

import (
	"context"
	"fmt"
	"sort"
	"time"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"
	"zero-service/common/tsdbx"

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

// analogAgg 单个分组单个窗口的模拟量聚合中间结果。
type analogAgg struct {
	ts          time.Time
	stationID   string
	linkID      string
	pointID     string
	avgWeighted float64
	avgSamples  int64
	max         float64
	min         float64
	hasValue    bool
	sampleCount int64
	pointSet    map[string]struct{}
}

// QueryAnalogStats 按窗口统计模拟量均值/极值/条数。
func (l *QueryAnalogStatsLogic) QueryAnalogStats(in *iecscope.QueryAnalogStatsReq) (*iecscope.QueryAnalogStatsRes, error) {
	filter, err := parseScope(in.GetScope())
	if err != nil {
		return nil, err
	}
	if in.PointType == nil {
		return nil, paramMissing("pointType 不能为空")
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
	cursor, err := decodePrefixedCursor(in.GetPageToken(), "a:")
	if err != nil {
		return nil, err
	}

	aggs := map[string]*analogAgg{}
	if err := l.collect(info, filter, group, start, end, interval, aggs); err != nil {
		return nil, err
	}

	items := make([]windowItem[*iecscope.AnalogSample], 0, len(aggs))
	for _, agg := range aggs {
		items = append(items, windowItem[*iecscope.AnalogSample]{
			key: energyKey(agg.ts, agg.stationID, agg.linkID, agg.pointID),
			value: &iecscope.AnalogSample{
				Ts:          formatSecondTime(agg.ts),
				StationId:   agg.stationID,
				LinkId:      agg.linkID,
				PointId:     agg.pointID,
				Avg:         energyAverage(agg),
				Max:         agg.max,
				Min:         agg.min,
				SampleCount: agg.sampleCount,
				PointCount:  int64(len(agg.pointSet)),
			},
		})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].key < items[j].key })
	samples, nextPageToken := paginateWindowItems(items, cursor, "a:", pageSize)
	return &iecscope.QueryAnalogStatsRes{
		Samples:       samples,
		NextPageToken: nextPageToken,
	}, nil
}

// collect 采集每个点位每个窗口的均值/极值/条数，分组汇总在 Go 侧完成。
func (l *QueryAnalogStatsLogic) collect(info pointTypeInfo, filter scopeFilter, group iecscope.EnergyGroup, start, end time.Time, interval time.Duration, aggs map[string]*analogAgg) error {
	selects := append(pointTags(),
		tsdbx.WStart().As("ts"),
		goqu.L(fmt.Sprintf("AVG(CAST(%s AS DOUBLE))", info.valueColumn)).As("avg_value"),
		goqu.L(fmt.Sprintf("MAX(CAST(%s AS DOUBLE))", info.valueColumn)).As("max_value"),
		goqu.L(fmt.Sprintf("MIN(CAST(%s AS DOUBLE))", info.valueColumn)).As("min_value"),
		// 用 COUNT(值列) 作权重：AVG/MAX/MIN 均跳过 NULL，若用 COUNT(*) 会在值列出现
		// NULL 时稀释加权均值。当前写入链路必写主值列，此处是口径防御。
		goqu.L(fmt.Sprintf("COUNT(%s)", info.valueColumn)).As("sample_count"),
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
		count := rowInt64(row, "sample_count")
		avg := rowFloat(row, "avg_value")
		maxValue := rowFloat(row, "max_value")
		minValue := rowFloat(row, "min_value")
		pointID := pointIDOfRow(row)
		agg := ensureAnalogAgg(aggs, group, rowTime(row, "ts"), rowString(row, "station_id"), rowString(row, "link_id"), pointID)
		agg.sampleCount += count
		agg.pointSet[pointID] = struct{}{}
		if count > 0 {
			agg.avgWeighted += avg * float64(count)
			agg.avgSamples += count
		}
		if !agg.hasValue || maxValue > agg.max {
			agg.max = maxValue
		}
		if !agg.hasValue || minValue < agg.min {
			agg.min = minValue
		}
		agg.hasValue = true
	}
	return nil
}

// ensureAnalogAgg 获取或初始化分组窗口聚合。
func ensureAnalogAgg(aggs map[string]*analogAgg, group iecscope.EnergyGroup, ts time.Time, stationID, linkID, pointID string) *analogAgg {
	key, groupedStation, groupedLink, groupedPoint := energyGroupKey(group, stationID, linkID, pointID)
	fullKey := formatBucketKey(ts) + "|" + key
	agg, ok := aggs[fullKey]
	if !ok {
		agg = &analogAgg{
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

// parseAnalogPointType 解析模拟量统计的点位类型，仅允许三种模拟量。
func parseAnalogPointType(pointType iecscope.PointType) (pointTypeInfo, error) {
	switch pointType {
	case iecscope.PointType_POINT_TYPE_MEASURED_SCALED,
		iecscope.PointType_POINT_TYPE_MEASURED_NORMAL,
		iecscope.PointType_POINT_TYPE_MEASURED_FLOAT:
		return parsePointType(pointType)
	default:
		return pointTypeInfo{}, paramInvalid("pointType 仅支持 MEASURED_SCALED / MEASURED_NORMAL / MEASURED_FLOAT")
	}
}

// energyAverage 返回按样本数加权的平均值。
func energyAverage(agg *analogAgg) float64 {
	if agg.avgSamples == 0 {
		return 0
	}
	return agg.avgWeighted / float64(agg.avgSamples)
}
