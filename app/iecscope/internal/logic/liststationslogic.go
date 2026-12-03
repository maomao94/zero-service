package logic

import (
	"context"
	"sort"
	"strings"
	"time"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"
	"zero-service/common/carbonx"
	"zero-service/common/tsdbx"

	"github.com/doug-martin/goqu/v9"
	"github.com/zeromicro/go-zero/core/logx"
)

// ListStationsLogic 站点目录查询。
type ListStationsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListStationsLogic 创建站点目录查询。
func NewListStationsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListStationsLogic {
	return &ListStationsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// stationAgg 站点聚合中间结果。
type stationAgg struct {
	pointCount  int64
	activeCount int64
	dataCount   int64
	first       time.Time
	last        time.Time
	links       map[string]struct{}
}

// ListStations 统计站点下的装置数、点位数、活跃点位、数据量与首末上报时间。
func (l *ListStationsLogic) ListStations(in *iecscope.ListStationsReq) (*iecscope.ListStationsRes, error) {
	station := strings.TrimSpace(in.GetStationId())
	if station != "" && !validStation(station) {
		return nil, paramInvalid("stationId 不合法")
	}
	types, err := typesFromList(in.GetPointTypes())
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
	activeWindow, err := parseDurationParam("activeWindow", in.GetActiveWindow(), defaultActiveWindow)
	if err != nil {
		return nil, err
	}

	filter := scopeFilter{stationID: station}
	// 活跃窗口边界必须用业务时区当前时间，裸 time.Now() 在 UTC 容器里会把边界平移 8 小时。
	activeSince := carbonx.NowAdd(-activeWindow)
	aggs := map[string]*stationAgg{}

	for _, info := range types {
		// 点位与装置数量：先按子表去重，再按站点 + 链路聚合。
		inner := l.svcCtx.DB.From(info.stable).
			Select(tsdbx.TBName(), goqu.C("tag_station"), goqu.C("tag_link_id")).
			Distinct()
		inner = filter.apply(inner)
		outer := l.svcCtx.DB.FromSub(inner, "t").
			Select(
				goqu.C("tag_station").As("station_id"),
				goqu.C("tag_link_id").As("link_id"),
				goqu.L("COUNT(*)").As("point_count"),
			).
			GroupBy(goqu.C("tag_station"), goqu.C("tag_link_id"))
		rows, err := l.svcCtx.DB.Run(l.ctx, outer)
		if err != nil {
			return nil, dbError(err)
		}
		for _, row := range rows {
			agg := ensureStationAgg(aggs, rowString(row, "station_id"))
			agg.pointCount += rowInt64(row, "point_count")
			agg.links[rowString(row, "link_id")] = struct{}{}
		}

		// 数据量与首末时间。
		dataQuery := l.svcCtx.DB.From(info.stable).
			Select(
				goqu.C("tag_station").As("station_id"),
				goqu.L("COUNT(*)").As("data_count"),
				goqu.L("FIRST(ts)").As("first_ts"),
				goqu.L("LAST(ts)").As("last_ts"),
			).
			GroupBy(goqu.C("tag_station"))
		dataQuery = filter.apply(dataQuery)
		dataQuery = applyTimeRange(dataQuery, start, end)
		rows, err = l.svcCtx.DB.Run(l.ctx, dataQuery)
		if err != nil {
			return nil, dbError(err)
		}
		for _, row := range rows {
			agg := ensureStationAgg(aggs, rowString(row, "station_id"))
			agg.dataCount += rowInt64(row, "data_count")
			agg.first = minTime(agg.first, rowTime(row, "first_ts"))
			agg.last = maxTime(agg.last, rowTime(row, "last_ts"))
		}

		// 活跃点位数。
		activeInner := l.svcCtx.DB.From(info.stable).
			Select(tsdbx.TBName(), goqu.C("tag_station")).
			Where(goqu.C("ts").Gte(formatMicroTime(activeSince))).
			Distinct()
		activeInner = filter.apply(activeInner)
		activeQuery := l.svcCtx.DB.FromSub(activeInner, "t").
			Select(
				goqu.C("tag_station").As("station_id"),
				goqu.L("COUNT(*)").As("active_point_count"),
			).
			GroupBy(goqu.C("tag_station"))
		rows, err = l.svcCtx.DB.Run(l.ctx, activeQuery)
		if err != nil {
			return nil, dbError(err)
		}
		for _, row := range rows {
			agg := ensureStationAgg(aggs, rowString(row, "station_id"))
			agg.activeCount += rowInt64(row, "active_point_count")
		}
	}

	stationIDs := make([]string, 0, len(aggs))
	for stationID := range aggs {
		stationIDs = append(stationIDs, stationID)
	}
	sort.Strings(stationIDs)

	// 站点目录是整体聚合结果，一次性返回全部站点，不做分页。
	items := make([]*iecscope.StationItem, 0, len(stationIDs))
	for _, stationID := range stationIDs {
		agg := aggs[stationID]
		items = append(items, &iecscope.StationItem{
			StationId:        stationID,
			LinkCount:        int64(len(agg.links)),
			PointCount:       agg.pointCount,
			ActivePointCount: agg.activeCount,
			DataCount:        agg.dataCount,
			FirstTs:          formatSecondTime(agg.first),
			LastTs:           formatSecondTime(agg.last),
		})
	}
	return &iecscope.ListStationsRes{Items: items}, nil
}

// ensureStationAgg 获取或初始化站点聚合。
func ensureStationAgg(aggs map[string]*stationAgg, stationID string) *stationAgg {
	agg, ok := aggs[stationID]
	if !ok {
		agg = &stationAgg{links: map[string]struct{}{}}
		aggs[stationID] = agg
	}
	return agg
}

// minTime 返回较早的非零时间。
func minTime(current, candidate time.Time) time.Time {
	if candidate.IsZero() {
		return current
	}
	if current.IsZero() || candidate.Before(current) {
		return candidate
	}
	return current
}

// maxTime 返回较晚的非零时间。
func maxTime(current, candidate time.Time) time.Time {
	if candidate.IsZero() {
		return current
	}
	if current.IsZero() || candidate.After(current) {
		return candidate
	}
	return current
}
