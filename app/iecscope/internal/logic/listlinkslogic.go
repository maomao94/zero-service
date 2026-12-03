package logic

import (
	"context"
	"sort"
	"strings"
	"time"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"
	"zero-service/common/carbonx"
	"zero-service/common/iec104/util"
	"zero-service/common/tsdbx"

	"github.com/doug-martin/goqu/v9"
	"github.com/zeromicro/go-zero/core/logx"
)

// ListLinksLogic 装置目录查询。
type ListLinksLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListLinksLogic 创建装置目录查询。
func NewListLinksLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListLinksLogic {
	return &ListLinksLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// linkAgg 装置聚合中间结果。
type linkAgg struct {
	stationID   string
	linkID      string
	pointCount  int64
	activeCount int64
	dataCount   int64
	first       time.Time
	last        time.Time
}

// ListLinks 统计装置（链路）下的点位数、活跃点位、数据量与首末上报时间。
func (l *ListLinksLogic) ListLinks(in *iecscope.ListLinksReq) (*iecscope.ListLinksRes, error) {
	station := strings.TrimSpace(in.GetStationId())
	if station != "" && !validStation(station) {
		return nil, paramInvalid("stationId 不合法")
	}
	linkID := strings.TrimSpace(in.GetLinkId())
	if linkID != "" && !util.ValidLinkID(linkID) {
		return nil, paramInvalid("linkId 格式不合法")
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

	filter := scopeFilter{stationID: station, linkID: linkID}
	// 活跃窗口边界必须用业务时区当前时间，裸 time.Now() 在 UTC 容器里会把边界平移 8 小时。
	activeSince := carbonx.NowAdd(-activeWindow)
	aggs := map[string]*linkAgg{}

	for _, info := range types {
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
			agg := ensureLinkAgg(aggs, rowString(row, "station_id"), rowString(row, "link_id"))
			agg.pointCount += rowInt64(row, "point_count")
		}

		dataQuery := l.svcCtx.DB.From(info.stable).
			Select(
				goqu.C("tag_station").As("station_id"),
				goqu.C("tag_link_id").As("link_id"),
				goqu.L("COUNT(*)").As("data_count"),
				goqu.L("FIRST(ts)").As("first_ts"),
				goqu.L("LAST(ts)").As("last_ts"),
			).
			GroupBy(goqu.C("tag_station"), goqu.C("tag_link_id"))
		dataQuery = filter.apply(dataQuery)
		dataQuery = applyTimeRange(dataQuery, start, end)
		rows, err = l.svcCtx.DB.Run(l.ctx, dataQuery)
		if err != nil {
			return nil, dbError(err)
		}
		for _, row := range rows {
			agg := ensureLinkAgg(aggs, rowString(row, "station_id"), rowString(row, "link_id"))
			agg.dataCount += rowInt64(row, "data_count")
			agg.first = minTime(agg.first, rowTime(row, "first_ts"))
			agg.last = maxTime(agg.last, rowTime(row, "last_ts"))
		}

		activeInner := l.svcCtx.DB.From(info.stable).
			Select(tsdbx.TBName(), goqu.C("tag_station"), goqu.C("tag_link_id")).
			Where(goqu.C("ts").Gte(formatMicroTime(activeSince))).
			Distinct()
		activeInner = filter.apply(activeInner)
		activeQuery := l.svcCtx.DB.FromSub(activeInner, "t").
			Select(
				goqu.C("tag_station").As("station_id"),
				goqu.C("tag_link_id").As("link_id"),
				goqu.L("COUNT(*)").As("active_point_count"),
			).
			GroupBy(goqu.C("tag_station"), goqu.C("tag_link_id"))
		rows, err = l.svcCtx.DB.Run(l.ctx, activeQuery)
		if err != nil {
			return nil, dbError(err)
		}
		for _, row := range rows {
			agg := ensureLinkAgg(aggs, rowString(row, "station_id"), rowString(row, "link_id"))
			agg.activeCount += rowInt64(row, "active_point_count")
		}
	}

	keys := make([]string, 0, len(aggs))
	for key := range aggs {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		left, right := aggs[keys[i]], aggs[keys[j]]
		if left.stationID != right.stationID {
			return left.stationID < right.stationID
		}
		return left.linkID < right.linkID
	})

	// 装置目录是整体聚合结果，一次性返回全部装置，不做分页。
	items := make([]*iecscope.LinkItem, 0, len(keys))
	for _, key := range keys {
		agg := aggs[key]
		items = append(items, &iecscope.LinkItem{
			LinkId:           agg.linkID,
			StationId:        agg.stationID,
			PointCount:       agg.pointCount,
			ActivePointCount: agg.activeCount,
			DataCount:        agg.dataCount,
			FirstTs:          formatSecondTime(agg.first),
			LastTs:           formatSecondTime(agg.last),
		})
	}
	return &iecscope.ListLinksRes{Items: items}, nil
}

// ensureLinkAgg 获取或初始化装置聚合。
func ensureLinkAgg(aggs map[string]*linkAgg, stationID, linkID string) *linkAgg {
	key := stationID + "\x00" + linkID
	agg, ok := aggs[key]
	if !ok {
		agg = &linkAgg{stationID: stationID, linkID: linkID}
		aggs[key] = agg
	}
	return agg
}
