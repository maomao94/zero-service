package logic

import (
	"context"
	"time"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"
	"zero-service/common/dbx"
	"zero-service/common/tsdbx"
	"zero-service/model"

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
//
// 排序与分页完全下推 TDengine：ORDER BY + LIMIT pageSize+1 OFFSET offset，
// Go 侧不再重复排序，也不拉回 offset 之前的数据。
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

	selects := []any{
		tsdbx.TBName().As("table_name"),
		goqu.C("tag_point_id").As("point_id"),
		goqu.C("tag_station").As("station_id"),
		goqu.C("tag_link_id").As("link_id"),
		goqu.C("tag_device_id").As("device_id"),
		goqu.C("tag_business_type").As("business_type"),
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
	// LIMIT pageSize+1 用于探测是否还有下一页；OFFSET 由 TDengine 跳过，
	// Go 侧只拿到当前页数据。
	query = query.Limit(uint(pageSize + 1)).Offset(uint(offset))

	var rows []statRow
	if err := l.svcCtx.DB.ScanStructs(l.ctx, query, &rows); err != nil {
		return nil, dbError(err)
	}
	rows, hasMore := dbx.TrimProbeRows(rows, pageSize)
	page := make([]pointStatRow, 0, len(rows))
	for _, row := range rows {
		first := valueTime(row.FirstTs)
		last := valueTime(row.LastTs)
		dataCount := valueInt64(row.DataCount)
		page = append(page, pointStatRow{
			info:  info,
			first: first,
			last:  last,
			stat: &iecscope.PointStat{
				PointId:      row.PointID,
				StationId:    row.StationID,
				LinkId:       row.LinkID,
				DeviceId:     row.DeviceID,
				BusinessType: row.BusinessType,
				PointType:    info.pointType,
				DataCount:    dataCount,
				InvalidCount: valueInt64(row.InvalidCount),
				FirstTs:      formatSecondTime(first),
				LastTs:       formatSecondTime(last),
				Found:        dataCount > 0,
			},
		})
	}

	fillLastValues(l.ctx, l.svcCtx, page)

	items := make([]*iecscope.PointStat, 0, len(page))
	for _, row := range page {
		items = append(items, row.stat)
	}
	nextPageToken := dbx.NextOffsetToken(offset, pageSize, hasMore)
	return &iecscope.QueryPointStatsRes{
		Items:         items,
		NextPageToken: nextPageToken,
	}, nil
}

// fillLastValues 为当前页点位补充最新值与设备名称。
func fillLastValues(ctx context.Context, svcCtx *svc.ServiceContext, rows []pointStatRow) {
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
	)
	if info.valueColumn != "" {
		selects = append(selects, tsdbx.LastRow(info.valueColumn).As("last_value"))
	}
	query := svcCtx.DB.From(info.stable).
		Select(selects...).
		Where(goqu.C("tag_point_id").In(ids))
	var result []statRow
	if err := svcCtx.DB.ScanStructsSuffix(ctx, query, tsdbx.PartitionByTBNameClause, &result); err != nil {
		logx.WithContext(ctx).Errorf("fill last values | 最新值补齐查询失败, reason: %s", err.Error())
		return
	}
	byID := make(map[string]statRow, len(result))
	deviceKeys := make([]model.DeviceKey, 0, len(result))
	for _, row := range result {
		byID[row.PointID] = row
		deviceKeys = append(deviceKeys, deviceKeyOf(row.StationID, row.DeviceID))
	}
	names := deviceNameMap(ctx, svcCtx, deviceKeys)
	for _, item := range rows {
		row, ok := byID[item.stat.GetPointId()]
		if !ok {
			continue
		}
		item.stat.Found = true
		item.stat.DeviceId = row.DeviceID
		item.stat.DeviceName = names[deviceKeyOf(row.StationID, row.DeviceID)]
		item.stat.BusinessType = row.BusinessType
		if info.valueColumn != "" {
			item.stat.LastValue = valueFloat(row.LastValue)
		}
		item.stat.LastValueType = info.valueType
	}
}
