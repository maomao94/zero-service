package logic

import (
	"context"
	"regexp"
	"strings"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"
	"zero-service/common/carbonx"
	"zero-service/common/dbx"
	"zero-service/model"

	"github.com/doug-martin/goqu/v9"
	"github.com/zeromicro/go-zero/core/logx"
)

const alarmStable = "iec_alarm_event"

var alarmRulePattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)

func validateAlarmRule(in alarmFilter) error {
	requested := in.GetRuleCode()
	if requested != "" && !alarmRulePattern.MatchString(requested) {
		return paramRange("ruleCode 须以小写字母开头，仅含小写字母、数字和下划线，最多 64 位")
	}
	return nil
}

type alarmFilter interface {
	GetPointType() int32
	GetAlarmType() string
	GetRuleCode() string
}

func applyAlarmFilter(q *goqu.SelectDataset, in alarmFilter) *goqu.SelectDataset {
	if rule := in.GetRuleCode(); rule != "" {
		q = q.Where(goqu.C("rule_code").Eq(rule))
	}
	if in.GetPointType() != 0 {
		q = q.Where(goqu.C("point_type").Eq(in.GetPointType()))
	}
	if in.GetAlarmType() != "" {
		q = q.Where(goqu.C("alarm_type").Eq(in.GetAlarmType()))
	}
	return q
}

func alarmKeysetWhere(cursor recordCursor, desc bool) goqu.Expression {
	rule := goqu.C("rule_code").Gt(cursor.RuleCode)
	if desc {
		rule = goqu.C("rule_code").Lt(cursor.RuleCode)
	}
	return goqu.Or(recordKeysetWhere(cursor, desc), goqu.And(goqu.C("ts").Eq(carbonx.FormatUnixMicro(cursor.Ts)), goqu.C("tag_binding_hash").Eq(cursor.BindingHash), rule))
}

// maxAlarmMsgIDs 单次告警查询允许指定的消息 ID 上限。
const maxAlarmMsgIDs = 200

// QueryAlarmEventsLogic 告警事件查询。
type QueryAlarmEventsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewQueryAlarmEventsLogic 创建告警事件查询。
func NewQueryAlarmEventsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *QueryAlarmEventsLogic {
	return &QueryAlarmEventsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// QueryAlarmEvents 查询告警事件，按 (ts, binding_hash, rule_code) 复合游标分页。
// coa/ioa 以关系库映射为准，映射缺失时回退解析 point_id；点位与设备名称按当前页补齐。
func (l *QueryAlarmEventsLogic) QueryAlarmEvents(in *iecscope.QueryAlarmEventsReq) (*iecscope.QueryAlarmEventsRes, error) {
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
		return nil, paramMissing("告警事件查询必须提供 startTime 与 endTime")
	}
	pageSize, err := normalizePageSize(in.GetPageSize(), defaultRecordsPageSize, maxRecordsPageSize)
	if err != nil {
		return nil, err
	}
	cursor, err := decodeRecordCursor(in.GetPageToken())
	if err != nil {
		return nil, err
	}
	msgIDs, err := normalizeAlarmMsgIDs(in.GetMsgIds())
	if err != nil {
		return nil, err
	}

	if cursor.Ts > 0 && (!alarmRulePattern.MatchString(cursor.RuleCode) || (in.RuleCode != "" && cursor.RuleCode != in.RuleCode)) {
		return nil, paramRange("pageToken 不合法")
	}
	if err := validateAlarmRule(in); err != nil {
		return nil, err
	}
	var rows []alarmEventRow
	query := l.svcCtx.DB.From(alarmStable).Select(append(pointTags(),
		goqu.C("point_type"), goqu.C("asdu_type_id"), goqu.C("alarm_type"), goqu.C("rule_code"), goqu.C("threshold"),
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
	query = applyAlarmFilter(query, in)
	if cursor.Ts > 0 {
		query = query.Where(alarmKeysetWhere(cursor, in.Desc))
	}
	if in.GetDesc() {
		query = query.Order(goqu.C("ts").Desc(), goqu.C("tag_binding_hash").Desc(), goqu.C("rule_code").Desc())
	} else {
		query = query.Order(goqu.C("ts").Asc(), goqu.C("tag_binding_hash").Asc(), goqu.C("rule_code").Asc())
	}
	query = query.Limit(uint(pageSize + 1))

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
			logx.WithContext(l.ctx).Errorf("load alarm meta failed | 查询告警点位元数据失败, error: %v", metaErr)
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
			logx.WithContext(l.ctx).Errorf("load alarm device names failed | 查询告警设备名称失败, error: %v", deviceErr)
		} else {
			devices = found
		}
	}

	events := make([]*iecscope.AlarmEvent, 0, len(rows))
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
		events = append(events, &iecscope.AlarmEvent{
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
			IoaValue:            row.IoaValue, PointType: row.PointType, AsduTypeId: row.AsduTypeID,
			AlarmType: row.AlarmType, RuleCode: row.RuleCode, Threshold: row.Threshold,
			Qds:     int32(valueInt64(row.Qds)),
			Ov:      valueBool(row.Ov),
			Bl:      valueBool(row.Bl),
			Sb:      valueBool(row.Sb),
			Nt:      valueBool(row.Nt),
			Iv:      valueBool(row.Iv),
			QdsDesc: derived.qdsDesc,
			Cot:     int32(valueInt64(row.Cot)),
			BodyRaw: valueString(row.BodyRaw),
		})
	}
	nextPageToken := ""
	if hasMore && len(rows) > 0 {
		last := rows[len(rows)-1]
		nextPageToken, err = marshalRecordCursor(recordCursor{Ts: last.Ts.UnixMicro(), BindingHash: last.BindingHash, RuleCode: last.RuleCode})
		if err != nil {
			return nil, err
		}
	}
	return &iecscope.QueryAlarmEventsRes{
		Events:        events,
		NextPageToken: nextPageToken,
	}, nil
}

// normalizeAlarmMsgIDs 校验、去重告警查询的消息 ID 过滤集合。
func normalizeAlarmMsgIDs(values []string) ([]string, error) {
	if len(values) == 0 {
		return nil, nil
	}
	if len(values) > maxAlarmMsgIDs {
		return nil, paramRange("msgIds 最多 %d 个", maxAlarmMsgIDs)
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
