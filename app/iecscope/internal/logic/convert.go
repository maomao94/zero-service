package logic

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"time"

	"zero-service/app/iecscope/iecscope"
	"zero-service/common/iec104/asdutype"
	"zero-service/common/tsdbx"
)

// toPointRecord 把一行查询结果映射为记录，body 按 point_type 组装。
//
// 落库表只保留协议原始字段，部分派生字段（qdsDesc/qdpDesc、nva、stn/cdn）
// 没有独立列，统一从 body_raw 还原，保证返回结构与 104 信息体定义一致。
func toPointRecord(row tsdbx.Row) *iecscope.PointRecord {
	pointType := pointTypeOfRow(rowInt32(row, "point_type"))
	body := parseBodyRaw(rowString(row, "body_raw"))
	ioa := rowUint32(row, "tag_ioa")
	if _, ok := row["tag_ioa"]; !ok {
		ioa = uint32(bodyFloat(body, "ioa"))
	}
	record := &iecscope.PointRecord{
		Ts:         rowTimeMicro(row, "ts"),
		MsgId:      rowString(row, "msg_id"),
		TraceId:    rowString(row, "trace_id"),
		Host:       rowString(row, "host_v"),
		Port:       rowInt32(row, "port_v"),
		Asdu:       rowString(row, "asdu"),
		AsduTypeId: rowInt32(row, "asdu_type_id"),
		PointType:  pointType,
		BodyTime:   rowString(row, "body_time"),
		DeviceId:   rowString(row, "device_id"),
		DeviceName: rowString(row, "device_name"),
		BodyRaw:    rowString(row, "body_raw"),
		Station:    rowString(row, "tag_station"),
		LinkId:     rowString(row, "tag_link_id"),
		PointId:    rowString(row, "tag_point_id"),
		Coa:        clampUint32ToInt32(rowUint32(row, "tag_coa")),
	}
	fillBody(record, row, body, pointType, ioa)
	return record
}

// pointTypeOfRow 把落库的 point_type 数值映射为查询契约枚举。
func pointTypeOfRow(value int32) iecscope.PointType {
	switch asdutype.DataType(value) {
	case asdutype.SinglePoint:
		return iecscope.PointType_POINT_TYPE_SINGLE_POINT
	case asdutype.DoublePoint:
		return iecscope.PointType_POINT_TYPE_DOUBLE_POINT
	case asdutype.MeasuredValueScaled:
		return iecscope.PointType_POINT_TYPE_MEASURED_SCALED
	case asdutype.MeasuredValueNormal:
		return iecscope.PointType_POINT_TYPE_MEASURED_NORMAL
	case asdutype.StepPosition:
		return iecscope.PointType_POINT_TYPE_STEP_POSITION
	case asdutype.BitString32:
		return iecscope.PointType_POINT_TYPE_BIT_STRING32
	case asdutype.MeasuredValueFloat:
		return iecscope.PointType_POINT_TYPE_MEASURED_FLOAT
	case asdutype.IntegratedTotals:
		return iecscope.PointType_POINT_TYPE_COUNTER
	case asdutype.EventOfProtectionEquipment:
		return iecscope.PointType_POINT_TYPE_PROTECTION_EVENT
	case asdutype.PackedStartEventsOfProtectionEquipment:
		return iecscope.PointType_POINT_TYPE_PACKED_START_EVENT
	case asdutype.PackedOutputCircuitInfo:
		return iecscope.PointType_POINT_TYPE_PACKED_OUTPUT_CIRCUIT
	case asdutype.PackedSinglePointWithSCD:
		return iecscope.PointType_POINT_TYPE_PACKED_SINGLE_POINT
	case asdutype.UNKNOWN:
		return iecscope.PointType_POINT_TYPE_UNKNOWN
	default:
		return iecscope.PointType_POINT_TYPE_UNSPECIFIED
	}
}

// parseBodyRaw 解析原始 JSON，解析失败返回 nil，由调用方按缺省值处理。
func parseBodyRaw(raw string) map[string]any {
	if raw == "" {
		return nil
	}
	var body map[string]any
	if err := json.Unmarshal([]byte(raw), &body); err != nil {
		return nil
	}
	return body
}

func fillBody(record *iecscope.PointRecord, row tsdbx.Row, body map[string]any, pointType iecscope.PointType, ioa uint32) {
	bodyTime := record.GetBodyTime()

	switch pointType {
	case iecscope.PointType_POINT_TYPE_SINGLE_POINT:
		record.Body = &iecscope.PointRecord_SinglePoint{SinglePoint: &iecscope.SinglePointInfo{
			Ioa:     ioa,
			Value:   rowBool(row, "ioa_value"),
			Qds:     rowUint32(row, "qds"),
			QdsDesc: bodyString(body, "qdsDesc"),
			Ov:      rowBool(row, "ov"),
			Bl:      rowBool(row, "bl"),
			Sb:      rowBool(row, "sb"),
			Nt:      rowBool(row, "nt"),
			Iv:      rowBool(row, "iv"),
			Time:    bodyTime,
		}}
	case iecscope.PointType_POINT_TYPE_DOUBLE_POINT:
		record.Body = &iecscope.PointRecord_DoublePoint{DoublePoint: &iecscope.DoublePointInfo{
			Ioa:     ioa,
			Value:   rowUint32(row, "ioa_value"),
			Qds:     rowUint32(row, "qds"),
			QdsDesc: bodyString(body, "qdsDesc"),
			Ov:      rowBool(row, "ov"),
			Bl:      rowBool(row, "bl"),
			Sb:      rowBool(row, "sb"),
			Nt:      rowBool(row, "nt"),
			Iv:      rowBool(row, "iv"),
			Time:    bodyTime,
		}}
	case iecscope.PointType_POINT_TYPE_MEASURED_SCALED:
		record.Body = &iecscope.PointRecord_MeasuredScaled{MeasuredScaled: &iecscope.MeasuredValueScaledInfo{
			Ioa:     ioa,
			Value:   rowInt32(row, "ioa_value"),
			Qds:     rowUint32(row, "qds"),
			QdsDesc: bodyString(body, "qdsDesc"),
			Ov:      rowBool(row, "ov"),
			Bl:      rowBool(row, "bl"),
			Sb:      rowBool(row, "sb"),
			Nt:      rowBool(row, "nt"),
			Iv:      rowBool(row, "iv"),
			Time:    bodyTime,
		}}
	case iecscope.PointType_POINT_TYPE_MEASURED_NORMAL:
		// nva 不落库，从 body_raw 还原。
		record.Body = &iecscope.PointRecord_MeasuredNormal{MeasuredNormal: &iecscope.MeasuredValueNormalInfo{
			Ioa:     ioa,
			Value:   rowInt32(row, "ioa_value"),
			Nva:     float32(bodyFloat(body, "nva")),
			Qds:     rowUint32(row, "qds"),
			QdsDesc: bodyString(body, "qdsDesc"),
			Ov:      rowBool(row, "ov"),
			Bl:      rowBool(row, "bl"),
			Sb:      rowBool(row, "sb"),
			Nt:      rowBool(row, "nt"),
			Iv:      rowBool(row, "iv"),
			Time:    bodyTime,
		}}
	case iecscope.PointType_POINT_TYPE_STEP_POSITION:
		record.Body = &iecscope.PointRecord_StepPosition{StepPosition: &iecscope.StepPositionInfo{
			Ioa: ioa,
			Value: &iecscope.StepPosition{
				Val:          rowInt32(row, "ioa_value"),
				HasTransient: rowBool(row, "has_transient"),
			},
			Qds:     rowUint32(row, "qds"),
			QdsDesc: bodyString(body, "qdsDesc"),
			Ov:      rowBool(row, "ov"),
			Bl:      rowBool(row, "bl"),
			Sb:      rowBool(row, "sb"),
			Nt:      rowBool(row, "nt"),
			Iv:      rowBool(row, "iv"),
			Time:    bodyTime,
		}}
	case iecscope.PointType_POINT_TYPE_BIT_STRING32:
		record.Body = &iecscope.PointRecord_BitString32{BitString32: &iecscope.BitString32Info{
			Ioa:     ioa,
			Value:   rowUint32(row, "ioa_value"),
			Qds:     rowUint32(row, "qds"),
			QdsDesc: bodyString(body, "qdsDesc"),
			Ov:      rowBool(row, "ov"),
			Bl:      rowBool(row, "bl"),
			Sb:      rowBool(row, "sb"),
			Nt:      rowBool(row, "nt"),
			Iv:      rowBool(row, "iv"),
			Time:    bodyTime,
		}}
	case iecscope.PointType_POINT_TYPE_MEASURED_FLOAT:
		record.Body = &iecscope.PointRecord_MeasuredFloat{MeasuredFloat: &iecscope.MeasuredValueFloatInfo{
			Ioa:     ioa,
			Value:   float32(rowFloat(row, "ioa_value")),
			Qds:     rowUint32(row, "qds"),
			QdsDesc: bodyString(body, "qdsDesc"),
			Ov:      rowBool(row, "ov"),
			Bl:      rowBool(row, "bl"),
			Sb:      rowBool(row, "sb"),
			Nt:      rowBool(row, "nt"),
			Iv:      rowBool(row, "iv"),
			Time:    bodyTime,
		}}
	case iecscope.PointType_POINT_TYPE_COUNTER:
		record.Body = &iecscope.PointRecord_Counter{Counter: &iecscope.BinaryCounterReadingInfo{
			Ioa: ioa,
			Value: &iecscope.BinaryCounterReading{
				CounterReading: rowInt32(row, "counter_reading"),
				SeqNumber:      rowUint32(row, "seq_number"),
				HasCarry:       rowBool(row, "has_carry"),
				IsAdjusted:     rowBool(row, "is_adjusted"),
				IsInvalid:      rowBool(row, "is_invalid"),
			},
			Time: bodyTime,
		}}
	case iecscope.PointType_POINT_TYPE_PROTECTION_EVENT:
		record.Body = &iecscope.PointRecord_ProtectionEvent{ProtectionEvent: &iecscope.EventOfProtectionEquipmentInfo{
			Ioa:     ioa,
			Event:   rowUint32(row, "event"),
			Qdp:     rowUint32(row, "qdp"),
			QdpDesc: bodyString(body, "qdpDesc"),
			Ei:      rowBool(row, "ei"),
			Bl:      rowBool(row, "bl"),
			Sb:      rowBool(row, "sb"),
			Nt:      rowBool(row, "nt"),
			Iv:      rowBool(row, "iv"),
			Msec:    rowUint32(row, "msec"),
			Time:    bodyTime,
		}}
	case iecscope.PointType_POINT_TYPE_PACKED_START_EVENT:
		record.Body = &iecscope.PointRecord_PackedStartEvent{PackedStartEvent: &iecscope.PackedStartEventsOfProtectionEquipmentInfo{
			Ioa:     ioa,
			Event:   rowUint32(row, "event"),
			Qdp:     rowUint32(row, "qdp"),
			QdpDesc: bodyString(body, "qdpDesc"),
			Ei:      rowBool(row, "ei"),
			Bl:      rowBool(row, "bl"),
			Sb:      rowBool(row, "sb"),
			Nt:      rowBool(row, "nt"),
			Iv:      rowBool(row, "iv"),
			Msec:    rowUint32(row, "msec"),
			Time:    bodyTime,
		}}
	case iecscope.PointType_POINT_TYPE_PACKED_OUTPUT_CIRCUIT:
		record.Body = &iecscope.PointRecord_PackedOutputCircuit{PackedOutputCircuit: &iecscope.PackedOutputCircuitInfo{
			Ioa:     ioa,
			Oci:     rowUint32(row, "oci"),
			Gc:      rowBool(row, "gc"),
			Cl1:     rowBool(row, "cl1"),
			Cl2:     rowBool(row, "cl2"),
			Cl3:     rowBool(row, "cl3"),
			Qdp:     rowUint32(row, "qdp"),
			QdpDesc: bodyString(body, "qdpDesc"),
			Ei:      rowBool(row, "ei"),
			Bl:      rowBool(row, "bl"),
			Sb:      rowBool(row, "sb"),
			Nt:      rowBool(row, "nt"),
			Iv:      rowBool(row, "iv"),
			Msec:    rowUint32(row, "msec"),
			Time:    bodyTime,
		}}
	case iecscope.PointType_POINT_TYPE_PACKED_SINGLE_POINT:
		// stn/cdn 不落库，从 body_raw 还原。
		record.Body = &iecscope.PointRecord_PackedSinglePoint{PackedSinglePoint: &iecscope.PackedSinglePointWithSCDInfo{
			Ioa:     ioa,
			Scd:     rowUint32(row, "scd"),
			Stn:     bodyString(body, "stn"),
			Cdn:     bodyString(body, "cdn"),
			Qds:     rowUint32(row, "qds"),
			QdsDesc: bodyString(body, "qdsDesc"),
			Ov:      rowBool(row, "ov"),
			Bl:      rowBool(row, "bl"),
			Sb:      rowBool(row, "sb"),
			Nt:      rowBool(row, "nt"),
			Iv:      rowBool(row, "iv"),
		}}
	}
}

// rowInt32 读取整型列并钳制到 int32 范围，避免窄化转换溢出。
func rowInt32(row tsdbx.Row, key string) int32 {
	value := rowInt64(row, key)
	if value < math.MinInt32 {
		return math.MinInt32
	}
	if value > math.MaxInt32 {
		return math.MaxInt32
	}
	return int32(value)
}

// rowUint32 读取整型列并钳制到 uint32 范围，负值按 0 处理。
func rowUint32(row tsdbx.Row, key string) uint32 {
	return clampUint32(rowInt64(row, key))
}

// clampUint32 把 int64 钳制到 uint32 范围。
func clampUint32(value int64) uint32 {
	if value <= 0 {
		return 0
	}
	if value > math.MaxUint32 {
		return math.MaxUint32
	}
	return uint32(value)
}

// clampUint32ToInt32 把 uint32 钳制到 int32 范围，避免高位为 1 时转成负数。
func clampUint32ToInt32(value uint32) int32 {
	if value > math.MaxInt32 {
		return math.MaxInt32
	}
	return int32(value)
}

// rowValue 返回列值，缺失返回 nil。
func rowValue(row tsdbx.Row, key string) any {
	return row[key]
}

func rowString(row tsdbx.Row, key string) string {
	switch value := rowValue(row, key).(type) {
	case nil:
		return ""
	case string:
		return value
	case []byte:
		return string(value)
	default:
		return fmt.Sprint(value)
	}
}

func rowInt64(row tsdbx.Row, key string) int64 {
	switch value := rowValue(row, key).(type) {
	case int64:
		return value
	case int32:
		return int64(value)
	case int:
		return int64(value)
	case uint64:
		return int64(value)
	case uint32:
		return int64(value)
	case uint16:
		return int64(value)
	case uint8:
		return int64(value)
	case float64:
		return int64(value)
	case float32:
		return int64(value)
	case bool:
		if value {
			return 1
		}
		return 0
	case string:
		parsed, _ := strconv.ParseInt(value, 10, 64)
		return parsed
	case []byte:
		parsed, _ := strconv.ParseInt(string(value), 10, 64)
		return parsed
	default:
		return 0
	}
}

func rowBool(row tsdbx.Row, key string) bool {
	switch value := rowValue(row, key).(type) {
	case bool:
		return value
	case string:
		parsed, _ := strconv.ParseBool(value)
		return parsed
	default:
		return rowInt64(row, key) != 0
	}
}

func rowFloat(row tsdbx.Row, key string) float64 {
	switch value := rowValue(row, key).(type) {
	case float64:
		return value
	case float32:
		return float64(value)
	case int64:
		return float64(value)
	case int32:
		return float64(value)
	case int:
		return float64(value)
	case uint32:
		return float64(value)
	case uint64:
		return float64(value)
	case bool:
		if value {
			return 1
		}
		return 0
	case string:
		parsed, _ := strconv.ParseFloat(value, 64)
		return parsed
	case []byte:
		parsed, _ := strconv.ParseFloat(string(value), 64)
		return parsed
	default:
		return 0
	}
}

// rowTimeMicro 读取时间列并统一为 Unix 微秒。
func rowTimeMicro(row tsdbx.Row, key string) int64 {
	switch value := rowValue(row, key).(type) {
	case time.Time:
		return value.UnixMicro()
	case int64:
		return value
	case string:
		if parsed, err := time.Parse(time.RFC3339Nano, value); err == nil {
			return parsed.UnixMicro()
		}
		return 0
	case []byte:
		if parsed, err := time.Parse(time.RFC3339Nano, string(value)); err == nil {
			return parsed.UnixMicro()
		}
		return 0
	default:
		return 0
	}
}

// bodyString 从 body_raw 解析出的 map 中读取字符串字段。
func bodyString(body map[string]any, key string) string {
	if body == nil {
		return ""
	}
	switch value := body[key].(type) {
	case nil:
		return ""
	case string:
		return value
	default:
		return fmt.Sprint(value)
	}
}

// bodyFloat 从 body_raw 解析出的 map 中读取数值字段。
func bodyFloat(body map[string]any, key string) float64 {
	if body == nil {
		return 0
	}
	switch value := body[key].(type) {
	case float64:
		return value
	case float32:
		return float64(value)
	case int64:
		return float64(value)
	case int:
		return float64(value)
	case string:
		parsed, _ := strconv.ParseFloat(value, 64)
		return parsed
	default:
		return 0
	}
}

// primaryValue 按主值列读取数值，供时间序列返回。
func primaryValue(row tsdbx.Row, valueColumn string) float64 {
	if valueColumn == "" {
		return 0
	}
	return rowFloat(row, valueColumn)
}
