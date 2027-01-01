package logic

import (
	"time"
)

// seriesRow QuerySeries 查询结果，原始点和降采样共用 point_value 别名。
type seriesRow struct {
	// 原始点为记录时间；降采样为窗口起点 _wstart。
	Ts time.Time `db:"ts"`
	// 主值；原始点取超表值列，降采样取聚合结果，类型可能为 BOOL/INT/FLOAT。
	PointValue any `db:"point_value"`
}

// changeRow QueryChanges 查询结果。
// 外层仅保留发生变化的记录，prev_value / prev_ts 来自 LAG 窗口函数，恒非空。
type changeRow struct {
	// Ts 当前记录时间（变位时刻）。
	Ts time.Time `db:"ts"`
	// PrevTs 上一条记录时间；驱动可能返回 time.Time 或文本，由 valueTime 统一解析。
	PrevTs any `db:"prev_ts"`
	// PointID 点位全局唯一标识。
	PointID string `db:"point_id"`
	// StationID 业务站点标识。
	StationID string `db:"station_id"`
	// LinkID 采集链路标识。
	LinkID string `db:"link_id"`
	// DeviceID 业务设备标识。
	DeviceID string `db:"device_id"`
	// BusinessType 业务类型编码。
	BusinessType string `db:"business_type"`
	// BindingHash 子表绑定指纹。
	BindingHash string `db:"binding_hash"`
	// PointValue 当前主值。
	PointValue any `db:"point_value"`
	// PrevValue 上一条记录主值。
	PrevValue any `db:"prev_value"`
}

// alarmEventRow QueryAlarmEvents 查询结果。
type alarmEventRow struct {
	// TableName 子表名。
	TableName string `db:"table_name"`
	// PointID 点位全局唯一标识。
	PointID string `db:"point_id"`
	// StationID 业务站点标识。
	StationID string `db:"station_id"`
	// LinkID 采集链路标识。
	LinkID string `db:"link_id"`
	// DeviceID 业务设备标识。
	DeviceID string `db:"device_id"`
	// BusinessType 业务类型编码。
	BusinessType string `db:"business_type"`
	// BindingHash 子表绑定指纹。
	BindingHash string `db:"binding_hash"`
	// Ts 告警事件时间。
	Ts time.Time `db:"ts"`
	// MsgID 原始消息 ID。
	MsgID any `db:"msg_id"`
	// TraceID 链路追踪 ID。
	TraceID    any      `db:"trace_id"`
	IoaValue   float64  `db:"ioa_value"`
	PointType  int32    `db:"point_type"`
	AsduTypeID int32    `db:"asdu_type_id"`
	AlarmType  string   `db:"alarm_type"`
	RuleCode   string   `db:"rule_code"`
	Threshold  *float64 `db:"threshold"`
	// Qds 品质描述字。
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
	// BodyRaw 原始 body JSON，用于解析 qdsDesc 等派生字段。
	BodyRaw any `db:"body_raw"`
	// Cot 传送原因。
	Cot any `db:"cot"`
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
	// LinkID 采集链路标识。
	LinkID string `db:"link_id"`
	// DeviceID 业务设备标识，未配置时为 __unassigned__。
	DeviceID string `db:"device_id"`
	// BusinessType 业务类型编码，未配置时为 __unassigned__。
	BusinessType string `db:"business_type"`
	// BindingHash 子表绑定指纹。
	BindingHash string `db:"binding_hash"`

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
	// Cot 传送原因 (Cause of Transmission)，取值 1~47。
	Cot any `db:"cot"`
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
	// Gc 总命令输出至输出电路。
	Gc any `db:"gc"`
	// Cl1 A 相保护命令输出至输出电路。
	Cl1 any `db:"cl1"`
	// Cl2 B 相保护命令输出至输出电路。
	Cl2 any `db:"cl2"`
	// Cl3 C 相保护命令输出至输出电路。
	Cl3 any `db:"cl3"`
	// Res1 保留位：输出电路 BS4[5] / 成组启动事件 BS2[7]。
	Res1 any `db:"res1"`
	// Res2 保留位：输出电路 BS4[6] / 成组启动事件 BS2[8]。
	Res2 any `db:"res2"`
	// Res3 输出电路信息：保留位 BS4[7]。
	Res3 any `db:"res3"`
	// Res4 输出电路信息：保留位 BS4[8]。
	Res4 any `db:"res4"`
	// Gs 成组启动事件：总启动。
	Gs any `db:"gs"`
	// Sl1 成组启动事件：A 相保护启动。
	Sl1 any `db:"sl1"`
	// Sl2 成组启动事件：B 相保护启动。
	Sl2 any `db:"sl2"`
	// Sl3 成组启动事件：C 相保护启动。
	Sl3 any `db:"sl3"`
	// Sie 成组启动事件：接地电流保护启动。
	Sie any `db:"sie"`
	// Srd 成组启动事件：反向保护启动。
	Srd any `db:"srd"`
	// Scd 带变位检出的成组单点值。
	Scd any `db:"scd"`
	// Bsi 32 位比特串的二进制视图。
	Bsi any `db:"bsi"`
	// St scd 低 16 位状态字串。
	St any `db:"st"`
	// Cd scd 高 16 位变位检出串。
	Cd any `db:"cd"`
	// Qdp 保护事件品质描述字。
	Qdp any `db:"qdp"`
	// Ei 保护事件 ElapsedTime 标志。
	Ei any `db:"ei"`
	// Msec 保护事件毫秒部分。
	Msec any `db:"msec"`

	// BodyRaw 完整协议 body JSON；记录类查询始终返回。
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

// statRow 目录、点位统计、能效、计数统计的联合结果结构。
//
// 各接口按需选择列，未查询列为 nil；标签列由落库侧保证非空。
// 数值/时间/布尔列统一用 any 承接，兼容 TDengine 不同返回类型与 NULL。
type statRow struct {
	// TableName 子表名（兼容字段，业务 SQL 不再按 TBNAME 分组）。
	TableName string `db:"table_name"`
	// StationID 业务站点标识。
	StationID string `db:"station_id"`
	// LinkID 采集链路标识。
	LinkID string `db:"link_id"`
	// PointID 点位全局唯一标识。
	PointID string `db:"point_id"`
	// DeviceID 业务设备标识，未配置时为 __unassigned__。
	DeviceID string `db:"device_id"`
	// BusinessType 业务类型编码，未配置时为 __unassigned__。
	BusinessType string `db:"business_type"`
	// BindingHash 子表绑定指纹。
	BindingHash string `db:"binding_hash"`

	// PointCount 点位数。
	PointCount any `db:"point_count"`
	// ActivePointCount 活跃点位数。
	ActivePointCount any `db:"active_point_count"`
	// DataCount 窗口内数据条数。
	DataCount any `db:"data_count"`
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

func pointBindingKey(pointID, bindingHash string) string {
	return pointID + "\x00" + bindingHash
}
