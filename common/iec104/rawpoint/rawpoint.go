// Package rawpoint 把 IEC 104 的 ASDU 消息转换为时序库原始数据点。
//
// 落库结构按信息体结构拆分：32 个监视方向 asduTypeId 归并为 12 张超表，
// 另加 iec_unknown 兜底。同一点位（linkId+coa+ioa）在同一结构族内始终落同一张表，
// NA/TA/TB 时标变体通过 asdu_type_id 列区分，避免一个点位的历史被拆到多张表。
// 字段顺序与 model/sql/tdengine.sql 的超表定义严格一致，
// 供 iecstash 直连时序库、streamevent 接收 gRPC 批量推送两条链路共用。
package rawpoint

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"zero-service/common/iec104/asdutype"
	"zero-service/common/iec104/util"
	"zero-service/common/tsdbx"
	"zero-service/facade/streamevent/streamevent"

	"github.com/duke-git/lancet/v2/convertor"
	"github.com/wendy512/go-iecp5/asdu"
	"github.com/zeromicro/go-zero/core/logx"
)

// 超表名，与 model/sql/tdengine.sql 一一对应。
const (
	StableSinglePoint         = "iec_single_point"
	StableDoublePoint         = "iec_double_point"
	StableMeasuredScaled      = "iec_measured_scaled"
	StableMeasuredNormal      = "iec_measured_normal"
	StableStepPosition        = "iec_step_position"
	StableBitString32         = "iec_bit_string32"
	StableMeasuredFloat       = "iec_measured_float"
	StableCounter             = "iec_counter"
	StableProtectionEvent     = "iec_protection_event"
	StablePackedStartEvent    = "iec_packed_start_event"
	StablePackedOutputCircuit = "iec_packed_output_circuit"
	StablePackedSinglePoint   = "iec_packed_single_point"
	StableUnknown             = "iec_unknown"
)

// 子表前缀。TDengine 表名库级唯一，不同超表下不能重名，因此每张超表独立前缀。
const (
	PrefixSinglePoint         = "sp"
	PrefixDoublePoint         = "dp"
	PrefixMeasuredScaled      = "ms"
	PrefixMeasuredNormal      = "mn"
	PrefixStepPosition        = "stp"
	PrefixBitString32         = "bo"
	PrefixMeasuredFloat       = "mf"
	PrefixCounter             = "ctr"
	PrefixProtectionEvent     = "ep"
	PrefixPackedStartEvent    = "eps"
	PrefixPackedOutputCircuit = "epo"
	PrefixPackedSinglePoint   = "ps"
	PrefixUnknown             = "unk"
)

// tableSpec 一张超表的落库定义：稳定名、子表前缀、主值列、列结构与取值函数。
type tableSpec struct {
	dataType    asdutype.DataType
	stable      string
	prefix      string
	valueColumn string
	valueCols   []tsdbx.Column
	buildValues func(body map[string]any) []any
	schema      tsdbx.Schema
}

var (
	// 公共头列：所有超表一致，顺序即 INSERT 列顺序。
	commonHeadColumns = []tsdbx.Column{
		{Name: "ts", Kind: tsdbx.KindTimestamp},
		{Name: "msg_id", Kind: tsdbx.KindString},
		{Name: "trace_id", Kind: tsdbx.KindString},
		{Name: "host_v", Kind: tsdbx.KindString},
		{Name: "port_v", Kind: tsdbx.KindInt},
		{Name: "asdu", Kind: tsdbx.KindString},
		{Name: "asdu_type_id", Kind: tsdbx.KindInt},
		{Name: "point_type", Kind: tsdbx.KindInt},
		{Name: "cot", Kind: tsdbx.KindInt},
		{Name: "body_time", Kind: tsdbx.KindString},
	}
	// 公共尾列：原始 JSON、设备名称与扩展字段。
	// device_id / business_type 已提升为 TAG；device_name 作为冗余列保留，
	// 由 ieccaller 从点位映射快照写入，查询侧直接读取，不回查关系库。
	commonTailColumns = []tsdbx.Column{
		{Name: "body_raw", Kind: tsdbx.KindString},
		{Name: "device_name", Kind: tsdbx.KindString},
		{Name: "ext_1", Kind: tsdbx.KindString},
		{Name: "ext_2", Kind: tsdbx.KindString},
		{Name: "ext_3", Kind: tsdbx.KindString},
		{Name: "ext_4", Kind: tsdbx.KindString},
		{Name: "ext_5", Kind: tsdbx.KindString},
	}
	// 标签列：点位维度 + 设备/业务维度，所有超表一致。
	// tag_station 是业务站点分组；tag_link_id 是链路技术标识（由 link_key 派生）；
	// tag_point_id 是 <linkId>_<coa>_<ioa> 的明文点位标识；
	// tag_device_id / tag_business_type 未匹配时统一写 __unassigned__。
	stableTags = []tsdbx.Column{
		{Name: "tag_station", Kind: tsdbx.KindString},
		{Name: "tag_link_id", Kind: tsdbx.KindString},
		{Name: "tag_coa", Kind: tsdbx.KindInt},
		{Name: "tag_ioa", Kind: tsdbx.KindInt},
		{Name: "tag_point_id", Kind: tsdbx.KindString},
		{Name: "tag_device_id", Kind: tsdbx.KindString},
		{Name: "tag_business_type", Kind: tsdbx.KindString},
	}

	specByDataType = map[asdutype.DataType]*tableSpec{}
	unknownSpec    *tableSpec
)

func init() {
	specs := []*tableSpec{
		{
			dataType:    asdutype.SinglePoint,
			stable:      StableSinglePoint,
			prefix:      PrefixSinglePoint,
			valueColumn: "ioa_value",
			valueCols:   append([]tsdbx.Column{{Name: "ioa_value", Kind: tsdbx.KindBool}}, qdsColumns()...),
			buildValues: func(body map[string]any) []any {
				return append([]any{boolValue(body["value"])}, qdsValues(body)...)
			},
		},
		{
			dataType:    asdutype.DoublePoint,
			stable:      StableDoublePoint,
			prefix:      PrefixDoublePoint,
			valueColumn: "ioa_value",
			valueCols:   append([]tsdbx.Column{{Name: "ioa_value", Kind: tsdbx.KindInt}}, qdsColumns()...),
			buildValues: func(body map[string]any) []any {
				return append([]any{intValue(body["value"])}, qdsValues(body)...)
			},
		},
		{
			dataType:    asdutype.MeasuredValueScaled,
			stable:      StableMeasuredScaled,
			prefix:      PrefixMeasuredScaled,
			valueColumn: "ioa_value",
			valueCols:   append([]tsdbx.Column{{Name: "ioa_value", Kind: tsdbx.KindInt}}, qdsColumns()...),
			buildValues: func(body map[string]any) []any {
				return append([]any{intValue(body["value"])}, qdsValues(body)...)
			},
		},
		{
			dataType:    asdutype.MeasuredValueNormal,
			stable:      StableMeasuredNormal,
			prefix:      PrefixMeasuredNormal,
			valueColumn: "ioa_value",
			valueCols:   append([]tsdbx.Column{{Name: "ioa_value", Kind: tsdbx.KindInt}}, qdsColumns()...),
			buildValues: func(body map[string]any) []any {
				return append([]any{intValue(body["value"])}, qdsValues(body)...)
			},
		},
		{
			dataType:    asdutype.StepPosition,
			stable:      StableStepPosition,
			prefix:      PrefixStepPosition,
			valueColumn: "ioa_value",
			valueCols: append([]tsdbx.Column{
				{Name: "ioa_value", Kind: tsdbx.KindInt},
				{Name: "has_transient", Kind: tsdbx.KindBool},
			}, qdsColumns()...),
			buildValues: func(body map[string]any) []any {
				value := mapValue(body, "value")
				values := []any{intValue(value["val"]), boolValue(value["hasTransient"])}
				return append(values, qdsValues(body)...)
			},
		},
		{
			dataType:    asdutype.BitString32,
			stable:      StableBitString32,
			prefix:      PrefixBitString32,
			valueColumn: "ioa_value",
			valueCols:   append([]tsdbx.Column{{Name: "ioa_value", Kind: tsdbx.KindInt}}, qdsColumns()...),
			buildValues: func(body map[string]any) []any {
				return append([]any{intValue(body["value"])}, qdsValues(body)...)
			},
		},
		{
			dataType:    asdutype.MeasuredValueFloat,
			stable:      StableMeasuredFloat,
			prefix:      PrefixMeasuredFloat,
			valueColumn: "ioa_value",
			valueCols:   append([]tsdbx.Column{{Name: "ioa_value", Kind: tsdbx.KindFloat}}, qdsColumns()...),
			buildValues: func(body map[string]any) []any {
				return append([]any{floatValue(body["value"])}, qdsValues(body)...)
			},
		},
		{
			dataType:    asdutype.IntegratedTotals,
			stable:      StableCounter,
			prefix:      PrefixCounter,
			valueColumn: "counter_reading",
			valueCols: []tsdbx.Column{
				{Name: "counter_reading", Kind: tsdbx.KindInt},
				{Name: "seq_number", Kind: tsdbx.KindInt},
				{Name: "has_carry", Kind: tsdbx.KindBool},
				{Name: "is_adjusted", Kind: tsdbx.KindBool},
				{Name: "is_invalid", Kind: tsdbx.KindBool},
			},
			buildValues: func(body map[string]any) []any {
				value := mapValue(body, "value")
				return []any{
					intValue(value["counterReading"]),
					intValue(value["seqNumber"]),
					boolValue(value["hasCarry"]),
					boolValue(value["isAdjusted"]),
					boolValue(value["isInvalid"]),
				}
			},
		},
		{
			dataType:    asdutype.EventOfProtectionEquipment,
			stable:      StableProtectionEvent,
			prefix:      PrefixProtectionEvent,
			valueColumn: "event",
			valueCols: append(append([]tsdbx.Column{
				{Name: "event", Kind: tsdbx.KindInt},
			}, qdpColumns()...), tsdbx.Column{Name: "msec", Kind: tsdbx.KindInt}),
			buildValues: func(body map[string]any) []any {
				return append(append([]any{intValue(body["event"])}, qdpValues(body)...), intValue(body["msec"]))
			},
		},
		{
			dataType:    asdutype.PackedStartEventsOfProtectionEquipment,
			stable:      StablePackedStartEvent,
			prefix:      PrefixPackedStartEvent,
			valueColumn: "event",
			valueCols: append(append([]tsdbx.Column{
				{Name: "event", Kind: tsdbx.KindInt},
			}, qdpColumns()...), tsdbx.Column{Name: "msec", Kind: tsdbx.KindInt}),
			buildValues: func(body map[string]any) []any {
				return append(append([]any{intValue(body["event"])}, qdpValues(body)...), intValue(body["msec"]))
			},
		},
		{
			dataType:    asdutype.PackedOutputCircuitInfo,
			stable:      StablePackedOutputCircuit,
			prefix:      PrefixPackedOutputCircuit,
			valueColumn: "oci",
			valueCols: append(append([]tsdbx.Column{
				{Name: "oci", Kind: tsdbx.KindInt},
			}, qdpColumns()...), tsdbx.Column{Name: "msec", Kind: tsdbx.KindInt}),
			buildValues: func(body map[string]any) []any {
				return append(append([]any{intValue(body["oci"])}, qdpValues(body)...), intValue(body["msec"]))
			},
		},
		{
			dataType:    asdutype.PackedSinglePointWithSCD,
			stable:      StablePackedSinglePoint,
			prefix:      PrefixPackedSinglePoint,
			valueColumn: "scd",
			valueCols:   append([]tsdbx.Column{{Name: "scd", Kind: tsdbx.KindInt}}, qdsColumns()...),
			buildValues: func(body map[string]any) []any {
				return append([]any{intValue(body["scd"])}, qdsValues(body)...)
			},
		},
	}

	for _, spec := range specs {
		spec.schema = newSchema(spec.stable, spec.valueCols)
		specByDataType[spec.dataType] = spec
	}

	unknownSpec = &tableSpec{
		dataType:    asdutype.UNKNOWN,
		stable:      StableUnknown,
		prefix:      PrefixUnknown,
		valueColumn: "",
		buildValues: func(map[string]any) []any { return nil },
		schema:      newSchema(StableUnknown, nil),
	}
}

// Schemas 返回全部超表结构，供 tsdbx.New 注册。
func Schemas() []tsdbx.Schema {
	schemas := make([]tsdbx.Schema, 0, len(specByDataType)+1)
	for _, spec := range specByDataType {
		schemas = append(schemas, spec.schema)
	}
	schemas = append(schemas, unknownSpec.schema)
	return schemas
}

// TableName 生成子表名：<prefix>_<linkId>_<coa>_<ioa>（明文十进制）。
// 链路维度使用 link_id（由 link_key 派生），station 不参与子表名，避免同一站点多链路时撞表。
func TableName(prefix, linkID string, coa uint32, ioa int64) string {
	if !util.ValidLinkID(linkID) {
		return ""
	}
	return fmt.Sprintf("%s_%s_%d_%d", prefix, linkID, coa, ioa)
}

// Stable 返回点位所在超表名与主值列，供查询侧按 point_type 定位数据。
// 查询走超表并按标签过滤，避免点位子表尚未创建时直接报错。
func Stable(dataType asdutype.DataType) (stable, valueColumn string, ok bool) {
	if dataType == asdutype.UNKNOWN {
		return unknownSpec.stable, "", true
	}
	spec, ok := specByDataType[dataType]
	if !ok {
		return "", "", false
	}
	return spec.stable, spec.valueColumn, true
}

// resolveStation 返回业务站点标识。station 是必填字段，不再从 metaData.stationId 兜底。
func resolveStation(m *streamevent.MsgBody) (string, error) {
	station := strings.TrimSpace(m.Station)
	if station == "" {
		return "", fmt.Errorf("station is required (host=%q port=%d)", m.Host, m.Port)
	}
	if len(station) > util.StationMaxBytes {
		return "", fmt.Errorf("station too long: %d > %d bytes (host=%q port=%d)", len(station), util.StationMaxBytes, m.Host, m.Port)
	}
	return station, nil
}

// resolveLinkID 使用消息携带的 link_id 并校验格式；若同时携带 link_key，
// 再校验 link_id 与 link_key 的派生关系一致。
// link_id 由 link_key 派生，不再由 host/port 计算；host/port 仅校验合法性并用于连接与落库。
func resolveLinkID(m *streamevent.MsgBody) (string, error) {
	if err := util.CheckHost(m.Host); err != nil {
		return "", err
	}
	if m.Port <= 0 || m.Port > 65535 {
		return "", fmt.Errorf("invalid port %d (host=%q)", m.Port, m.Host)
	}
	linkID := strings.TrimSpace(m.LinkId)
	if !util.ValidLinkID(linkID) {
		return "", fmt.Errorf("invalid linkId %q (host=%q port=%d)", linkID, m.Host, m.Port)
	}
	if key := strings.TrimSpace(m.LinkKey); key != "" {
		if expected := util.LinkIDFromKey(key); expected != linkID {
			return "", fmt.Errorf("linkId mismatch: carried %q, derived from linkKey %q is %q (host=%q port=%d)",
				linkID, key, expected, m.Host, m.Port)
		}
	}
	return linkID, nil
}

// resolvePointID 计算并校验点位全局唯一标识。
// 消息自带的 pointId 只做一致性校验，真正落库的值始终由 linkId + coa + ioa 重新计算。
func resolvePointID(m *streamevent.MsgBody, linkID string, ioa int64) (string, error) {
	computed := util.PointID(linkID, m.Coa, ioa)
	if !util.ValidPointID(computed) {
		return "", fmt.Errorf("invalid point address: coa=%d ioa=%d linkId=%q", m.Coa, ioa, linkID)
	}
	if m.PointId != "" && m.PointId != computed {
		return "", fmt.Errorf("pointId mismatch: carried %q, computed %q (coa=%d ioa=%d)", m.PointId, computed, m.Coa, ioa)
	}
	return computed, nil
}

// FromMsgBody 把一条 ASDU 转换为待写入点位。
// body 解析失败、缺少 ioa、station/host/port 非法、控制方向或类型自相矛盾时返回 ok=false；
// 未知 asduTypeId 落 iec_unknown，避免新类型直接丢数据。
// 需要失败原因时用 FromMsgBodyBatch，它会把原因补齐 host/port/coa/ioa 后打印。
func FromMsgBody(m *streamevent.MsgBody) (tsdbx.Point, bool) {
	point, err := fromMsgBody(m)
	return point, err == nil
}

// fromMsgBody 解析单条 ASDU，失败时返回带定位字段的原因串，成功后 err 为 nil。
func fromMsgBody(m *streamevent.MsgBody) (tsdbx.Point, error) {
	if m == nil {
		return tsdbx.Point{}, errors.New("nil msg body")
	}

	var bodyMap map[string]any
	if err := json.Unmarshal([]byte(m.BodyRaw), &bodyMap); err != nil {
		return tsdbx.Point{}, fmt.Errorf("invalid body_raw json (host=%q port=%d): %w", m.Host, m.Port, err)
	}
	ioa, err := convertor.ToInt(bodyMap["ioa"])
	if err != nil {
		return tsdbx.Point{}, fmt.Errorf("invalid body.ioa (host=%q port=%d coa=%d ioa=%v): %w", m.Host, m.Port, m.Coa, bodyMap["ioa"], err)
	}

	station, err := resolveStation(m)
	if err != nil {
		return tsdbx.Point{}, err
	}
	linkID, err := resolveLinkID(m)
	if err != nil {
		return tsdbx.Point{}, err
	}
	pointID, err := resolvePointID(m, linkID, ioa)
	if err != nil {
		return tsdbx.Point{}, err
	}
	spec, err := resolveSpec(m)
	if err != nil {
		return tsdbx.Point{}, fmt.Errorf("%w (host=%q coa=%d ioa=%d pointId=%q)", err, m.Host, m.Coa, ioa, pointID)
	}

	values := make([]any, 0, len(spec.schema.Columns))
	values = append(values, commonValues(m, bodyMap)...)
	values = append(values, spec.buildValues(bodyMap)...)
	values = append(values, tailValues(m)...)

	table := TableName(spec.prefix, linkID, m.Coa, ioa)
	if table == "" {
		return tsdbx.Point{}, fmt.Errorf("build table name failed (linkId=%q coa=%d ioa=%d)", linkID, m.Coa, ioa)
	}
	return tsdbx.Point{
		Stable: spec.stable,
		Table:  table,
		Tags:   []any{station, linkID, m.Coa, ioa, pointID, resolveDeviceID(m), resolveBusinessType(m)},
		Values: values,
	}, nil
}

// resolveDeviceID 返回业务设备标识，未配置、超长或非法时统一落 __unassigned__。
func resolveDeviceID(m *streamevent.MsgBody) string {
	value := strings.TrimSpace(m.GetPm().GetDeviceId())
	if value == "" || len(value) > util.DeviceIDMaxBytes {
		return util.Unassigned
	}
	return value
}

// resolveBusinessType 返回业务类型编码，未配置、超长或非法时统一落 __unassigned__。
func resolveBusinessType(m *streamevent.MsgBody) string {
	value := strings.TrimSpace(m.GetPm().GetBusinessType())
	if value == "" || len(value) > util.BusinessTypeMaxBytes {
		return util.Unassigned
	}
	return value
}

// resolveSpec 按 asduTypeId 选择超表，并校验 pointType 与类型推导值一致。
func resolveSpec(m *streamevent.MsgBody) (*tableSpec, error) {
	if m.AsduTypeId < 0 || m.AsduTypeId > 255 {
		return nil, fmt.Errorf("invalid asduTypeId %d", m.AsduTypeId)
	}
	dataType := asdutype.GetDataType(asdu.TypeID(m.AsduTypeId))
	if dataType == asdutype.UNKNOWN {
		return unknownSpec, nil
	}
	if !asdutype.IsMonitoring(dataType) {
		return nil, fmt.Errorf("non-monitoring asduTypeId %d", m.AsduTypeId)
	}
	if int(dataType) != int(m.PointType) {
		return nil, fmt.Errorf("pointType mismatch: got %d, want %d (asduTypeId %d)", m.PointType, int(dataType), m.AsduTypeId)
	}
	spec, ok := specByDataType[dataType]
	if !ok {
		return nil, fmt.Errorf("unsupported dataType %d (asduTypeId %d)", int(dataType), m.AsduTypeId)
	}
	return spec, nil
}

// FromMsgBodyBatch 批量转换，返回点位列表与忽略数量，点位顺序与入参一致。
// 单条失败原因带 host/port/coa/ioa，直接打印，便于定位非法编码、越界和标识不一致。
func FromMsgBodyBatch(msgs []*streamevent.MsgBody) ([]tsdbx.Point, int) {
	points := make([]tsdbx.Point, 0, len(msgs))
	ignored := 0
	for _, msg := range msgs {
		point, err := fromMsgBody(msg)
		if err != nil {
			ignored++
			logx.Errorf("asdu ignored | 点位解析失败被忽略, reason: %s", err)
			continue
		}
		points = append(points, point)
	}
	return points, ignored
}

func newSchema(stable string, valueCols []tsdbx.Column) tsdbx.Schema {
	columns := make([]tsdbx.Column, 0, len(commonHeadColumns)+len(valueCols)+len(commonTailColumns))
	columns = append(columns, commonHeadColumns...)
	columns = append(columns, valueCols...)
	columns = append(columns, commonTailColumns...)
	return tsdbx.Schema{Stable: stable, Columns: columns, Tags: stableTags}
}

func qdsColumns() []tsdbx.Column {
	return []tsdbx.Column{
		{Name: "qds", Kind: tsdbx.KindInt},
		{Name: "ov", Kind: tsdbx.KindBool},
		{Name: "bl", Kind: tsdbx.KindBool},
		{Name: "sb", Kind: tsdbx.KindBool},
		{Name: "nt", Kind: tsdbx.KindBool},
		{Name: "iv", Kind: tsdbx.KindBool},
	}
}

func qdpColumns() []tsdbx.Column {
	return []tsdbx.Column{
		{Name: "qdp", Kind: tsdbx.KindInt},
		{Name: "ei", Kind: tsdbx.KindBool},
		{Name: "bl", Kind: tsdbx.KindBool},
		{Name: "sb", Kind: tsdbx.KindBool},
		{Name: "nt", Kind: tsdbx.KindBool},
		{Name: "iv", Kind: tsdbx.KindBool},
	}
}

func qdsValues(body map[string]any) []any {
	return []any{
		intValue(body["qds"]),
		boolValue(body["ov"]),
		boolValue(body["bl"]),
		boolValue(body["sb"]),
		boolValue(body["nt"]),
		boolValue(body["iv"]),
	}
}

func qdpValues(body map[string]any) []any {
	return []any{
		intValue(body["qdp"]),
		boolValue(body["ei"]),
		boolValue(body["bl"]),
		boolValue(body["sb"]),
		boolValue(body["nt"]),
		boolValue(body["iv"]),
	}
}

// commonValues 生成公共头列的值。
func commonValues(m *streamevent.MsgBody, body map[string]any) []any {
	bodyTime, _ := body["time"].(string)
	return []any{
		m.Time,
		m.MsgId,
		m.TraceId,
		m.Host,
		m.Port,
		m.Asdu,
		m.AsduTypeId,
		m.PointType,
		m.Cot,
		bodyTime,
	}
}

// tailValues 生成公共尾列的值。
func tailValues(m *streamevent.MsgBody) []any {
	pm := m.Pm
	return []any{
		m.BodyRaw,
		pm.GetDeviceName(),
		pm.GetExt1(),
		pm.GetExt2(),
		pm.GetExt3(),
		pm.GetExt4(),
		pm.GetExt5(),
	}
}

func mapValue(body map[string]any, key string) map[string]any {
	value, _ := body[key].(map[string]any)
	return value
}

// 以下三个取值函数在字段缺失或类型不符时返回 nil，落库渲染为 NULL。
func intValue(v any) any {
	if n, ok := toInt64(v); ok {
		return n
	}
	return nil
}

func floatValue(v any) any {
	if f, ok := toFloat64(v); ok {
		return f
	}
	return nil
}

func boolValue(v any) any {
	if b, ok := toBool(v); ok {
		return b
	}
	return nil
}

func toInt64(v any) (int64, bool) {
	switch n := v.(type) {
	case int:
		return int64(n), true
	case int8:
		return int64(n), true
	case int16:
		return int64(n), true
	case int32:
		return int64(n), true
	case int64:
		return n, true
	case uint:
		return int64(n), true
	case uint8:
		return int64(n), true
	case uint16:
		return int64(n), true
	case uint32:
		return int64(n), true
	case uint64:
		return int64(n), true
	case float32:
		return int64(n), true
	case float64:
		return int64(n), true
	case string:
		parsed, err := strconv.ParseInt(n, 10, 64)
		if err != nil {
			return 0, false
		}
		return parsed, true
	default:
		return 0, false
	}
}

func toFloat64(v any) (float64, bool) {
	switch n := v.(type) {
	case int:
		return float64(n), true
	case int8:
		return float64(n), true
	case int16:
		return float64(n), true
	case int32:
		return float64(n), true
	case int64:
		return float64(n), true
	case uint:
		return float64(n), true
	case uint8:
		return float64(n), true
	case uint16:
		return float64(n), true
	case uint32:
		return float64(n), true
	case uint64:
		return float64(n), true
	case float32:
		return float64(n), true
	case float64:
		return n, true
	case string:
		parsed, err := strconv.ParseFloat(n, 64)
		if err != nil {
			return 0, false
		}
		return parsed, true
	default:
		return 0, false
	}
}

func toBool(v any) (bool, bool) {
	switch b := v.(type) {
	case bool:
		return b, true
	case int:
		return b != 0, true
	case int8:
		return b != 0, true
	case int16:
		return b != 0, true
	case int32:
		return b != 0, true
	case int64:
		return b != 0, true
	case uint:
		return b != 0, true
	case uint8:
		return b != 0, true
	case uint16:
		return b != 0, true
	case uint32:
		return b != 0, true
	case uint64:
		return b != 0, true
	case float32:
		return b != 0, true
	case float64:
		return b != 0, true
	case string:
		parsed, err := strconv.ParseBool(b)
		if err != nil {
			return false, false
		}
		return parsed, true
	default:
		return false, false
	}
}
