package logic

import (
	"context"
	"fmt"
	"time"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"
	"zero-service/common/carbonx"
	"zero-service/common/dbx"
	"zero-service/model"

	"github.com/doug-martin/goqu/v9"
	"github.com/zeromicro/go-zero/core/logx"
)

// QueryChangesLogic 变位查询。
type QueryChangesLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewQueryChangesLogic 创建变位查询。
func NewQueryChangesLogic(ctx context.Context, svcCtx *svc.ServiceContext) *QueryChangesLogic {
	return &QueryChangesLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// QueryChanges 按离散状态点位类型查询时间窗内主值发生变化的记录。
//
// 利用 TDengine 窗口函数 LAG 按点位取上一条记录，在外层只保留
// prev_value 非空且前后值不同的行；首条记录只作为基线不返回。
// 每个点位类型的超表不同，接口只允许单类型查询。
func (l *QueryChangesLogic) QueryChanges(in *iecscope.QueryChangesReq) (*iecscope.QueryChangesRes, error) {
	info, err := parsePointType(in.GetPointType())
	if err != nil {
		return nil, err
	}
	if !supportsChangePointType(info.pointType) {
		return nil, paramInvalid("pointType 仅支持单点遥信/双点遥信/步位置/32位状态/带变位检出的成组单点")
	}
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
		return nil, paramMissing("变位查询必须提供 startTime 与 endTime")
	}
	pageSize, err := normalizePageSize(in.GetPageSize(), defaultRecordsPageSize, maxRecordsPageSize)
	if err != nil {
		return nil, err
	}
	cursor, err := decodeRecordCursor(in.GetPageToken())
	if err != nil {
		return nil, err
	}

	rows, err := l.queryChanges(info, filter, start, end, cursor, pageSize, in.GetDesc())
	if err != nil {
		return nil, err
	}
	rows, hasMore := dbx.TrimProbeRows(rows, pageSize)

	pointIDs := make([]string, 0, len(rows))
	for _, row := range rows {
		pointIDs = append(pointIDs, row.PointID)
	}
	pointMeta := l.loadPointMeta(pointIDs)
	devices := l.loadDevices(rows)

	changes := make([]*iecscope.PointChange, 0, len(rows))
	for _, row := range rows {
		var mapping *model.IecDevicePointMapping
		if meta, ok := pointMeta[row.PointID]; ok {
			mapping = &meta
		}
		change := toPointChange(row, info, mapping)
		key := model.DeviceKey{Station: row.StationID, DeviceId: row.DeviceID}
		if device, ok := devices[key]; ok {
			change.DeviceName = device.DeviceName
		}
		changes = append(changes, change)
	}
	nextPageToken := ""
	if hasMore && len(rows) > 0 {
		last := rows[len(rows)-1]
		nextPageToken, err = encodeRecordCursor(last.Ts.UnixMicro(), last.BindingHash)
		if err != nil {
			return nil, err
		}
	}
	return &iecscope.QueryChangesRes{
		Changes:       changes,
		NextPageToken: nextPageToken,
	}, nil
}

// queryChanges 执行 LAG 变位查询并返回当前页及探测行。
func (l *QueryChangesLogic) queryChanges(info pointTypeInfo, filter scopeFilter,
	start, end time.Time, cursor recordCursor, pageSize int, desc bool) ([]changeRow, error) {
	innerCols := []any{
		goqu.C("ts"),
		goqu.C("tag_point_id").As("point_id"),
		goqu.C("tag_binding_hash").As("binding_hash"),
		goqu.C("tag_station").As("station_id"),
		goqu.C("tag_link_id").As("link_id"),
		goqu.C("tag_device_id").As("device_id"),
		goqu.C("tag_business_type").As("business_type"),
		goqu.C(info.valueColumn).As("point_value"),
		goqu.L(fmt.Sprintf("LAG(%s) OVER (PARTITION BY TBNAME ORDER BY ts)", info.valueColumn)).As("prev_value"),
		goqu.L("LAG(ts) OVER (PARTITION BY TBNAME ORDER BY ts)").As("prev_ts"),
	}
	inner := l.svcCtx.DB.From(info.stable).Select(innerCols...)
	inner = filter.apply(inner)
	inner = applyTimeRange(inner, start, end)
	innerSQL, _, err := inner.ToSQL()
	if err != nil {
		return nil, dbError(err)
	}

	outer := l.svcCtx.DB.FromLiteral(goqu.L("("+innerSQL+") AS changes")).
		Select(
			goqu.C("ts"),
			goqu.C("prev_ts"),
			goqu.C("point_id"),
			goqu.C("binding_hash"),
			goqu.C("station_id"),
			goqu.C("link_id"),
			goqu.C("device_id"),
			goqu.C("business_type"),
			goqu.C("point_value"),
			goqu.C("prev_value"),
		).
		Where(
			goqu.L("prev_value IS NOT NULL"),
			goqu.L("prev_value <> point_value"),
		)
	if cursor.Ts > 0 {
		outer = outer.Where(changeKeysetWhere(cursor, desc))
	}
	if desc {
		outer = outer.Order(goqu.C("ts").Desc(), goqu.C("binding_hash").Desc())
	} else {
		outer = outer.Order(goqu.C("ts").Asc(), goqu.C("binding_hash").Asc())
	}
	outer = outer.Limit(uint(pageSize + 1))

	var rows []changeRow
	if err := l.svcCtx.DB.ScanStructs(l.ctx, outer, &rows); err != nil {
		return nil, dbError(err)
	}
	return rows, nil
}

// supportsChangePointType 判断点位类型是否属于离散状态类（适合作变位检测）。
func supportsChangePointType(pointType PointType) bool {
	switch pointType {
	case PointType_POINT_TYPE_SINGLE_POINT,
		PointType_POINT_TYPE_DOUBLE_POINT,
		PointType_POINT_TYPE_STEP_POSITION,
		PointType_POINT_TYPE_BIT_STRING32,
		PointType_POINT_TYPE_PACKED_SINGLE_POINT:
		return true
	default:
		return false
	}
}

// changeKeysetWhere 构造 (ts, binding_hash) 复合键的下一页条件，排序方向与 ORDER BY 一致。
func changeKeysetWhere(cursor recordCursor, desc bool) goqu.Expression {
	ts := carbonx.FormatUnixMicro(cursor.Ts)
	if desc {
		return goqu.Or(
			goqu.C("ts").Lt(ts),
			goqu.And(goqu.C("ts").Eq(ts), goqu.C("binding_hash").Lt(cursor.BindingHash)),
		)
	}
	return goqu.Or(
		goqu.C("ts").Gt(ts),
		goqu.And(goqu.C("ts").Eq(ts), goqu.C("binding_hash").Gt(cursor.BindingHash)),
	)
}

// toPointChange 将查询行转换为变位记录。
// mapping 为关系库映射行（含名称与 coa/ioa），为 nil 时从 point_id 解析地址。
func toPointChange(row changeRow, info pointTypeInfo, mapping *model.IecDevicePointMapping) *iecscope.PointChange {
	coa, ioa := resolvePointAddress(row.PointID, mapping)
	pointName := ""
	if mapping != nil {
		pointName = mapping.PointName.String
	}
	return &iecscope.PointChange{
		PointId:             row.PointID,
		PointName:           pointName,
		StationId:           row.StationID,
		LinkId:              row.LinkID,
		Coa:                 coa,
		Ioa:                 ioa,
		DeviceId:            row.DeviceID,
		BusinessType:        row.BusinessType,
		RelationBindingHash: mappingBindingHash(mapping),
		TsdbBindingHash:     row.BindingHash,
		Ts:                  formatMicroTime(row.Ts),
		PrevTs:              formatMicroTime(valueTime(row.PrevTs)),
		PrevValue:           valueFloat(row.PrevValue),
		Value:               valueFloat(row.PointValue),
		ValueType:           info.valueType,
	}
}

// loadPointMeta 按点位 ID 批量回填名称与 coa/ioa（关系库为准），失败只记录日志、不阻断查询。
func (l *QueryChangesLogic) loadPointMeta(pointIDs []string) map[string]model.IecDevicePointMapping {
	if len(pointIDs) == 0 {
		return nil
	}
	mappings, err := l.svcCtx.DevicePointMappingStore.FindPointMappingsByPointIDs(l.ctx, pointIDs)
	if err != nil {
		logx.WithContext(l.ctx).Errorf("load point meta failed | 查询点位元数据失败, error: %v", err)
		return nil
	}
	return mappings
}

// loadDevices 按本次结果涉及 (station, deviceId) 回填设备名称，失败不阻断查询。
func (l *QueryChangesLogic) loadDevices(rows []changeRow) map[model.DeviceKey]model.IecDevice {
	if len(rows) == 0 {
		return nil
	}
	keys := make([]model.DeviceKey, 0, len(rows))
	for _, row := range rows {
		keys = append(keys, model.DeviceKey{Station: row.StationID, DeviceId: row.DeviceID})
	}
	devices, err := l.svcCtx.IecDeviceStore.FindByKeys(l.ctx, keys)
	if err != nil {
		logx.WithContext(l.ctx).Errorf("load device names failed | 查询设备名称失败, error: %v", err)
		return nil
	}
	return devices
}
