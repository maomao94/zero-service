// Package rawpoint 把 IEC 104 的 ASDU 消息转换为时序库原始数据点。
//
// 落库结构按信息体结构拆分：32 个监视方向 asduTypeId 归并为 12 张超表。
// 非监视方向与未识别的 asduTypeId 在入库闸门直接丢弃，不落库。
// 同一点位（linkId+coa+ioa）在同一结构族内始终落同一张表，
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
	"github.com/tidwall/gjson"
	"github.com/wendy512/go-iecp5/asdu"
	"github.com/zeromicro/go-zero/core/logx"
)

// 超表名，与 model/sql/tdengine.sql 一一对应。
// 命名规则：超表名 = iec_ + asdutype.DataType 名称的 snake_case，
// 保证协议类型、Go 常量与超表名三者同一口径，新增类型时按此推导。
const (
	StableSinglePoint                            = "iec_single_point"
	StableDoublePoint                            = "iec_double_point"
	StableMeasuredValueScaled                    = "iec_measured_value_scaled"
	StableMeasuredValueNormal                    = "iec_measured_value_normal"
	StableStepPosition                           = "iec_step_position"
	StableBitString32                            = "iec_bit_string32"
	StableMeasuredValueFloat                     = "iec_measured_value_float"
	StableIntegratedTotals                       = "iec_integrated_totals"
	StableEventOfProtectionEquipment             = "iec_event_of_protection_equipment"
	StablePackedStartEventsOfProtectionEquipment = "iec_packed_start_events_of_protection_equipment"
	StablePackedOutputCircuitInfo                = "iec_packed_output_circuit_info"
	StablePackedSinglePointWithSCD               = "iec_packed_single_point_with_scd"
)

// 子表前缀。TDengine 表名库级唯一，不同超表下不能重名，因此每张超表独立前缀。
const (
	PrefixSinglePoint                            = "sp"
	PrefixDoublePoint                            = "dp"
	PrefixMeasuredValueScaled                    = "ms"
	PrefixMeasuredValueNormal                    = "mn"
	PrefixStepPosition                           = "stp"
	PrefixBitString32                            = "bo"
	PrefixMeasuredValueFloat                     = "mf"
	PrefixIntegratedTotals                       = "ctr"
	PrefixEventOfProtectionEquipment             = "ep"
	PrefixPackedStartEventsOfProtectionEquipment = "eps"
	PrefixPackedOutputCircuitInfo                = "epo"
	PrefixPackedSinglePointWithSCD               = "ps"
)

// tableSpec 一张超表的落库定义：稳定名、子表前缀、主值列、列结构与取值函数。
type tableSpec struct {
	dataType    asdutype.DataType
	stable      string
	prefix      string
	valueColumn string
	// comment 超表业务说明，供 SQL 管理器详情展示。
	comment     string
	valueCols   []tsdbx.Column
	buildValues func(body map[string]any) []any
	schema      tsdbx.Schema
}

var (
	// 公共头列：所有超表一致，顺序即 INSERT 列顺序。
	commonHeadColumns = []tsdbx.Column{
		{Name: "ts", Kind: tsdbx.KindTimestamp, Comment: "推送时间（MsgBody.time）"},
		{Name: "msg_id", Kind: tsdbx.KindString, Comment: "消息 ID（MsgBody.msgId）"},
		{Name: "trace_id", Kind: tsdbx.KindString, Comment: "消息追踪 ID（MsgBody.traceId）"},
		{Name: "host_v", Kind: tsdbx.KindString, Comment: "从站地址（MsgBody.host）"},
		{Name: "port_v", Kind: tsdbx.KindInt, Comment: "从站端口（MsgBody.port）"},
		{Name: "asdu", Kind: tsdbx.KindString, Comment: "104 类型英文名（MsgBody.asdu）"},
		{Name: "asdu_type_id", Kind: tsdbx.KindInt, Comment: "104 类型标识符（MsgBody.asduTypeId）"},
		{Name: "point_type", Kind: tsdbx.KindInt, Comment: "数据模型分类（MsgBody.pointType）"},
		{Name: "cot", Kind: tsdbx.KindInt, Comment: "传送原因：3=突发/自发，20=响应站召唤"},
		{Name: "body_time", Kind: tsdbx.KindString, Comment: "信息体时标原文（body.time），无时标 ASDU 为空字符串"},
	}
	// 公共尾列：原始 JSON 与扩展字段。
	// device_id / business_type 已提升为 TAG；设备名称只在关系库 iec_device，
	// 不落时序库，查询侧按 (station, device_id) 批量回填。
	commonTailColumns = []tsdbx.Column{
		{Name: "body_raw", Kind: tsdbx.KindString, Comment: "原始 body JSON（MsgBody.body）"},
		{Name: "ext_1", Kind: tsdbx.KindString, Comment: "点位映射扩展字段1，如 alarm/normal/control"},
		{Name: "ext_2", Kind: tsdbx.KindString, Comment: "点位映射扩展字段2"},
		{Name: "ext_3", Kind: tsdbx.KindString, Comment: "点位映射扩展字段3"},
		{Name: "ext_4", Kind: tsdbx.KindString, Comment: "点位映射扩展字段4"},
		{Name: "ext_5", Kind: tsdbx.KindString, Comment: "点位映射扩展字段5"},
	}
	// 标签列：点位维度 + 绑定指纹 + 设备/业务维度，所有超表一致。
	// tag_station 是业务站点分组；tag_link_id 是链路技术标识（由 link_key 派生）；
	// tag_point_id 是 <linkId>_<coa>_<ioa> 的明文点位标识，coa/ioa 由该标识解析，不单独建 tag；
	// tag_binding_hash 是点位语义绑定指纹，与子表名后缀同源；
	// tag_device_id / tag_business_type 未匹配时统一写 __unassigned__。
	stableTags = []tsdbx.Column{
		{Name: "tag_station", Kind: tsdbx.KindString, Comment: "业务站点标识，来自 IecServerConfig[].Station"},
		{Name: "tag_link_id", Kind: tsdbx.KindString, Comment: "链路技术标识，由 link_key 派生：h + base36(link_key)"},
		{Name: "tag_point_id", Kind: tsdbx.KindString, Comment: "点位全局唯一标识：<linkId>_<coa>_<ioa>"},
		{Name: "tag_binding_hash", Kind: tsdbx.KindString, Comment: "点位语义绑定指纹：b + 50 位 base36(sha256(point_id \x1f device_id \x1f business_type))"},
		{Name: "tag_device_id", Kind: tsdbx.KindString, Comment: "业务设备标识，未匹配写 __unassigned__"},
		{Name: "tag_business_type", Kind: tsdbx.KindString, Comment: "业务类型编码，未匹配写 __unassigned__"},
	}

	specByDataType = map[asdutype.DataType]*tableSpec{}
	specByStable   = map[string]*tableSpec{}
	schemaIndex    = map[string]tsdbx.Schema{}
	specList       []*tableSpec
)

func init() {
	specs := []*tableSpec{
		{
			dataType:    asdutype.SinglePoint,
			stable:      StableSinglePoint,
			prefix:      PrefixSinglePoint,
			valueColumn: "ioa_value",
			comment:     "单点遥信（M_SP_NA_1=1 / M_SP_TA_1=2 / M_SP_TB_1=30）",
			valueCols: append([]tsdbx.Column{
				{Name: "ioa_value", Kind: tsdbx.KindBool, Comment: "单点状态：true=合/动作，false=分/未动作"},
			}, qdsColumns()...),
			buildValues: func(body map[string]any) []any {
				return append([]any{boolValue(body["value"])}, qdsValues(body)...)
			},
		},
		{
			dataType:    asdutype.DoublePoint,
			stable:      StableDoublePoint,
			prefix:      PrefixDoublePoint,
			valueColumn: "ioa_value",
			comment:     "双点遥信（M_DP_NA_1=3 / M_DP_TA_1=4 / M_DP_TB_1=31）",
			valueCols: append([]tsdbx.Column{
				{Name: "ioa_value", Kind: tsdbx.KindInt, Comment: "双点状态：0=中间/不确定，1=开，2=合，3=不确定"},
			}, qdsColumns()...),
			buildValues: func(body map[string]any) []any {
				return append([]any{intValue(body["value"])}, qdsValues(body)...)
			},
		},
		{
			dataType:    asdutype.MeasuredValueScaled,
			stable:      StableMeasuredValueScaled,
			prefix:      PrefixMeasuredValueScaled,
			valueColumn: "ioa_value",
			comment:     "标度化遥测值（M_ME_NB_1=11 / M_ME_TB_1=12 / M_ME_TE_1=35）",
			valueCols: append([]tsdbx.Column{
				{Name: "ioa_value", Kind: tsdbx.KindInt, Comment: "标度化遥测值（原始整数，按业务系数换算）"},
			}, qdsColumns()...),
			buildValues: func(body map[string]any) []any {
				return append([]any{intValue(body["value"])}, qdsValues(body)...)
			},
		},
		{
			dataType:    asdutype.MeasuredValueNormal,
			stable:      StableMeasuredValueNormal,
			prefix:      PrefixMeasuredValueNormal,
			valueColumn: "ioa_value",
			comment:     "归一化遥测值（M_ME_NA_1=9 / M_ME_TA_1=10 / M_ME_ND_1=21 / M_ME_TD_1=34）",
			valueCols: append([]tsdbx.Column{
				{Name: "ioa_value", Kind: tsdbx.KindInt, Comment: "归一化遥测值（-32768~32767 归一化整数）"},
			}, qdsColumns()...),
			buildValues: func(body map[string]any) []any {
				return append([]any{intValue(body["value"])}, qdsValues(body)...)
			},
		},
		{
			dataType:    asdutype.StepPosition,
			stable:      StableStepPosition,
			prefix:      PrefixStepPosition,
			valueColumn: "ioa_value",
			comment:     "步位置信息（M_ST_NA_1=5 / M_ST_TA_1=6 / M_ST_TB_1=32）",
			valueCols: append([]tsdbx.Column{
				{Name: "ioa_value", Kind: tsdbx.KindInt, Comment: "步位置值（-64~63）"},
				{Name: "has_transient", Kind: tsdbx.KindBool, Comment: "是否处于瞬变状态（transient）"},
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
			comment:     "32 位比特串（M_BO_NA_1=7 / M_BO_TA_1=8 / M_BO_TB_1=33）",
			valueCols: append([]tsdbx.Column{
				{Name: "ioa_value", Kind: tsdbx.KindInt, Comment: "32 位比特串原始值（按位解释）"},
				{Name: "bsi", Kind: tsdbx.KindString, Comment: "由 value 派生的 32 位二进制串（固定 32 位、最左 bit31）"},
			}, qdsColumns()...),
			buildValues: func(body map[string]any) []any {
				return append([]any{intValue(body["value"]), stringValue(body["bsi"])}, qdsValues(body)...)
			},
		},
		{
			dataType:    asdutype.MeasuredValueFloat,
			stable:      StableMeasuredValueFloat,
			prefix:      PrefixMeasuredValueFloat,
			valueColumn: "ioa_value",
			comment:     "短浮点遥测值（M_ME_NC_1=13 / M_ME_TC_1=14 / M_ME_TF_1=36）",
			valueCols: append([]tsdbx.Column{
				{Name: "ioa_value", Kind: tsdbx.KindFloat, Comment: "短浮点遥测值（IEEE 754 单精度）"},
			}, qdsColumns()...),
			buildValues: func(body map[string]any) []any {
				return append([]any{floatValue(body["value"])}, qdsValues(body)...)
			},
		},
		{
			dataType:    asdutype.IntegratedTotals,
			stable:      StableIntegratedTotals,
			prefix:      PrefixIntegratedTotals,
			valueColumn: "counter_reading",
			comment:     "累计量（M_IT_NA_1=15 / M_IT_TA_1=16 / M_IT_TB_1=37）",
			valueCols: []tsdbx.Column{
				{Name: "counter_reading", Kind: tsdbx.KindInt, Comment: "累计量读数"},
				{Name: "seq_number", Kind: tsdbx.KindInt, Comment: "累计量顺序号"},
				{Name: "has_carry", Kind: tsdbx.KindBool, Comment: "是否进位或溢出"},
				{Name: "is_adjusted", Kind: tsdbx.KindBool, Comment: "是否人工调整"},
				{Name: "is_invalid", Kind: tsdbx.KindBool, Comment: "是否无效"},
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
			stable:      StableEventOfProtectionEquipment,
			prefix:      PrefixEventOfProtectionEquipment,
			valueColumn: "event",
			comment:     "继电保护事件（M_EP_TA_1=17 / M_EP_TD_1=38）",
			valueCols: append(append([]tsdbx.Column{
				{Name: "event", Kind: tsdbx.KindInt, Comment: "事件状态"},
			}, qdpColumns()...), tsdbx.Column{Name: "msec", Kind: tsdbx.KindInt, Comment: "事件经过时间，单位毫秒"}),
			buildValues: func(body map[string]any) []any {
				return append(append([]any{intValue(body["event"])}, qdpValues(body)...), intValue(body["msec"]))
			},
		},
		{
			dataType:    asdutype.PackedStartEventsOfProtectionEquipment,
			stable:      StablePackedStartEventsOfProtectionEquipment,
			prefix:      PrefixPackedStartEventsOfProtectionEquipment,
			valueColumn: "event",
			comment:     "继电保护成组启动事件（M_EP_TB_1=18 / M_EP_TE_1=39）",
			valueCols: append(append([]tsdbx.Column{
				{Name: "event", Kind: tsdbx.KindInt, Comment: "成组启动事件位串（body.event），按设备点表解释"},
				{Name: "gs", Kind: tsdbx.KindBool, Comment: "总启动（BS1[1]）"},
				{Name: "sl1", Kind: tsdbx.KindBool, Comment: "A相保护启动（BS1[2]）"},
				{Name: "sl2", Kind: tsdbx.KindBool, Comment: "B相保护启动（BS1[3]）"},
				{Name: "sl3", Kind: tsdbx.KindBool, Comment: "C相保护启动（BS1[4]）"},
				{Name: "sie", Kind: tsdbx.KindBool, Comment: "接地电流保护启动（BS1[5]）"},
				{Name: "srd", Kind: tsdbx.KindBool, Comment: "反向保护启动（BS1[6]）"},
				{Name: "res1", Kind: tsdbx.KindBool, Comment: "保留位 BS2[7]"},
				{Name: "res2", Kind: tsdbx.KindBool, Comment: "保留位 BS2[8]"},
			}, qdpColumns()...), tsdbx.Column{Name: "msec", Kind: tsdbx.KindInt, Comment: "事件经过时间，单位毫秒"}),
			buildValues: func(body map[string]any) []any {
				values := []any{
					intValue(body["event"]),
					boolValue(body["gs"]),
					boolValue(body["sl1"]),
					boolValue(body["sl2"]),
					boolValue(body["sl3"]),
					boolValue(body["sie"]),
					boolValue(body["srd"]),
					boolValue(body["res1"]),
					boolValue(body["res2"]),
				}
				return append(append(values, qdpValues(body)...), intValue(body["msec"]))
			},
		},
		{
			dataType:    asdutype.PackedOutputCircuitInfo,
			stable:      StablePackedOutputCircuitInfo,
			prefix:      PrefixPackedOutputCircuitInfo,
			valueColumn: "oci",
			comment:     "继电保护成组输出电路信息（M_EP_TC_1=19 / M_EP_TF_1=40）",
			valueCols: append(append([]tsdbx.Column{
				{Name: "oci", Kind: tsdbx.KindInt, Comment: "输出电路信息位串（OCI）"},
				{Name: "gc", Kind: tsdbx.KindBool, Comment: "总命令输出至输出电路（BS1[1]）"},
				{Name: "cl1", Kind: tsdbx.KindBool, Comment: "A相保护命令输出至输出电路（BS1[2]）"},
				{Name: "cl2", Kind: tsdbx.KindBool, Comment: "B相保护命令输出至输出电路（BS1[3]）"},
				{Name: "cl3", Kind: tsdbx.KindBool, Comment: "C相保护命令输出至输出电路（BS1[4]）"},
				{Name: "res1", Kind: tsdbx.KindBool, Comment: "保留位 BS4[5]"},
				{Name: "res2", Kind: tsdbx.KindBool, Comment: "保留位 BS4[6]"},
				{Name: "res3", Kind: tsdbx.KindBool, Comment: "保留位 BS4[7]"},
				{Name: "res4", Kind: tsdbx.KindBool, Comment: "保留位 BS4[8]"},
			}, qdpColumns()...), tsdbx.Column{Name: "msec", Kind: tsdbx.KindInt, Comment: "事件经过时间，单位毫秒"}),
			buildValues: func(body map[string]any) []any {
				values := []any{
					intValue(body["oci"]),
					boolValue(body["gc"]),
					boolValue(body["cl1"]),
					boolValue(body["cl2"]),
					boolValue(body["cl3"]),
					boolValue(body["res1"]),
					boolValue(body["res2"]),
					boolValue(body["res3"]),
					boolValue(body["res4"]),
				}
				return append(append(values, qdpValues(body)...), intValue(body["msec"]))
			},
		},
		{
			dataType:    asdutype.PackedSinglePointWithSCD,
			stable:      StablePackedSinglePointWithSCD,
			prefix:      PrefixPackedSinglePointWithSCD,
			valueColumn: "scd",
			comment:     "带变位检出的成组单点信息（M_PS_NA_1=20）",
			valueCols: append([]tsdbx.Column{
				{Name: "scd", Kind: tsdbx.KindInt, Comment: "状态和状态变位检出（SCD）"},
				{Name: "st", Kind: tsdbx.KindString, Comment: "scd 低 16 位状态字串（由 scd 派生）"},
				{Name: "cd", Kind: tsdbx.KindString, Comment: "scd 高 16 位变位检出串（由 scd 派生）"},
			}, qdsColumns()...),
			buildValues: func(body map[string]any) []any {
				return append([]any{
					intValue(body["scd"]),
					stringValue(body["st"]),
					stringValue(body["cd"]),
				}, qdsValues(body)...)
			},
		},
	}

	specList = specs
	for _, spec := range specs {
		spec.schema = newSchema(spec.stable, spec.valueColumn, spec.comment, spec.valueCols)
		specByDataType[spec.dataType] = spec
		specByStable[spec.stable] = spec
		schemaIndex[spec.stable] = spec.schema
	}
}

// Schemas 返回全部超表结构，按建表声明顺序返回，保证前端目录顺序稳定。
func Schemas() []tsdbx.Schema {
	schemas := make([]tsdbx.Schema, 0, len(specList))
	for _, spec := range specList {
		schemas = append(schemas, spec.schema)
	}
	return schemas
}

// SchemaOf 返回指定超表的结构定义，供详情接口按名查询。
func SchemaOf(stable string) (tsdbx.Schema, bool) {
	schema, ok := schemaIndex[stable]
	return schema, ok
}

// TableName 生成子表名：<prefix>_<point_id>_<binding_hash>。
// point_id 为 <linkId>_<coa>_<ioa> 明文标识，binding_hash 为点位语义绑定指纹；
// 同一语义绑定复用同一子表，绑定变化时 hash 变化生成新子表，旧子表保持不变。
func TableName(prefix, pointID, bindingHash string) string {
	if prefix == "" || !util.ValidPointID(pointID) || !util.ValidBindingHash(bindingHash) {
		return ""
	}
	return fmt.Sprintf("%s_%s_%s", prefix, pointID, bindingHash)
}

// PointTable 返回点位在指定超表中的子表名：<超表前缀>_<point_id>_<binding_hash>。
// stable 未知、point_id 或 binding_hash 非法时 ok=false，避免调用方拿外部输入拼出裸 SQL。
func PointTable(stable, pointID, bindingHash string) (string, bool) {
	spec, ok := specByStable[stable]
	if !ok {
		return "", false
	}
	table := TableName(spec.prefix, pointID, bindingHash)
	if table == "" {
		return "", false
	}
	return table, true
}

// Stable 返回点位所在超表名与主值列，供查询侧按 point_type 定位数据。
// 查询走超表并按标签过滤，避免点位子表尚未创建时直接报错。
func Stable(dataType asdutype.DataType) (stable, valueColumn string, ok bool) {
	spec, ok := specByDataType[dataType]
	if !ok {
		return "", "", false
	}
	return spec.stable, spec.valueColumn, true
}

// resolveStation 返回业务站点标识。station 是必填字段，不再从 metaData.stationId 兜底。
func resolveStation(m *streamevent.MsgBody) (string, error) {
	station := strings.TrimSpace(m.Station)
	if err := util.ValidateTopicSegment("station", station, util.StationMaxBytes); err != nil {
		return "", fmt.Errorf("%w (host=%q port=%d)", err, m.Host, m.Port)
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
// body 解析失败、缺少 ioa、station/host/port 非法、非监视方向或类型字段不合法时返回 ok=false。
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

	deviceID := resolveDeviceID(m)
	businessType := resolveBusinessType(m)
	bindingHash := util.BindingHash(pointID, deviceID, businessType)
	if bindingHash == "" {
		return tsdbx.Point{}, fmt.Errorf("build binding hash failed (pointId=%q deviceId=%q businessType=%q)", pointID, deviceID, businessType)
	}
	table := TableName(spec.prefix, pointID, bindingHash)
	if table == "" {
		return tsdbx.Point{}, fmt.Errorf("build table name failed (pointId=%q bindingHash=%q)", pointID, bindingHash)
	}
	return tsdbx.Point{
		Stable: spec.stable,
		Table:  table,
		Tags:   []any{station, linkID, pointID, bindingHash, deviceID, businessType},
		Values: values,
	}, nil
}

// resolveDeviceID 返回业务设备标识，未配置、超长或非法时统一落 __unassigned__。
func resolveDeviceID(m *streamevent.MsgBody) string {
	value := strings.TrimSpace(m.GetPm().GetDeviceId())
	if util.IsUnassigned(value, util.DeviceIDMaxBytes) ||
		util.ValidateTopicSegment("deviceId", value, util.DeviceIDMaxBytes) != nil {
		return util.Unassigned
	}
	return value
}

// resolveBusinessType 返回业务类型编码，未配置、超长或非法时统一落 __unassigned__。
func resolveBusinessType(m *streamevent.MsgBody) string {
	value := strings.TrimSpace(m.GetPm().GetBusinessType())
	if util.IsUnassigned(value, util.BusinessTypeMaxBytes) {
		return util.Unassigned
	}
	return value
}

// ValidateTypeFields 校验 ASDU 类型字段是否合法：
// asduTypeId 必须是已建模的监视方向类型（未识别类型直接拒绝），
// pointType 必须与 asduTypeId 推导值一致，asdu 英文名必须与 asduTypeId 对应。
func ValidateTypeFields(asduName string, asduTypeID, pointType int) error {
	if asduTypeID < 0 || asduTypeID > 255 {
		return fmt.Errorf("invalid asduTypeId %d", asduTypeID)
	}
	dataType := asdutype.GetDataType(asdu.TypeID(asduTypeID))
	if !asdutype.IsMonitoring(dataType) {
		return fmt.Errorf("non-monitoring or unknown asduTypeId %d", asduTypeID)
	}
	if pointType != int(dataType) {
		return fmt.Errorf("pointType mismatch: got %d, want %d (asduTypeId %d)", pointType, int(dataType), asduTypeID)
	}
	if want := asdutype.GenTypeName(asdu.TypeID(asduTypeID)); asduName != want {
		return fmt.Errorf("asdu mismatch: got %q, want %q (asduTypeId %d)", asduName, want, asduTypeID)
	}
	return nil
}

// ValidateRawASDU 从原始 ASDU JSON 中提取类型字段并校验合法性，
// 供消费侧在入队/转发前快速拦截非法报文。
func ValidateRawASDU(raw string) error {
	result := gjson.Parse(raw)
	if !result.IsObject() {
		return errors.New("asdu message is not a JSON object")
	}
	return ValidateTypeFields(
		result.Get("asdu").String(),
		int(result.Get("asduTypeId").Int()),
		int(result.Get("pointType").Int()),
	)
}

// resolveSpec 按 asduTypeId 选择超表，并校验类型字段合法性。
func resolveSpec(m *streamevent.MsgBody) (*tableSpec, error) {
	if err := ValidateTypeFields(m.Asdu, int(m.AsduTypeId), int(m.PointType)); err != nil {
		return nil, err
	}
	dataType := asdutype.GetDataType(asdu.TypeID(m.AsduTypeId))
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

func newSchema(stable, valueColumn, comment string, valueCols []tsdbx.Column) tsdbx.Schema {
	columns := make([]tsdbx.Column, 0, len(commonHeadColumns)+len(valueCols)+len(commonTailColumns))
	columns = append(columns, commonHeadColumns...)
	columns = append(columns, valueCols...)
	columns = append(columns, commonTailColumns...)
	return tsdbx.Schema{Stable: stable, Comment: comment, ValueColumn: valueColumn, Columns: columns, Tags: stableTags}
}

func qdsColumns() []tsdbx.Column {
	return []tsdbx.Column{
		{Name: "qds", Kind: tsdbx.KindInt, Comment: "品质描述字（QDS），品质位的原始来源"},
		{Name: "ov", Kind: tsdbx.KindBool, Comment: "溢出标志"},
		{Name: "bl", Kind: tsdbx.KindBool, Comment: "闭锁标志"},
		{Name: "sb", Kind: tsdbx.KindBool, Comment: "取代标志"},
		{Name: "nt", Kind: tsdbx.KindBool, Comment: "非当前值标志"},
		{Name: "iv", Kind: tsdbx.KindBool, Comment: "无效标志"},
	}
}

func qdpColumns() []tsdbx.Column {
	return []tsdbx.Column{
		{Name: "qdp", Kind: tsdbx.KindInt, Comment: "品质描述字（QDP）"},
		{Name: "ei", Kind: tsdbx.KindBool, Comment: "动作时间无效标志（EI）"},
		{Name: "bl", Kind: tsdbx.KindBool, Comment: "闭锁标志"},
		{Name: "sb", Kind: tsdbx.KindBool, Comment: "取代标志"},
		{Name: "nt", Kind: tsdbx.KindBool, Comment: "非当前值标志"},
		{Name: "iv", Kind: tsdbx.KindBool, Comment: "无效标志"},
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

// 以下取值函数在字段缺失或类型不符时返回 nil，落库渲染为 NULL。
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

// stringValue 透传字符串字段；缺失或类型不符时返回 nil。
func stringValue(v any) any {
	if s, ok := v.(string); ok {
		return s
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
