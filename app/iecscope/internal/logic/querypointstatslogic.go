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

// QueryPointStatsLogic 点位统计。
type QueryPointStatsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewQueryPointStatsLogic 创建点位统计。
func NewQueryPointStatsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *QueryPointStatsLogic {
	return &QueryPointStatsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// pointStatRow 点位统计中间结果。
type pointStatRow struct {
	info  pointTypeInfo
	stat  *iecscope.PointStat
	first time.Time
	last  time.Time
}

// QueryPointStats 在单一点位类型下统计每个点位的数据量、首末时间、无效条数与最新值。
func (l *QueryPointStatsLogic) QueryPointStats(in *iecscope.QueryPointStatsReq) (*iecscope.QueryPointStatsRes, error) {
	filter, err := parseScope(in.GetScope())
	if err != nil {
		return nil, err
	}
	if in.PointType == nil {
		return nil, paramMissing("pointType 不能为空")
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
	lastBefore, err := parseTimeParam("lastTsBefore", in.GetLastTsBefore())
	if err != nil {
		return nil, err
	}
	pageSize, err := normalizePageSize(in.GetPageSize(), defaultPageSize, maxPageSize)
	if err != nil {
		return nil, err
	}
	offset, err := decodeOffset(in.GetPageToken())
	if err != nil {
		return nil, err
	}
	if offset > maxPointStatsOffset {
		return nil, paramRange("pageToken 偏移不能超过 %d", maxPointStatsOffset)
	}

	limit := offset + pageSize + 1
	selects := []any{
		tsdbx.TBName().As("table_name"),
		goqu.C("tag_point_id").As("point_id"),
		goqu.C("tag_station").As("station_id"),
		goqu.C("tag_link_id").As("link_id"),
		goqu.L("COUNT(*)").As("data_count"),
		goqu.L("FIRST(ts)").As("first_ts"),
		goqu.L("LAST(ts)").As("last_ts"),
	}
	if info.hasColumn("iv") {
		selects = append(selects, goqu.L("SUM(CASE WHEN iv THEN 1 ELSE 0 END)").As("invalid_count"))
	} else if info.hasColumn("is_invalid") {
		selects = append(selects, goqu.L("SUM(CASE WHEN is_invalid THEN 1 ELSE 0 END)").As("invalid_count"))
	}

	query := l.svcCtx.DB.From(info.stable).Select(selects...)
	query = filter.apply(query)
	query = applyTimeRange(query, start, end)
	if !lastBefore.IsZero() {
		query = query.Having(goqu.L("LAST(ts) < ?", formatMicroTime(lastBefore)))
	}
	query = query.GroupBy(tsdbx.TBName())
	switch in.GetOrder() {
	case iecscope.PointStatsOrder_POINT_STATS_ORDER_DATA_COUNT_DESC:
		query = query.Order(goqu.C("data_count").Desc(), goqu.C("tag_point_id").Asc())
	case iecscope.PointStatsOrder_POINT_STATS_ORDER_LAST_TS_ASC:
		query = query.Order(goqu.C("last_ts").Asc(), goqu.C("tag_point_id").Asc())
	case iecscope.PointStatsOrder_POINT_STATS_ORDER_LAST_TS_DESC:
		query = query.Order(goqu.C("last_ts").Desc(), goqu.C("tag_point_id").Asc())
	default:
		query = query.Order(goqu.C("tag_point_id").Asc())
	}
	query = query.Limit(uint(limit))

	rows, err := l.svcCtx.DB.Run(l.ctx, query)
	if err != nil {
		return nil, dbError(err)
	}
	collected := make([]pointStatRow, 0, len(rows))
	for _, row := range rows {
		first := rowTime(row, "first_ts")
		last := rowTime(row, "last_ts")
		collected = append(collected, pointStatRow{
			info:  info,
			first: first,
			last:  last,
			stat: &iecscope.PointStat{
				PointId:      pointIDOfRow(row),
				StationId:    tagString(row, "station_id", "tag_station"),
				LinkId:       tagString(row, "link_id", "tag_link_id"),
				PointType:    info.pointType,
				DataCount:    rowInt64(row, "data_count"),
				InvalidCount: rowInt64(row, "invalid_count"),
				FirstTs:      formatSecondTime(first),
				LastTs:       formatSecondTime(last),
				Found:        rowInt64(row, "data_count") > 0,
			},
		})
	}

	sortPointStats(collected, in.GetOrder())
	if offset > len(collected) {
		offset = len(collected)
	}
	endIndex := offset + pageSize
	if endIndex > len(collected) {
		endIndex = len(collected)
	}
	page := collected[offset:endIndex]
	fillLastValues(l.ctx, l.svcCtx.DB, page)

	items := make([]*iecscope.PointStat, 0, len(page))
	for _, row := range page {
		items = append(items, row.stat)
	}
	nextPageToken := ""
	if endIndex < len(collected) {
		nextPageToken = encodeOffset(endIndex)
	}
	return &iecscope.QueryPointStatsRes{
		Items:         items,
		NextPageToken: nextPageToken,
	}, nil
}

// sortPointStats 按请求的排序方式排序点位统计结果。
func sortPointStats(rows []pointStatRow, order iecscope.PointStatsOrder) {
	sort.Slice(rows, func(i, j int) bool {
		switch order {
		case iecscope.PointStatsOrder_POINT_STATS_ORDER_DATA_COUNT_DESC:
			if rows[i].stat.GetDataCount() != rows[j].stat.GetDataCount() {
				return rows[i].stat.GetDataCount() > rows[j].stat.GetDataCount()
			}
		case iecscope.PointStatsOrder_POINT_STATS_ORDER_LAST_TS_ASC:
			if !rows[i].last.Equal(rows[j].last) {
				return rows[i].last.Before(rows[j].last)
			}
		case iecscope.PointStatsOrder_POINT_STATS_ORDER_LAST_TS_DESC:
			if !rows[i].last.Equal(rows[j].last) {
				return rows[i].last.After(rows[j].last)
			}
		}
		return rows[i].stat.GetPointId() < rows[j].stat.GetPointId()
	})
}

// fillLastValues 为当前页点位补充最新值与设备标识。
func fillLastValues(ctx context.Context, db *tsdbx.DB, rows []pointStatRow) {
	if len(rows) == 0 {
		return
	}
	info := rows[0].info
	ids := make([]string, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.stat.GetPointId())
	}
	selects := append(pointTags(),
		tsdbx.LastRow("ts").As("last_ts"),
		tsdbx.LastRow("device_id").As("device_id"),
	)
	if info.valueColumn != "" {
		selects = append(selects, tsdbx.LastRow(info.valueColumn).As("last_value"))
	}
	query := db.From(info.stable).
		Select(selects...).
		Where(goqu.C("tag_point_id").In(ids))
	result, err := db.RunSuffix(ctx, query, tsdbx.PartitionByTBNameClause)
	if err != nil {
		logx.WithContext(ctx).Errorf("fill last values | 最新值补齐查询失败, reason: %s", err.Error())
		return
	}
	byID := make(map[string]tsdbx.Row, len(result))
	for _, row := range result {
		byID[pointIDOfRow(row)] = row
	}
	for _, item := range rows {
		row, ok := byID[item.stat.GetPointId()]
		if !ok {
			continue
		}
		item.stat.Found = true
		item.stat.DeviceId = rowString(row, "device_id")
		if info.valueColumn != "" {
			item.stat.LastValue = rowFloat(row, "last_value")
		}
		item.stat.LastValueType = info.valueType
	}
}
