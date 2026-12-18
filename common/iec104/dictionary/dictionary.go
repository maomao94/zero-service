// Package dictionary 提供 IEC 104 业务数据字典。
//
// 字典是固定常量，不依赖采集链路和数据库，供 ieccaller 日志、iecscope
// 数据字典接口和前端下拉/展示统一使用，避免多处维护中文名称。
package dictionary

import (
	"zero-service/common/iec104/asdutype"

	"github.com/wendy512/go-iecp5/asdu"
)

// Item 一条字典项。
type Item struct {
	// Category 所属分类编码。
	Category string
	// Code 稳定编码，例如 POINT_TYPE_SINGLE_POINT、QDS_IV。
	Code string
	// Name 英文名称。
	Name string
	// NameZh 中文名称。
	NameZh string
	// Description 中文说明。
	Description string
	// Value 数值编码；没有数值时为 0。
	// point_type 与 command_type 分类下均为业务汇总分类编号（1 基，0 表示未指定），
	// 与消息体 pointType、ListTypeCh、iecscope 查询参数是同一套编号，可直接回传。
	Value int
	// Parent 所属父级编码，例如 ASDU 类型对应的 pointType。
	Parent string
}

// Category 一组字典项。
type Category struct {
	// Code 分类编码。
	Code string
	// Name 分类中文名称。
	Name string
	// Items 分类下的字典项。
	Items []Item
}

// allTypeIDs 平台支持的 104 类型集合。
var allTypeIDs = []asdu.TypeID{
	asdu.M_SP_NA_1, asdu.M_SP_TA_1, asdu.M_SP_TB_1,
	asdu.M_DP_NA_1, asdu.M_DP_TA_1, asdu.M_DP_TB_1,
	asdu.M_ST_NA_1, asdu.M_ST_TA_1, asdu.M_ST_TB_1,
	asdu.M_BO_NA_1, asdu.M_BO_TA_1, asdu.M_BO_TB_1,
	asdu.M_ME_NA_1, asdu.M_ME_TA_1, asdu.M_ME_TD_1, asdu.M_ME_ND_1,
	asdu.M_ME_NB_1, asdu.M_ME_TB_1, asdu.M_ME_TE_1,
	asdu.M_ME_NC_1, asdu.M_ME_TC_1, asdu.M_ME_TF_1,
	asdu.M_IT_NA_1, asdu.M_IT_TA_1, asdu.M_IT_TB_1,
	asdu.M_EP_TA_1, asdu.M_EP_TD_1,
	asdu.M_EP_TB_1, asdu.M_EP_TE_1,
	asdu.M_EP_TC_1, asdu.M_EP_TF_1,
	asdu.M_PS_NA_1,
	asdu.M_EI_NA_1,
	asdu.C_SC_NA_1, asdu.C_SC_TA_1,
	asdu.C_DC_NA_1, asdu.C_DC_TA_1,
	asdu.C_RC_NA_1, asdu.C_RC_TA_1,
	asdu.C_SE_NA_1, asdu.C_SE_TA_1,
	asdu.C_SE_NB_1, asdu.C_SE_TB_1,
	asdu.C_SE_NC_1, asdu.C_SE_TC_1,
	asdu.C_BO_NA_1, asdu.C_BO_TA_1,
	asdu.C_IC_NA_1, asdu.C_CI_NA_1, asdu.C_RD_NA_1,
	asdu.C_CS_NA_1, asdu.C_TS_NA_1, asdu.C_RP_NA_1,
	asdu.C_CD_NA_1, asdu.C_TS_TA_1,
}

// pointTypeNames 业务分类中英文名称。
var pointTypeNames = map[int][2]string{
	1:  {"SinglePoint", "单点遥信"},
	2:  {"DoublePoint", "双点遥信"},
	3:  {"MeasuredValueScaled", "标度化遥测值"},
	4:  {"MeasuredValueNormal", "归一化遥测值"},
	5:  {"StepPosition", "步位置信息"},
	6:  {"BitString32", "32 位比特串"},
	7:  {"MeasuredValueFloat", "短浮点遥测值"},
	8:  {"IntegratedTotals", "累计量"},
	9:  {"EventOfProtectionEquipment", "继电保护事件"},
	10: {"PackedStartEventsOfProtectionEquipment", "继电保护成组启动事件"},
	11: {"PackedOutputCircuitInfo", "继电保护成组输出电路信息"},
	12: {"PackedSinglePointWithSCD", "带变位检出的成组单点信息"},
	13: {"SetSingleCommand", "单点命令"},
	14: {"SetDoubleCommand", "双点命令"},
	15: {"SetStepCommand", "步调节命令"},
	16: {"SetSetpointNormalized", "归一化设点命令"},
	17: {"SetSetpointScaled", "标度化设点命令"},
	18: {"SetSetpointFloat", "短浮点设点命令"},
	19: {"SetBitstringCommand", "32 位位串命令"},
	20: {"EndOfInitialization", "初始化结束"},
	21: {"UNKNOWN", "未知类型"},
}

// pointTypeCodes 业务分类稳定编码。
var pointTypeCodes = map[int]string{
	1: "POINT_TYPE_SINGLE_POINT", 2: "POINT_TYPE_DOUBLE_POINT",
	3: "POINT_TYPE_MEASURED_SCALED", 4: "POINT_TYPE_MEASURED_NORMAL",
	5: "POINT_TYPE_STEP_POSITION", 6: "POINT_TYPE_BIT_STRING32",
	7: "POINT_TYPE_MEASURED_FLOAT", 8: "POINT_TYPE_COUNTER",
	9: "POINT_TYPE_PROTECTION_EVENT", 10: "POINT_TYPE_PACKED_START_EVENT",
	11: "POINT_TYPE_PACKED_OUTPUT_CIRCUIT", 12: "POINT_TYPE_PACKED_SINGLE_POINT",
	13: "COMMAND_TYPE_SINGLE", 14: "COMMAND_TYPE_DOUBLE",
	15: "COMMAND_TYPE_STEP", 16: "COMMAND_TYPE_SETPOINT_NORMAL",
	17: "COMMAND_TYPE_SETPOINT_SCALED", 18: "COMMAND_TYPE_SETPOINT_FLOAT",
	19: "COMMAND_TYPE_BITSTRING", 20: "SYSTEM_TYPE_END_OF_INITIALIZATION",
	21: "POINT_TYPE_UNKNOWN",
}

// PointTypeNameZh 返回业务分类中文名称。
func PointTypeNameZh(pointType int) string {
	if pointType == 0 {
		return "未指定"
	}
	if names, ok := pointTypeNames[pointType]; ok {
		return names[1]
	}
	return "未知类型"
}

// PointTypeName 返回业务分类英文名称。
func PointTypeName(pointType int) string {
	if pointType == 0 {
		return "Unspecified"
	}
	if names, ok := pointTypeNames[pointType]; ok {
		return names[0]
	}
	return "Unknown"
}

// ASDUTypeNameZh 返回 ASDU 类型中文名称。
func ASDUTypeNameZh(typeID int) string {
	switch asdu.TypeID(typeID) {
	case asdu.M_SP_NA_1:
		return "单点信息"
	case asdu.M_SP_TA_1:
		return "带时标单点信息"
	case asdu.M_SP_TB_1:
		return "带CP56时标单点信息"
	case asdu.M_DP_NA_1:
		return "双点信息"
	case asdu.M_DP_TA_1:
		return "带时标双点信息"
	case asdu.M_DP_TB_1:
		return "带CP56时标双点信息"
	case asdu.M_ST_NA_1:
		return "步位置信息"
	case asdu.M_ST_TA_1:
		return "带时标步位置信息"
	case asdu.M_ST_TB_1:
		return "带CP56时标步位置信息"
	case asdu.M_BO_NA_1:
		return "32位位串"
	case asdu.M_BO_TA_1:
		return "带时标32位位串"
	case asdu.M_BO_TB_1:
		return "带CP56时标32位位串"
	case asdu.M_ME_NA_1:
		return "归一化测量值"
	case asdu.M_ME_TA_1:
		return "带时标归一化测量值"
	case asdu.M_ME_TD_1:
		return "带CP56时标归一化测量值"
	case asdu.M_ME_ND_1:
		return "归一化测量值（无品质）"
	case asdu.M_ME_NB_1:
		return "标度化测量值"
	case asdu.M_ME_TB_1:
		return "带时标标度化测量值"
	case asdu.M_ME_TE_1:
		return "带CP56时标标度化测量值"
	case asdu.M_ME_NC_1:
		return "短浮点测量值"
	case asdu.M_ME_TC_1:
		return "带时标短浮点测量值"
	case asdu.M_ME_TF_1:
		return "带CP56时标短浮点测量值"
	case asdu.M_IT_NA_1:
		return "累计量"
	case asdu.M_IT_TA_1:
		return "带时标累计量"
	case asdu.M_IT_TB_1:
		return "带CP56时标累计量"
	case asdu.M_EP_TA_1:
		return "继电保护事件"
	case asdu.M_EP_TD_1:
		return "带CP56时标继电保护事件"
	case asdu.M_EP_TB_1:
		return "继电保护启动事件"
	case asdu.M_EP_TE_1:
		return "带CP56时标继电保护启动事件"
	case asdu.M_EP_TC_1:
		return "继电保护输出电路信息"
	case asdu.M_EP_TF_1:
		return "带CP56时标继电保护输出电路信息"
	case asdu.M_PS_NA_1:
		return "带变位检出的成组单点信息"
	case asdu.M_EI_NA_1:
		return "初始化结束"
	case asdu.C_SC_NA_1:
		return "单点命令"
	case asdu.C_SC_TA_1:
		return "带时标单点命令"
	case asdu.C_DC_NA_1:
		return "双点命令"
	case asdu.C_DC_TA_1:
		return "带时标双点命令"
	case asdu.C_RC_NA_1:
		return "步调节命令"
	case asdu.C_RC_TA_1:
		return "带时标步调节命令"
	case asdu.C_SE_NA_1:
		return "归一化设点命令"
	case asdu.C_SE_TA_1:
		return "带时标归一化设点命令"
	case asdu.C_SE_NB_1:
		return "标度化设点命令"
	case asdu.C_SE_TB_1:
		return "带时标标度化设点命令"
	case asdu.C_SE_NC_1:
		return "短浮点设点命令"
	case asdu.C_SE_TC_1:
		return "带时标短浮点设点命令"
	case asdu.C_BO_NA_1:
		return "32位位串命令"
	case asdu.C_BO_TA_1:
		return "带时标32位位串命令"
	case asdu.C_IC_NA_1:
		return "总召唤"
	case asdu.C_CI_NA_1:
		return "累计量召唤"
	case asdu.C_RD_NA_1:
		return "读命令"
	case asdu.C_CS_NA_1:
		return "时钟同步"
	case asdu.C_TS_NA_1:
		return "测试命令"
	case asdu.C_RP_NA_1:
		return "复位进程"
	case asdu.C_CD_NA_1:
		return "延迟获取"
	case asdu.C_TS_TA_1:
		return "带CP56时标测试命令"
	default:
		return "未知类型(" + asdutype.GenTypeName(asdu.TypeID(typeID)) + ")"
	}
}

// PointTypeCh 业务汇总分类（pointType 维度）的名称与方向信息，
// 供 ieccaller ListPointTypeCh 暴露，前端用它做类型下拉与多选。
type PointTypeCh struct {
	// PointType 业务汇总分类编号（1 基，0 表示未指定），与消息体 pointType、iecscope 查询参数同一套编号。
	PointType int
	// Name 英文名称，例如 SinglePoint。
	Name string
	// NameZh 中文名称，例如 单点信息。
	NameZh string
	// Monitoring 是否监视方向：可落库、可经 iecscope 查询；命令、系统与未知兜底类型为 false。
	// 未知类型(21)的数据落 iec_unknown 兜底表可查，但不建议作为前端主动下拉的选项。
	Monitoring bool
	// AsduTypeCount 该分类覆盖的 ASDU 类型数，例如单点覆盖 3 种时标变体。
	AsduTypeCount int
}

// AllPointTypeCh 返回全部业务汇总分类（1~12 监视、13~19 命令、20 初始化结束、21 未知），
// 按 pointType 升序；与 ListTypeCh 里的 point_type 是同一套编号。
func AllPointTypeCh() []PointTypeCh {
	counts := make(map[int]int)
	for _, typeID := range allTypeIDs {
		counts[int(asdutype.GetDataType(typeID))]++
	}
	items := make([]PointTypeCh, 0, len(pointTypeNames))
	for pointType := 1; pointType <= int(asdutype.UNKNOWN); pointType++ {
		names, ok := pointTypeNames[pointType]
		if !ok {
			continue
		}
		items = append(items, PointTypeCh{
			PointType:     pointType,
			Name:          names[0],
			NameZh:        names[1],
			Monitoring:    asdutype.IsMonitoring(asdutype.DataType(pointType)),
			AsduTypeCount: counts[pointType],
		})
	}
	return items
}

// COT 一条 104 传送原因（Cause Of Transmission）的中英文映射。
// 仅用于日志、接口展示和业务缓存，不进入 Kafka/MQTT/gRPC 消息体。
type COT struct {
	// Cause 传送原因编码。
	Cause int
	// Name 英文名称，例如 Spontaneous。
	Name string
	// NameZh 中文名称，例如 突发/自发。
	NameZh string
}

// AllCOT 返回全部已定义传送原因，按协议编码顺序排列。
// 返回的是副本，调用方可安全修改。
func AllCOT() []COT {
	items := make([]COT, len(allCOTs))
	copy(items, allCOTs)
	return items
}

// LookupCOT 返回指定传送原因；未定义的值回退为 Unknown，
// 保持与历史日志一致的默认输出。
func LookupCOT(cause int) COT {
	for _, item := range allCOTs {
		if item.Cause == cause {
			return item
		}
	}
	return COT{Cause: cause, Name: "Unknown", NameZh: "未知传送原因(Unknown)"}
}

// allCOTs 覆盖 go-iecp5 已定义的 104 传送原因。
// 17~19、42~43 为协议保留位，48~63 为专用范围，均不对外暴露。
var allCOTs = []COT{
	{Cause: int(asdu.Unused), Name: "Unused", NameZh: "未使用"},
	{Cause: int(asdu.Periodic), Name: "Periodic", NameZh: "周期/循环"},
	{Cause: int(asdu.Background), Name: "Background", NameZh: "背景扫描"},
	{Cause: int(asdu.Spontaneous), Name: "Spontaneous", NameZh: "突发/自发"},
	{Cause: int(asdu.Initialized), Name: "Initialized", NameZh: "初始化"},
	{Cause: int(asdu.Request), Name: "Request", NameZh: "请求"},
	{Cause: int(asdu.Activation), Name: "Activation", NameZh: "激活"},
	{Cause: int(asdu.ActivationCon), Name: "ActivationCon", NameZh: "激活确认"},
	{Cause: int(asdu.Deactivation), Name: "Deactivation", NameZh: "停止激活"},
	{Cause: int(asdu.DeactivationCon), Name: "DeactivationCon", NameZh: "停止激活确认"},
	{Cause: int(asdu.ActivationTerm), Name: "ActivationTerm", NameZh: "激活终止"},
	{Cause: int(asdu.ReturnInfoRemote), Name: "ReturnInfoRemote", NameZh: "远程命令引起的返送信息"},
	{Cause: int(asdu.ReturnInfoLocal), Name: "ReturnInfoLocal", NameZh: "本地命令引起的返送信息"},
	{Cause: int(asdu.FileTransfer), Name: "FileTransfer", NameZh: "文件传输"},
	{Cause: int(asdu.Authentication), Name: "Authentication", NameZh: "认证"},
	{Cause: int(asdu.SessionKey), Name: "SessionKey", NameZh: "认证会话密钥维护"},
	{Cause: int(asdu.UserRoleAndUpdateKey), Name: "UserRoleAndUpdateKey", NameZh: "用户角色与更新密钥维护"},
	{Cause: int(asdu.InterrogatedByStation), Name: "InterrogatedByStation", NameZh: "响应站召唤"},
	{Cause: int(asdu.InterrogatedByGroup1), Name: "InterrogatedByGroup1", NameZh: "响应第1组召唤"},
	{Cause: int(asdu.InterrogatedByGroup2), Name: "InterrogatedByGroup2", NameZh: "响应第2组召唤"},
	{Cause: int(asdu.InterrogatedByGroup3), Name: "InterrogatedByGroup3", NameZh: "响应第3组召唤"},
	{Cause: int(asdu.InterrogatedByGroup4), Name: "InterrogatedByGroup4", NameZh: "响应第4组召唤"},
	{Cause: int(asdu.InterrogatedByGroup5), Name: "InterrogatedByGroup5", NameZh: "响应第5组召唤"},
	{Cause: int(asdu.InterrogatedByGroup6), Name: "InterrogatedByGroup6", NameZh: "响应第6组召唤"},
	{Cause: int(asdu.InterrogatedByGroup7), Name: "InterrogatedByGroup7", NameZh: "响应第7组召唤"},
	{Cause: int(asdu.InterrogatedByGroup8), Name: "InterrogatedByGroup8", NameZh: "响应第8组召唤"},
	{Cause: int(asdu.InterrogatedByGroup9), Name: "InterrogatedByGroup9", NameZh: "响应第9组召唤"},
	{Cause: int(asdu.InterrogatedByGroup10), Name: "InterrogatedByGroup10", NameZh: "响应第10组召唤"},
	{Cause: int(asdu.InterrogatedByGroup11), Name: "InterrogatedByGroup11", NameZh: "响应第11组召唤"},
	{Cause: int(asdu.InterrogatedByGroup12), Name: "InterrogatedByGroup12", NameZh: "响应第12组召唤"},
	{Cause: int(asdu.InterrogatedByGroup13), Name: "InterrogatedByGroup13", NameZh: "响应第13组召唤"},
	{Cause: int(asdu.InterrogatedByGroup14), Name: "InterrogatedByGroup14", NameZh: "响应第14组召唤"},
	{Cause: int(asdu.InterrogatedByGroup15), Name: "InterrogatedByGroup15", NameZh: "响应第15组召唤"},
	{Cause: int(asdu.InterrogatedByGroup16), Name: "InterrogatedByGroup16", NameZh: "响应第16组召唤"},
	{Cause: int(asdu.RequestByGeneralCounter), Name: "RequestByGeneralCounter", NameZh: "响应总计数器召唤"},
	{Cause: int(asdu.RequestByGroup1Counter), Name: "RequestByGroup1Counter", NameZh: "响应第1组计数器召唤"},
	{Cause: int(asdu.RequestByGroup2Counter), Name: "RequestByGroup2Counter", NameZh: "响应第2组计数器召唤"},
	{Cause: int(asdu.RequestByGroup3Counter), Name: "RequestByGroup3Counter", NameZh: "响应第3组计数器召唤"},
	{Cause: int(asdu.RequestByGroup4Counter), Name: "RequestByGroup4Counter", NameZh: "响应第4组计数器召唤"},
	{Cause: int(asdu.UnknownTypeID), Name: "UnknownTypeID", NameZh: "未知类型标识"},
	{Cause: int(asdu.UnknownCOT), Name: "UnknownCOT", NameZh: "未知传送原因"},
	{Cause: int(asdu.UnknownCA), Name: "UnknownCA", NameZh: "未知公共地址"},
	{Cause: int(asdu.UnknownIOA), Name: "UnknownIOA", NameZh: "未知信息对象地址"},
}

// Categories 返回完整业务数据字典。
func Categories() []Category {
	return []Category{
		pointTypeCategory(),
		commandTypeCategory(),
		asduTypeCategory(),
		cotCategory(),
		qdsCategory(),
		qdpCategory(),
		singlePointStateCategory(),
		doublePointStateCategory(),
		stepPositionCategory(),
		ociCategory(),
		scdCategory(),
	}
}

// cotCategory 104 传送原因（COT）字典。
// value 为协议传送原因编码，code 沿用英文名称，与 ListCotCh 返回同一份数据。
func cotCategory() Category {
	items := make([]Item, 0, len(allCOTs))
	for _, cot := range allCOTs {
		items = append(items, Item{
			Category:    "cot",
			Code:        cot.Name,
			Name:        cot.Name,
			NameZh:      cot.NameZh,
			Description: cot.NameZh,
			Value:       cot.Cause,
		})
	}
	return Category{Code: "cot", Name: "传送原因", Items: items}
}

// AllTypeIDs 返回平台支持的 104 类型集合，返回副本，调用方可安全修改。
func AllTypeIDs() []asdu.TypeID {
	ids := make([]asdu.TypeID, len(allTypeIDs))
	copy(ids, allTypeIDs)
	return ids
}

// pointTypeCategory 监视方向业务分类。
// value 即业务汇总分类编号（1 基，0 表示未指定），与消息体 pointType、ListTypeCh、
// iecscope 查询参数同一套编号，前端拿到即可直接回传。
func pointTypeCategory() Category {
	items := make([]Item, 0, 13)
	for _, pointType := range []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 21} {
		items = append(items, pointTypeItem("point_type", pointType, pointType))
	}
	return Category{Code: "point_type", Name: "点位类型", Items: items}
}

// commandTypeCategory 控制方向命令类型。
// value 为业务汇总分类编号（1 基，0 表示未指定），仅用于展示；命令类型不落库、不可查询。
func commandTypeCategory() Category {
	items := make([]Item, 0, 7)
	for pointType := 13; pointType <= 19; pointType++ {
		items = append(items, pointTypeItem("command_type", pointType, pointType))
	}
	return Category{Code: "command_type", Name: "命令类型", Items: items}
}

// pointTypeItem 构造业务分类字典项，category 与 value 由分类语义决定。
func pointTypeItem(category string, pointType, value int) Item {
	names, ok := pointTypeNames[pointType]
	if !ok {
		names = [2]string{"Unknown", "未知类型"}
	}
	return Item{
		Category:    category,
		Code:        pointTypeCodes[pointType],
		Name:        names[0],
		NameZh:      names[1],
		Description: names[1],
		Value:       value,
		Parent:      pointTypeParent(pointType),
	}
}

// pointTypeParent 返回分类方向。
func pointTypeParent(pointType int) string {
	switch {
	case pointType >= 1 && pointType <= 12:
		return "monitoring"
	case pointType >= 13 && pointType <= 19:
		return "control"
	default:
		return "system"
	}
}

// asduTypeCategory ASDU 类型字典。
func asduTypeCategory() Category {
	items := make([]Item, 0, len(allTypeIDs))
	for _, typeID := range allTypeIDs {
		pointType := int(asdutype.GetDataType(typeID))
		items = append(items, Item{
			Category:    "asdu_type",
			Code:        asdutype.GenTypeName(typeID),
			Name:        asdutype.GenTypeName(typeID),
			NameZh:      ASDUTypeNameZh(int(typeID)),
			Description: ASDUTypeNameZh(int(typeID)),
			Value:       int(typeID),
			Parent:      pointTypeCodes[pointType],
		})
	}
	return Category{Code: "asdu_type", Name: "ASDU 类型", Items: items}
}

// qdsCategory 品质描述字 QDS。
func qdsCategory() Category {
	return Category{Code: "quality_qds", Name: "品质描述字 QDS", Items: []Item{
		{Category: "quality_qds", Code: "QDS_GOOD", Name: "Good", NameZh: "品质正常", Description: "无任何品质异常", Value: 0},
		{Category: "quality_qds", Code: "QDS_OV", Name: "Overflow", NameZh: "溢出", Description: "值超出预定义范围", Value: int(asdu.QDSOverflow)},
		{Category: "quality_qds", Code: "QDS_BL", Name: "Blocked", NameZh: "闭锁", Description: "值被闭锁，保持闭锁前状态", Value: int(asdu.QDSBlocked)},
		{Category: "quality_qds", Code: "QDS_SB", Name: "Substituted", NameZh: "取代", Description: "值由人工置入而非自动采集", Value: int(asdu.QDSSubstituted)},
		{Category: "quality_qds", Code: "QDS_NT", Name: "NotTopical", NameZh: "非当前值", Description: "最近一次更新未成功", Value: int(asdu.QDSNotTopical)},
		{Category: "quality_qds", Code: "QDS_IV", Name: "Invalid", NameZh: "无效", Description: "值采集错误", Value: int(asdu.QDSInvalid)},
	}}
}

// qdpCategory 保护事件品质描述字 QDP。
func qdpCategory() Category {
	return Category{Code: "quality_qdp", Name: "保护事件品质 QDP", Items: []Item{
		{Category: "quality_qdp", Code: "QDP_GOOD", Name: "Good", NameZh: "品质正常", Description: "无任何品质异常", Value: 0},
		{Category: "quality_qdp", Code: "QDP_EI", Name: "ElapsedTimeInvalid", NameZh: "动作时间无效", Description: "事件经过时间不可用", Value: int(asdu.QDPElapsedTimeInvalid)},
		{Category: "quality_qdp", Code: "QDP_BL", Name: "Blocked", NameZh: "闭锁", Description: "值被闭锁，保持闭锁前状态", Value: int(asdu.QDPBlocked)},
		{Category: "quality_qdp", Code: "QDP_SB", Name: "Substituted", NameZh: "取代", Description: "值由人工置入而非自动采集", Value: int(asdu.QDPSubstituted)},
		{Category: "quality_qdp", Code: "QDP_NT", Name: "NotTopical", NameZh: "非当前值", Description: "最近一次更新未成功", Value: int(asdu.QDPNotTopical)},
		{Category: "quality_qdp", Code: "QDP_IV", Name: "Invalid", NameZh: "无效", Description: "值采集错误", Value: int(asdu.QDPInvalid)},
	}}
}

// singlePointStateCategory 单点状态。
func singlePointStateCategory() Category {
	return Category{Code: "single_point_state", Name: "单点状态", Items: []Item{
		{Category: "single_point_state", Code: "SINGLE_OFF", Name: "Off", NameZh: "分/未动作", Description: "开关分闸或设备未动作", Value: 0},
		{Category: "single_point_state", Code: "SINGLE_ON", Name: "On", NameZh: "合/动作", Description: "开关合闸或设备动作", Value: 1},
	}}
}

// doublePointStateCategory 双点状态。
func doublePointStateCategory() Category {
	return Category{Code: "double_point_state", Name: "双点状态", Items: []Item{
		{Category: "double_point_state", Code: "DOUBLE_INDETERMINATE", Name: "Indeterminate", NameZh: "不确定/中间", Description: "状态不确定或处于中间状态", Value: 0},
		{Category: "double_point_state", Code: "DOUBLE_OFF", Name: "Off", NameZh: "开", Description: "开关分闸", Value: 1},
		{Category: "double_point_state", Code: "DOUBLE_ON", Name: "On", NameZh: "合", Description: "开关合闸", Value: 2},
		{Category: "double_point_state", Code: "DOUBLE_INDETERMINATE2", Name: "Indeterminate", NameZh: "不确定", Description: "状态不确定", Value: 3},
	}}
}

// stepPositionCategory 步位置范围。
func stepPositionCategory() Category {
	return Category{Code: "step_position", Name: "步位置", Items: []Item{
		{Category: "step_position", Code: "STEP_MIN", Name: "Min", NameZh: "最小步位置", Description: "-64", Value: -64},
		{Category: "step_position", Code: "STEP_MAX", Name: "Max", NameZh: "最大步位置", Description: "63", Value: 63},
	}}
}

// ociCategory 成组输出电路位。
func ociCategory() Category {
	return Category{Code: "oci_bit", Name: "成组输出电路 OCI", Items: []Item{
		{Category: "oci_bit", Code: "OCI_GC", Name: "GC", NameZh: "总命令输出", Description: "总命令输出至输出电路", Value: 1},
		{Category: "oci_bit", Code: "OCI_CL1", Name: "CL1", NameZh: "A 相输出", Description: "命令输出至 A 相输出电路", Value: 2},
		{Category: "oci_bit", Code: "OCI_CL2", Name: "CL2", NameZh: "B 相输出", Description: "命令输出至 B 相输出电路", Value: 4},
		{Category: "oci_bit", Code: "OCI_CL3", Name: "CL3", NameZh: "C 相输出", Description: "命令输出至 C 相输出电路", Value: 8},
	}}
}

// scdCategory 带变位检出的成组单点位。
func scdCategory() Category {
	return Category{Code: "scd", Name: "SCD 变位检出", Items: []Item{
		{Category: "scd", Code: "SCD_STN", Name: "STN", NameZh: "当前状态", Description: "低 16 位，当前状态位", Value: 0},
		{Category: "scd", Code: "SCD_CDN", Name: "CDN", NameZh: "变位检出", Description: "高 16 位，上次报告后是否检出状态变化", Value: 1},
	}}
}
