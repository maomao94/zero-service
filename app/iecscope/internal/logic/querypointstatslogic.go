package logic

import (
	"context"
	"time"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"
	"zero-service/common/dbx"
	"zero-service/common/errx"
	"zero-service/common/tsdbx"
	"zero-service/model"
	"zero-service/third_party/extproto"

	"github.com/doug-martin/goqu/v9"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/mr"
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
// 使用 keyset pagination（游标分页）实现稳定、高效的分页：
//   - ORDER BY + LIMIT pageSize+1 下推 TDengine（无 OFFSET）
//   - 游标携带上一页最后一条的排序键值（data_count/last_ts）+ point_id
//   - WHERE 条件基于游标过滤，性能不受翻页深度影响
func (l *QueryPointStatsLogic) QueryPointStats(in *iecscope.QueryPointStatsReq) (*iecscope.QueryPointStatsRes, error) {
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
	lastBefore, err := parseTimeParam("lastTsBefore", in.GetLastTsBefore())
	if err != nil {
		return nil, err
	}
	pageSize, err := normalizePageSize(in.GetPageSize(), defaultPageSize, maxPageSize)
	if err != nil {
		return nil, err
	}
	order, err := parsePointStatsOrder(in.GetOrder())
	if err != nil {
		return nil, err
	}
	cursor, err := decodePointStatsCursor(in.GetPageToken())
	if err != nil {
		return nil, err
	}
	// 校验游标类型必须与当前排序一致（防止用户混用不同排序的游标）
	if cursor.PointID != "" && cursor.Order != order {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PAGINATION_INVALID, "pageToken 与当前排序方式不匹配")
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

	// 应用 keyset WHERE 条件（仅默认 point_id 排序）
	if order == iecscope.PointStatsOrder_POINT_STATS_ORDER_UNSPECIFIED {
		if whereExpr := buildPointStatsKeysetWhere(cursor); whereExpr != nil {
			query = query.Where(whereExpr)
		}
	}

	query = query.GroupBy(tsdbx.TBName())

	// 合并 HAVING 条件：keyset 条件（非默认排序） + 断流过滤
	var havingExprs []goqu.Expression
	if keysetHaving := buildPointStatsKeysetHaving(cursor, order); keysetHaving != nil {
		havingExprs = append(havingExprs, keysetHaving)
	}
	if !lastBefore.IsZero() {
		// 断流过滤：筛选最后上报早于指定时间的点位
		havingExprs = append(havingExprs, goqu.L("LAST(ts) < ?", formatMicroTime(lastBefore)))
	}
	if len(havingExprs) > 0 {
		query = query.Having(havingExprs...)
	}

	switch order {
	case iecscope.PointStatsOrder_POINT_STATS_ORDER_DATA_COUNT_DESC:
		query = query.Order(goqu.C("data_count").Desc(), goqu.C("tag_point_id").Asc())
	case iecscope.PointStatsOrder_POINT_STATS_ORDER_LAST_TS_ASC:
		query = query.Order(goqu.C("last_ts").Asc(), goqu.C("tag_point_id").Asc())
	case iecscope.PointStatsOrder_POINT_STATS_ORDER_LAST_TS_DESC:
		query = query.Order(goqu.C("last_ts").Desc(), goqu.C("tag_point_id").Asc())
	default:
		query = query.Order(goqu.C("tag_point_id").Asc())
	}
	// LIMIT pageSize+1 用于探测是否还有下一页；使用 keyset pagination，无需 OFFSET。
	query = query.Limit(uint(pageSize + 1))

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
			},
		})
	}

	fillLastValues(l.ctx, l.svcCtx, page, start, end)

	items := make([]*iecscope.PointStat, 0, len(page))
	for _, row := range page {
		items = append(items, row.stat)
	}

	// 生成下一页游标（keyset pagination）
	var nextPageToken string
	if hasMore {
		lastRow := page[len(page)-1]
		nextCursor := pointStatsCursor{
			Order:     order,
			DataCount: lastRow.stat.DataCount,
			LastTs:    lastRow.last.UnixMicro(),
			PointID:   lastRow.stat.PointId,
		}
		var err error
		nextPageToken, err = encodePointStatsCursor(nextCursor)
		if err != nil {
			// 编码失败不应该影响当前页返回，记录日志即可
			l.Logger.Errorf("encode next page cursor failed: %v", err)
		}
	}

	return &iecscope.QueryPointStatsRes{
		Items:         items,
		NextPageToken: nextPageToken,
	}, nil
}

// fillLastValues 为当前页点位补充统计窗口内的最新值与设备名称。
//
// last_value 必须与 last_ts 取自同一 [start, end] 窗口，否则历史区间统计会
// 返回「窗口最后上报时间 + 当前全局最新值」的错位组合。
func fillLastValues(ctx context.Context, svcCtx *svc.ServiceContext, rows []pointStatRow, start, end time.Time) {
	if len(rows) == 0 {
		return
	}
	info := rows[0].info
	ids := make([]string, 0, len(rows))
	deviceKeys := make([]model.DeviceKey, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.stat.GetPointId())
		deviceKeys = append(deviceKeys, model.DeviceKey{Station: row.stat.GetStationId(), DeviceId: row.stat.GetDeviceId()})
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
	query = applyTimeRange(query, start, end)

	// 最新值、点位名称与设备名称互不依赖，并发查询；名称查询失败不影响主流程。
	var (
		result       []statRow
		scanErr      error
		pointNames   map[string]string
		pointNameErr error
		devices      map[model.DeviceKey]model.IecDevice
		deviceErr    error
	)
	mr.FinishVoid(
		func() {
			scanErr = svcCtx.DB.ScanStructsSuffix(ctx, query, tsdbx.PartitionByTBNameClause, &result)
		},
		func() {
			pointNames, pointNameErr = svcCtx.DevicePointMappingStore.FindPointNamesByPointIDs(ctx, ids)
			if pointNameErr != nil {
				logx.WithContext(ctx).Errorf("fill last values | 查询点位名称失败, reason: %s", pointNameErr.Error())
			}
		},
		func() {
			devices, deviceErr = svcCtx.IecDeviceStore.FindByKeys(ctx, deviceKeys)
			if deviceErr != nil {
				logx.WithContext(ctx).Errorf("fill last values | 查询设备名称失败, reason: %s", deviceErr.Error())
			}
		},
	)
	// 点位名称只存关系库，即使时序库无数据也照常返回。
	for _, item := range rows {
		item.stat.PointName = pointNames[item.stat.GetPointId()]
	}
	if scanErr != nil {
		logx.WithContext(ctx).Errorf("fill last values | 最新值补齐查询失败, reason: %s", scanErr.Error())
		return
	}
	byID := make(map[string]statRow, len(result))
	for _, row := range result {
		byID[row.PointID] = row
	}
	for _, item := range rows {
		row, ok := byID[item.stat.GetPointId()]
		if !ok {
			continue
		}
		item.stat.DeviceId = row.DeviceID
		item.stat.DeviceName = devices[model.DeviceKey{Station: row.StationID, DeviceId: row.DeviceID}].DeviceName
		item.stat.BusinessType = row.BusinessType
		if info.valueColumn != "" {
			item.stat.LastValue = valueFloat(row.LastValue)
		}
		item.stat.LastValueType = info.valueType
	}
}
