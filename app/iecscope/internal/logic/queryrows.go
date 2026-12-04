package logic

import (
	"time"

	"zero-service/app/iecscope/iecscope"
)

// pointRow ListPoints 查询结果。
//
// 标签列由落库侧保证非空；数值/设备名称使用 any 承接驱动返回类型与 NULL。
type pointRow struct {
	// 子表名，GROUP BY TBNAME 后的点位唯一表标识。
	TableName string `db:"table_name"`
	// 点位全局唯一标识。
	PointID string `db:"point_id"`
	// 业务站点标识。
	StationID string `db:"station_id"`
	// 装置（采集链路）标识。
	LinkID string `db:"link_id"`
	// 104 公共地址。
	Coa any `db:"coa"`
	// 104 信息对象地址。
	Ioa any `db:"ioa"`
	// 业务设备标识，未配置时落 __unassigned__。
	DeviceID string `db:"device_id"`
	// 业务类型编码，未配置时落 __unassigned__。
	BusinessType string `db:"business_type"`
	// 设备名称，由点位映射冗余写入，可能为 NULL。
	DeviceName any `db:"device_name"`
}

// toPointItem 把点位目录行转换为点位元数据。
func (r pointRow) toPointItem(info pointTypeInfo) *iecscope.PointItem {
	return &iecscope.PointItem{
		PointId:      r.PointID,
		StationId:    r.StationID,
		LinkId:       r.LinkID,
		PointType:    info.pointType,
		ValueType:    info.valueType,
		Coa:          valueUint32(r.Coa),
		Ioa:          valueUint32(r.Ioa),
		DeviceId:     r.DeviceID,
		DeviceName:   valueString(r.DeviceName),
		BusinessType: r.BusinessType,
	}
}

// seriesRow QuerySeries 查询结果，原始点和降采样共用 point_value 别名。
type seriesRow struct {
	// 原始点为记录时间；降采样为窗口起点 _wstart。
	Ts time.Time `db:"ts"`
	// 主值；原始点取超表值列，降采样取聚合结果，类型可能为 BOOL/INT/FLOAT。
	PointValue any `db:"point_value"`
}

// pointRecordRow QueryLatest / QueryRecords 查询结果。
//
// 13 张超表的值列和品质列不同，这里用联合结构承接；未查询的列保持 nil，
// 由 toPointRecord 按 pointTypeInfo 的 valueColumn/hasColumn 解释。
type pointRecordRow struct {
	// TableName 子表名。
	TableName string `db:"table_name"`
	// PointID 点位全局唯一标识。
	PointID string `db:"point_id"`
	// StationID 业务站点标识。
	StationID string `db:"station_id"`
	// LinkID 装置（采集链路）标识。
	LinkID string `db:"link_id"`
	// Coa 104 公共地址。
	Coa any `db:"coa"`
	// Ioa 104 信息对象地址。
	Ioa any `db:"ioa"`
	// DeviceID 业务设备标识，未配置时为 __unassigned__。
	DeviceID string `db:"device_id"`
	// BusinessType 业务类型编码，未配置时为 __unassigned__。
	BusinessType string `db:"business_type"`
	// DeviceName 设备名称，可能为 NULL。
	DeviceName any `db:"device_name"`

	// Ts 记录时间；QueryLatest 为 LAST_ROW(ts)。
	Ts time.Time `db:"ts"`
	// MsgID 消息标识。
	MsgID any `db:"msg_id"`
	// TraceID 链路追踪标识。
	TraceID any `db:"trace_id"`
	// HostV 采集主机。
	HostV any `db:"host_v"`
	// PortV 采集端口。
	PortV any `db:"port_v"`
	// Asdu 104 类型英文名。
	Asdu any `db:"asdu"`
	// AsduTypeID 104 类型标识符。
	AsduTypeID any `db:"asdu_type_id"`
	// PointType 消息体业务分类编号。
	PointType any `db:"point_type"`
	// BodyTime 信息体时标原文。
	BodyTime any `db:"body_time"`

	// IoaValue 遥信/遥测主值。
	IoaValue any `db:"ioa_value"`
	// Qds 品质描述字原始值。
	Qds any `db:"qds"`
	// Ov 溢出标志。
	Ov any `db:"ov"`
	// Bl 闭锁标志。
	Bl any `db:"bl"`
	// Sb 取代标志。
	Sb any `db:"sb"`
	// Nt 非当前值标志。
	Nt any `db:"nt"`
	// Iv 无效标志。
	Iv any `db:"iv"`
	// HasTransient 步位置瞬变标志。
	HasTransient any `db:"has_transient"`
	// CounterReading 累计量读数。
	CounterReading any `db:"counter_reading"`
	// SeqNumber 累计量顺序号。
	SeqNumber any `db:"seq_number"`
	// HasCarry 累计量进位标志。
	HasCarry any `db:"has_carry"`
	// IsAdjusted 累计量人工调整标志。
	IsAdjusted any `db:"is_adjusted"`
	// IsInvalid 累计量无效标志。
	IsInvalid any `db:"is_invalid"`
	// Event 继电保护事件值。
	Event any `db:"event"`
	// Oci 成组输出电路信息值。
	Oci any `db:"oci"`
	// Scd 带变位检出的成组单点值。
	Scd any `db:"scd"`
	// Qdp 保护事件品质描述字。
	Qdp any `db:"qdp"`
	// Ei 保护事件 ElapsedTime 标志。
	Ei any `db:"ei"`
	// Msec 保护事件毫秒部分。
	Msec any `db:"msec"`

	// BodyRaw 完整协议 body JSON；仅 include_body_raw=true 时查询。
	BodyRaw any `db:"body_raw"`
	// Ext1 扩展字段 1。
	Ext1 any `db:"ext_1"`
	// Ext2 扩展字段 2。
	Ext2 any `db:"ext_2"`
	// Ext3 扩展字段 3。
	Ext3 any `db:"ext_3"`
	// Ext4 扩展字段 4。
	Ext4 any `db:"ext_4"`
	// Ext5 扩展字段 5。
	Ext5 any `db:"ext_5"`
}

// value 按主值列名读取对应字段。
func (r pointRecordRow) value(column string) any {
	switch column {
	case "ioa_value":
		return r.IoaValue
	case "counter_reading":
		return r.CounterReading
	case "event":
		return r.Event
	case "oci":
		return r.Oci
	case "scd":
		return r.Scd
	default:
		return nil
	}
}

// stableRow information_schema.ins_tags 查询结果。
type stableRow struct {
	// 点位实际所在的超表名，用于反查 pointTypeInfo。
	StableName string `db:"stable_name"`
}

// statRow 目录、点位统计、能效、计数统计的联合结果结构。
//
// 各接口按需选择列，未查询列为 nil；标签列由落库侧保证非空。
// 数值/时间/布尔列统一用 any 承接，兼容 TDengine 不同返回类型与 NULL。
type statRow struct {
	// TableName 子表名，GROUP BY TBNAME 后的点位唯一表标识。
	TableName string `db:"table_name"`
	// StationID 业务站点标识。
	StationID string `db:"tag_station"`
	// LinkID 装置（采集链路）标识。
	LinkID string `db:"tag_link_id"`
	// PointID 点位全局唯一标识。
	PointID string `db:"tag_point_id"`
	// DeviceID 业务设备标识，未配置时为 __unassigned__。
	DeviceID string `db:"tag_device_id"`
	// BusinessType 业务类型编码，未配置时为 __unassigned__。
	BusinessType string `db:"business_type"`
	// DeviceName 设备名称，可能为 NULL。
	DeviceName any `db:"device_name"`
	// Coa 104 公共地址。
	Coa any `db:"coa"`
	// Ioa 104 信息对象地址。
	Ioa any `db:"ioa"`

	// PointCount 点位数。
	PointCount any `db:"point_count"`
	// ActivePointCount 活跃点位数。
	ActivePointCount any `db:"active_point_count"`
	// DataCount 窗口内数据条数。
	DataCount any `db:"data_count"`
	// InvalidCount 窗口内无效记录条数。
	InvalidCount any `db:"invalid_count"`
	// Cnt 计数统计的时间桶条数。
	Cnt any `db:"cnt"`

	// FirstTs 窗口内最早记录时间。
	FirstTs any `db:"first_ts"`
	// LastTs 窗口内最后记录时间。
	LastTs any `db:"last_ts"`
	// Ts 记录时间或窗口起点 _wstart。
	Ts any `db:"ts"`

	// FirstValue 窗口内累计量首值。
	FirstValue any `db:"first_value"`
	// LastValue 窗口内累计量末值或点位最新值。
	LastValue any `db:"last_value"`
	// SampleCount 窗口内参与统计的记录条数。
	SampleCount any `db:"sample_count"`
	// Consumption 累计量窗口差值合计（复位窗口不计入）。
	Consumption any `db:"consumption"`
	// HasReset 累计量窗口内是否存在复位点位。
	HasReset any `db:"has_reset"`
	// HasCarry 累计量窗口内是否进位。
	HasCarry any `db:"has_carry"`
	// IsAdjusted 累计量窗口内是否人工调整。
	IsAdjusted any `db:"is_adjusted"`
	// Avg 模拟量窗口平均值。
	Avg any `db:"avg_value"`
	// Max 模拟量窗口最大值。
	Max any `db:"max_value"`
	// Min 模拟量窗口最小值。
	Min any `db:"min_value"`
}
