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

// QueryPointStats 在单一点位类型下统计每个点位的数据量、首末时间与最新值。
//
// 使用 keyset pagination（游标分页）实现稳定、高效的分页：
//   - TDengine 按 TBNAME（绑定指纹版本子表）分组并直接下推 ORDER BY + LIMIT pageSize+1（无 OFFSET）
//   - 窗口内无数据的子表返回 COUNT(*)=0 的零分组，同样作为无数据点位参与排序和翻页
//   - 游标携带上一页最后一条的排序键值（data_count/last_ts）+ point_id + binding_hash，允许排序键为 0
//
// 关系字段仅作展示补齐：点位名称/设备名称按当前页时序点位 ID 批量 IN 查询关系库，
// 关系库中不存在该时序点位时不补齐，但点位仍正常返回；
// 站点/链路/设备/业务类型一律以时序库 tag 为准，不用关系库映射反向覆盖。
func (l *QueryPointStatsLogic) QueryPointStats(in *iecscope.QueryPointStatsReq) (*iecscope.QueryPointStatsRes, error) {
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
		goqu.C("tag_point_id").As("point_id"),
		goqu.C("tag_binding_hash").As("binding_hash"),
		goqu.C("tag_station").As("station_id"),
		goqu.C("tag_link_id").As("link_id"),
		goqu.C("tag_device_id").As("device_id"),
		goqu.C("tag_business_type").As("business_type"),
		goqu.L("COUNT(*)").As("data_count"),
		goqu.L("FIRST(ts)").As("first_ts"),
		goqu.L("LAST(ts)").As("last_ts"),
	}

	query := l.svcCtx.DB.From(info.stable).Select(selects...)
	query = filter.apply(query)
	query = applyTimeRange(query, start, end)

	// 应用 keyset WHERE 条件（仅默认 point_id 排序）
	if order == PointStatsOrder_POINT_STATS_ORDER_UNSPECIFIED {
		if whereExpr := buildPointStatsKeysetWhere(cursor); whereExpr != nil {
			query = query.Where(whereExpr)
		}
	}

	query = query.GroupBy(tsdbx.TBName())

	// 合并 HAVING 条件：keyset 条件（非默认排序） + 断流过滤。
	// 不过滤 COUNT(*)=0 的零分组，使其作为窗口内无数据的时序点位正常返回。
	var havingExprs []goqu.Expression
	if keysetHaving := buildPointStatsKeysetHaving(cursor, order); keysetHaving != nil {
		havingExprs = append(havingExprs, keysetHaving)
	}
	if !lastBefore.IsZero() {
		// 断流过滤：最后上报早于指定时间；无数据分组 COUNT(*)=0 同样视为断流。
		havingExprs = append(havingExprs, goqu.Or(
			goqu.L("COUNT(*) = 0"),
			goqu.L("LAST(ts) < ?", formatMicroTime(lastBefore)),
		))
	}
	if len(havingExprs) > 0 {
		query = query.Having(havingExprs...)
	}

	switch order {
	case PointStatsOrder_POINT_STATS_ORDER_DATA_COUNT_DESC:
		query = query.Order(goqu.C("data_count").Desc(), goqu.C("tag_point_id").Asc(), goqu.C("tag_binding_hash").Asc())
	case PointStatsOrder_POINT_STATS_ORDER_LAST_TS_ASC:
		query = query.Order(goqu.C("last_ts").Asc(), goqu.C("tag_point_id").Asc(), goqu.C("tag_binding_hash").Asc())
	case PointStatsOrder_POINT_STATS_ORDER_LAST_TS_DESC:
		query = query.Order(goqu.C("last_ts").Desc(), goqu.C("tag_point_id").Asc(), goqu.C("tag_binding_hash").Asc())
	default:
		query = query.Order(goqu.C("tag_point_id").Asc(), goqu.C("tag_binding_hash").Asc())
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
		page = append(page, pointStatRow{
			info:  info,
			first: first,
			last:  last,
			stat: &iecscope.PointStat{
				PointId:         row.PointID,
				StationId:       row.StationID,
				LinkId:          row.LinkID,
				DeviceId:        row.DeviceID,
				BusinessType:    row.BusinessType,
				PointType:       info.pointType,
				TsdbBindingHash: row.BindingHash,
				DataCount:       valueInt64(row.DataCount),
				FirstTs:         formatSecondTime(first),
				LastTs:          formatSecondTime(last),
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
	if hasMore && len(page) > 0 {
		lastRow := page[len(page)-1]
		nextCursor := pointStatsCursor{
			Order:       order,
			DataCount:   lastRow.stat.DataCount,
			LastTs:      pointStatsLastMicro(lastRow.last),
			PointID:     lastRow.stat.PointId,
			BindingHash: lastRow.stat.TsdbBindingHash,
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

// pointStatsLastMicro 返回点位最后上报时间的微秒值；无数据点位返回 0。
func pointStatsLastMicro(last time.Time) int64 {
	if last.IsZero() {
		return 0
	}
	return last.UnixMicro()
}

// fillLastValues 为当前页点位补充统计窗口内的最新值与关系展示字段（点位名称/设备名称）。
//
// last_value 必须与 last_ts 取自同一 [start, end] 窗口，否则历史区间统计会
// 返回「窗口最后上报时间 + 当前全局最新值」的错位组合。
// 关系字段仅按当前页时序点位 ID / 时序 tag（站点+设备）批量 IN 查询补齐；
// 关系库中不存在的时序点位不补齐关系字段，但仍保留点位本身返回；
// 站点、链路、设备、业务类型全部以时序库 tag 为准，不用关系库映射覆盖。
func fillLastValues(ctx context.Context, svcCtx *svc.ServiceContext, rows []pointStatRow, start, end time.Time) {
	if len(rows) == 0 {
		return
	}
	info := rows[0].info
	ids := make([]string, 0, len(rows))
	hashes := make([]string, 0, len(rows))
	seenIDs := make(map[string]struct{}, len(rows))
	seenHashes := make(map[string]struct{}, len(rows))
	deviceKeys := make([]model.DeviceKey, 0, len(rows))
	seenDevices := make(map[model.DeviceKey]struct{}, len(rows))
	for _, row := range rows {
		pointID := row.stat.GetPointId()
		if _, ok := seenIDs[pointID]; !ok {
			seenIDs[pointID] = struct{}{}
			ids = append(ids, pointID)
		}
		hash := row.stat.GetTsdbBindingHash()
		if _, ok := seenHashes[hash]; !ok {
			seenHashes[hash] = struct{}{}
			hashes = append(hashes, hash)
		}
		key := model.DeviceKey{Station: row.stat.GetStationId(), DeviceId: row.stat.GetDeviceId()}
		if key.DeviceId == "" {
			continue
		}
		if _, ok := seenDevices[key]; !ok {
			seenDevices[key] = struct{}{}
			deviceKeys = append(deviceKeys, key)
		}
	}
	selects := append(pointTags(), tsdbx.LastRow("ts").As("last_ts"))
	if info.valueColumn != "" {
		selects = append(selects, tsdbx.LastRow(info.valueColumn).As("last_value"))
	}
	query := svcCtx.DB.From(info.stable).
		Select(selects...).
		Where(goqu.C("tag_binding_hash").In(hashes))
	query = applyTimeRange(query, start, end)

	var (
		result       []statRow
		scanErr      error
		pointMetas   map[string]model.IecDevicePointMapping
		pointNameErr error
		devices      map[model.DeviceKey]model.IecDevice
		deviceErr    error
	)
	mr.FinishVoid(
		func() {
			scanErr = svcCtx.DB.ScanStructsSuffix(ctx, query, tsdbx.PartitionByTBNameClause, &result)
		},
		func() {
			pointMetas, pointNameErr = svcCtx.DevicePointMappingStore.FindPointMappingsByPointIDs(ctx, ids)
			if pointNameErr != nil {
				logx.WithContext(ctx).Errorf("fill last values | 查询点位名称失败, reason: %s", pointNameErr.Error())
			}
		},
		func() {
			if len(deviceKeys) == 0 || svcCtx.IecDeviceStore == nil {
				return
			}
			devices, deviceErr = svcCtx.IecDeviceStore.FindByKeys(ctx, deviceKeys)
			if deviceErr != nil {
				logx.WithContext(ctx).Errorf("fill last values | 查询设备名称失败, reason: %s", deviceErr.Error())
			}
		},
	)
	if scanErr != nil {
		logx.WithContext(ctx).Errorf("fill last values | 最新值补齐查询失败, reason: %s", scanErr.Error())
	}
	byKey := make(map[string]statRow, len(result))
	for _, row := range result {
		byKey[pointBindingKey(row.PointID, row.BindingHash)] = row
	}
	for i := range rows {
		item := &rows[i]
		if mapping, ok := pointMetas[item.stat.GetPointId()]; ok {
			item.stat.PointName = mapping.PointName.String
			item.stat.RelationBindingHash = mappingBindingHash(&mapping)
		}
		if row, ok := byKey[pointBindingKey(item.stat.GetPointId(), item.stat.GetTsdbBindingHash())]; ok {
			if info.valueColumn != "" {
				item.stat.LastValue = valueFloat(row.LastValue)
			}
			item.stat.LastValueType = info.valueType
		}
		key := model.DeviceKey{Station: item.stat.GetStationId(), DeviceId: item.stat.GetDeviceId()}
		if device, ok := devices[key]; ok {
			item.stat.DeviceName = device.DeviceName
		}
	}
}
