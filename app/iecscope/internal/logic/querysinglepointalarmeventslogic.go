package logic

import (
	"context"
	"strings"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"
	"zero-service/common/dbx"
	"zero-service/model"

	"github.com/doug-martin/goqu/v9"
	"github.com/zeromicro/go-zero/core/logx"
)

// singlePointAlarmEventStable 单点告警事件超表名，由 iec_stream_alarm_event_single_point 流写入。
const singlePointAlarmEventStable = "iec_alarm_event_single_point"

// maxSinglePointAlarmMsgIDs 单次单点告警查询允许指定的消息 ID 上限。
const maxSinglePointAlarmMsgIDs = 200

// QuerySinglePointAlarmEventsLogic 单点告警事件查询。
type QuerySinglePointAlarmEventsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewQuerySinglePointAlarmEventsLogic 创建单点告警事件查询。
func NewQuerySinglePointAlarmEventsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *QuerySinglePointAlarmEventsLogic {
	return &QuerySinglePointAlarmEventsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// QuerySinglePointAlarmEvents 查询单点告警事件，按 (ts, binding_hash) 复合游标分页。
//
// 查询流计算生成的告警事件超表 iec_alarm_event_single_point；流内已固定过滤
// cot=3（突发/自发）且 tag_business_type='alarm'；ioa_value=true 动作/合，
// false 复归/分，未筛选时两个值都返回。
// 时间范围必填，支持 scope 范围过滤、时间排序与 ioa_value 状态筛选。
// coa/ioa 以关系库映射为准，映射缺失时回退解析 point_id；点位与设备名称按当前页补齐。
func (l *QuerySinglePointAlarmEventsLogic) QuerySinglePointAlarmEvents(in *iecscope.QuerySinglePointAlarmEventsReq) (*iecscope.QuerySinglePointAlarmEventsRes, error) {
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
		return nil, paramMissing("单点告警事件查询必须提供 startTime 与 endTime")
	}
	pageSize, err := normalizePageSize(in.GetPageSize(), defaultRecordsPageSize, maxRecordsPageSize)
	if err != nil {
		return nil, err
	}
	cursor, err := decodeRecordCursor(in.GetPageToken())
	if err != nil {
		return nil, err
	}
	msgIDs, err := normalizeSinglePointAlarmMsgIDs(in.GetMsgIds())
	if err != nil {
		return nil, err
	}

	query := l.svcCtx.DB.From(singlePointAlarmEventStable).Select(append(pointTags(),
		goqu.C("ts"),
		goqu.C("msg_id"),
		goqu.C("trace_id"),
		goqu.C("ioa_value"),
		goqu.C("qds"),
		goqu.C("ov"),
		goqu.C("bl"),
		goqu.C("sb"),
		goqu.C("nt"),
		goqu.C("iv"),
		goqu.C("body_raw"),
		goqu.C("cot"),
	)...)
	query = filter.apply(query)
	query = applyTimeRange(query, start, end)
	if len(msgIDs) > 0 {
		query = query.Where(goqu.C("msg_id").In(msgIDs))
	}
	if in.IoaValue != nil {
		if *in.IoaValue {
			query = query.Where(goqu.L("ioa_value = TRUE"))
		} else {
			query = query.Where(goqu.L("ioa_value = FALSE"))
		}
	}
	if cursor.Ts > 0 {
		query = query.Where(recordKeysetWhere(cursor, in.GetDesc()))
	}
	if in.GetDesc() {
		query = query.Order(goqu.C("ts").Desc(), goqu.C("tag_binding_hash").Desc())
	} else {
		query = query.Order(goqu.C("ts").Asc(), goqu.C("tag_binding_hash").Asc())
	}
	query = query.Limit(uint(pageSize + 1))

	var rows []singlePointAlarmEventRow
	if err := l.svcCtx.DB.ScanStructs(l.ctx, query, &rows); err != nil {
		return nil, dbError(err)
	}
	rows, hasMore := dbx.TrimProbeRows(rows, pageSize)

	pointIDs := make([]string, 0, len(rows))
	for _, row := range rows {
		pointIDs = append(pointIDs, row.PointID)
	}
	var pointMeta map[string]model.IecDevicePointMapping
	if len(pointIDs) > 0 {
		metas, metaErr := l.svcCtx.DevicePointMappingStore.FindPointMappingsByPointIDs(l.ctx, pointIDs)
		if metaErr != nil {
			logx.WithContext(l.ctx).Errorf("load single point alarm meta failed | 查询单点告警点位元数据失败, error: %v", metaErr)
		} else {
			pointMeta = metas
		}
	}

	// 设备 ID 以关系库映射为准，映射缺失时回退时序库 tag_device_id；
	// 设备名称按补齐后的 (station, device_id) 批量回填。
	deviceIDsByPoint := make(map[string]string, len(rows))
	deviceKeys := make([]model.DeviceKey, 0, len(rows))
	seenDeviceKeys := make(map[model.DeviceKey]struct{}, len(rows))
	for _, row := range rows {
		var mapping *model.IecDevicePointMapping
		if meta, ok := pointMeta[row.PointID]; ok {
			mapping = &meta
		}
		deviceID := alarmDeviceID(row.DeviceID, mapping)
		deviceIDsByPoint[row.PointID] = deviceID
		key := model.DeviceKey{Station: row.StationID, DeviceId: deviceID}
		if _, ok := seenDeviceKeys[key]; ok {
			continue
		}
		seenDeviceKeys[key] = struct{}{}
		deviceKeys = append(deviceKeys, key)
	}
	var devices map[model.DeviceKey]model.IecDevice
	if len(deviceKeys) > 0 {
		found, deviceErr := l.svcCtx.IecDeviceStore.FindByKeys(l.ctx, deviceKeys)
		if deviceErr != nil {
			logx.WithContext(l.ctx).Errorf("load single point alarm device names failed | 查询单点告警设备名称失败, error: %v", deviceErr)
		} else {
			devices = found
		}
	}

	events := make([]*iecscope.SinglePointAlarmEvent, 0, len(rows))
	for _, row := range rows {
		var mapping *model.IecDevicePointMapping
		if meta, ok := pointMeta[row.PointID]; ok {
			mapping = &meta
		}
		coa, ioa := resolvePointAddress(row.PointID, mapping)
		pointName := ""
		if mapping != nil {
			pointName = mapping.PointName.String
		}
		deviceID := deviceIDsByPoint[row.PointID]
		device := devices[model.DeviceKey{Station: row.StationID, DeviceId: deviceID}]
		derived := parseRecordDerived(valueString(row.BodyRaw))
		events = append(events, &iecscope.SinglePointAlarmEvent{
			Ts:                  formatMicroTime(row.Ts),
			MsgId:               valueString(row.MsgID),
			TraceId:             valueString(row.TraceID),
			StationId:           row.StationID,
			LinkId:              row.LinkID,
			PointId:             row.PointID,
			PointName:           pointName,
			Coa:                 coa,
			Ioa:                 ioa,
			DeviceId:            deviceID,
			DeviceName:          device.DeviceName,
			DeviceType:          device.DeviceType,
			BusinessType:        row.BusinessType,
			RelationBindingHash: mappingBindingHash(mapping),
			TsdbBindingHash:     row.BindingHash,
			IoaValue:            valueBool(row.IoaValue),
			Qds:                 int32(valueInt64(row.Qds)),
			Ov:                  valueBool(row.Ov),
			Bl:                  valueBool(row.Bl),
			Sb:                  valueBool(row.Sb),
			Nt:                  valueBool(row.Nt),
			Iv:                  valueBool(row.Iv),
			QdsDesc:             derived.qdsDesc,
			Cot:                 int32(valueInt64(row.Cot)),
			BodyRaw:             valueString(row.BodyRaw),
		})
	}
	nextPageToken := ""
	if hasMore && len(rows) > 0 {
		last := rows[len(rows)-1]
		nextPageToken, err = encodeRecordCursor(last.Ts.UnixMicro(), last.BindingHash)
		if err != nil {
			return nil, err
		}
	}
	return &iecscope.QuerySinglePointAlarmEventsRes{
		Events:        events,
		NextPageToken: nextPageToken,
	}, nil
}

// normalizeSinglePointAlarmMsgIDs 校验、去重单点告警查询的消息 ID 过滤集合。
func normalizeSinglePointAlarmMsgIDs(values []string) ([]string, error) {
	if len(values) == 0 {
		return nil, nil
	}
	if len(values) > maxSinglePointAlarmMsgIDs {
		return nil, paramRange("msgIds 最多 %d 个", maxSinglePointAlarmMsgIDs)
	}
	seen := make(map[string]struct{}, len(values))
	out := make([]string, 0, len(values))
	for _, raw := range values {
		msgID := strings.TrimSpace(raw)
		if msgID == "" {
			continue
		}
		if _, ok := seen[msgID]; ok {
			continue
		}
		seen[msgID] = struct{}{}
		out = append(out, msgID)
	}
	return out, nil
}

// alarmDeviceID 返回告警事件设备 ID：优先使用关系库点位映射，映射缺失时回退时序库 tag_device_id。
func alarmDeviceID(tagDeviceID string, mapping *model.IecDevicePointMapping) string {
	if mapping != nil && strings.TrimSpace(mapping.DeviceId) != "" {
		return mapping.DeviceId
	}
	return tagDeviceID
}
