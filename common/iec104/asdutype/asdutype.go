// Package asdutype 定义 ASDU 类型标识与业务分类的映射。
//
// 该映射由 IEC 104 类型标识符唯一确定，与传输通道无关，是采集侧（ieccaller）
// 与落库侧（iecstash、streamevent）共用的协议元数据，避免两侧各维护一份而漂移。
package asdutype

import (
	"github.com/duke-git/lancet/v2/strutil"
	"github.com/wendy512/go-iecp5/asdu"
)

// DataType 信息体业务分类，取值与 docs/iec104/iec104-message.md 的 pointType 一致。
// 0 保留为未指定值（Go 零值），有效业务分类从 1 开始。
type DataType int

const (
	SinglePoint                            DataType = iota + 1 // 单点信息
	DoublePoint                                                // 双点信息
	MeasuredValueScaled                                        // 测量值，标度化值信息
	MeasuredValueNormal                                        // 测量值，规一化值信息
	StepPosition                                               // 步位置信息
	BitString32                                                // 比特位串信息
	MeasuredValueFloat                                         // 测量值，短浮点数信息
	IntegratedTotals                                           // 累计量信息
	EventOfProtectionEquipment                                 // 继电器保护设备事件信息
	PackedStartEventsOfProtectionEquipment                     // 继电器保护设备事件信息
	PackedOutputCircuitInfo                                    // 继电器保护设备成组输出电路信息
	PackedSinglePointWithSCD                                   // 带变位检出的成组单点信息
	SetSingleCommand                                           // 单点命令
	SetDoubleCommand                                           // 双点命令
	SetStepCommand                                             // 步调节命令
	SetSetpointNormalized                                      // 归一化设点命令
	SetSetpointScaled                                          // 标度化设点命令
	SetSetpointFloat                                           // 短浮点设点命令
	SetBitstringCommand                                        // 32 位位串命令
	EndOfInitialization                                        // 初始化结束 (M_EI_NA_1)
	UNKNOWN                                                    // 未知的
)

// GetDataType 按 ASDU 类型标识符返回信息体业务分类。
func GetDataType(typeID asdu.TypeID) DataType {
	switch typeID {
	case asdu.M_SP_NA_1, asdu.M_SP_TA_1, asdu.M_SP_TB_1:
		return SinglePoint
	case asdu.M_DP_NA_1, asdu.M_DP_TA_1, asdu.M_DP_TB_1:
		return DoublePoint
	case asdu.M_ST_NA_1, asdu.M_ST_TA_1, asdu.M_ST_TB_1:
		return StepPosition
	case asdu.M_BO_NA_1, asdu.M_BO_TA_1, asdu.M_BO_TB_1:
		return BitString32
	case asdu.M_ME_NB_1, asdu.M_ME_TB_1, asdu.M_ME_TE_1:
		return MeasuredValueScaled
	case asdu.M_ME_NA_1, asdu.M_ME_TA_1, asdu.M_ME_TD_1, asdu.M_ME_ND_1:
		return MeasuredValueNormal
	case asdu.M_ME_NC_1, asdu.M_ME_TC_1, asdu.M_ME_TF_1:
		return MeasuredValueFloat
	case asdu.M_IT_NA_1, asdu.M_IT_TA_1, asdu.M_IT_TB_1:
		return IntegratedTotals
	case asdu.M_EP_TA_1, asdu.M_EP_TD_1:
		return EventOfProtectionEquipment
	case asdu.M_EP_TB_1, asdu.M_EP_TE_1:
		return PackedStartEventsOfProtectionEquipment
	case asdu.M_EP_TC_1, asdu.M_EP_TF_1:
		return PackedOutputCircuitInfo
	case asdu.M_PS_NA_1:
		return PackedSinglePointWithSCD
	case asdu.M_EI_NA_1:
		return EndOfInitialization
	case asdu.C_SC_NA_1, asdu.C_SC_TA_1:
		return SetSingleCommand
	case asdu.C_DC_NA_1, asdu.C_DC_TA_1:
		return SetDoubleCommand
	case asdu.C_RC_NA_1, asdu.C_RC_TA_1:
		return SetStepCommand
	case asdu.C_SE_NA_1, asdu.C_SE_TA_1:
		return SetSetpointNormalized
	case asdu.C_SE_NB_1, asdu.C_SE_TB_1:
		return SetSetpointScaled
	case asdu.C_SE_NC_1, asdu.C_SE_TC_1:
		return SetSetpointFloat
	case asdu.C_BO_NA_1, asdu.C_BO_TA_1:
		return SetBitstringCommand
	default:
		return UNKNOWN
	}
}

// GenTypeName 返回 ASDU 类型英文名，例如 M_SP_NA_1。
func GenTypeName(typeID asdu.TypeID) string {
	return strutil.SubInBetween(typeID.String(), "<", ">")
}

// IsMonitoring 判断业务分类是否为监视方向（遥信/遥测/累计量等）。
// 控制方向（Set*）与未知类型不参与落库。
func IsMonitoring(dataType DataType) bool {
	return dataType >= SinglePoint && dataType <= PackedSinglePointWithSCD
}

// IsMonitoringType 判断一条报文是否属于可落库的监视方向类型：
// asduTypeId 必须是已知的监视方向类型，且 pointType 与 asduTypeId 的推导值一致。
// 这是落库闸门的唯一判断，只做一次类型映射，不涉及字符串扫描或时间解析。
func IsMonitoringType(asduTypeID, pointType int) bool {
	if asduTypeID < 0 || asduTypeID > 255 {
		return false
	}
	dataType := GetDataType(asdu.TypeID(asduTypeID))
	return IsMonitoring(dataType) && pointType == int(dataType)
}
