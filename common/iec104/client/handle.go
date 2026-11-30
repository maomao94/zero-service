package client

import (
	"context"
	"fmt"
	"zero-service/common/iec104"

	"github.com/duke-git/lancet/v2/strutil"
	"github.com/wendy512/go-iecp5/asdu"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stat"
	"github.com/zeromicro/go-zero/core/timex"
)

const (
	SinglePoint                            DataType = iota // 单点信息
	DoublePoint                                            // 双点信息
	MeasuredValueScaled                                    // 测量值，标度化值信息
	MeasuredValueNormal                                    // 测量值,规一化值信息
	StepPosition                                           // 步位置信息
	BitString32                                            // 比特位串信息
	MeasuredValueFloat                                     // 测量值,短浮点数信息
	IntegratedTotals                                       // 累计量信息
	EventOfProtectionEquipment                             // 继电器保护设备事件信息
	PackedStartEventsOfProtectionEquipment                 // 继电器保护设备事件信息
	PackedOutputCircuitInfo                                // 继电器保护设备成组输出电路信息
	PackedSinglePointWithSCD                               // 带变位检出的成组单点信息
	SetSingleCommand
	SetDoubleCommand
	SetStepCommand
	SetSetpointNormalized
	SetSetpointScaled
	SetSetpointFloat
	SetBitstringCommand
	EndOfInitialization // 初始化结束 (M_EI_NA_1)
	UNKNOWN             // 未知的
)

type DataType int

type ClientHandler struct {
	call      ASDUCall
	metrics   *stat.Metrics
	traceOpts iec104.FrameTraceOptions
}

// beginRecv 是所有接收回调的统一入口：开启接收 span、补齐日志字段、按需输出原始帧。
// 返回的 finish 负责结束 span 并记录处理耗时，调用方必须 defer 调用。
// 这些回调由 go-iecp5 的 handlerLoop 串行调用，处理同步完成后 finish 才会执行，
// 因此 span 覆盖的区间与 metrics 记录的耗时都是"接收+处理"的完整时长。
func (h *ClientHandler) beginRecv(rxAsdu *asdu.ASDU) (context.Context, func()) {
	startTime := timex.Now()
	ctx, span := iec104.StartRecvSpan(context.Background(), rxAsdu, h.traceOpts)
	ctx = IecLogContext(ctx, rxAsdu, h.traceOpts)
	logRawASDU(ctx, rxAsdu)

	return ctx, func() {
		span.End()
		h.metrics.Add(stat.Task{
			Duration: timex.Since(startTime),
		})
	}
}

// InterrogationHandler 总召唤回复
func (h *ClientHandler) InterrogationHandler(_ asdu.Connect, rxAsdu *asdu.ASDU) error {
	ctx, finish := h.beginRecv(rxAsdu)
	defer finish()

	return h.call.OnInterrogation(ctx, rxAsdu)
}

// CounterInterrogationHandler 总计数器回复
func (h *ClientHandler) CounterInterrogationHandler(_ asdu.Connect, rxAsdu *asdu.ASDU) error {
	ctx, finish := h.beginRecv(rxAsdu)
	defer finish()

	return h.call.OnCounterInterrogation(ctx, rxAsdu)
}

// ReadHandler 读定值回复
func (h *ClientHandler) ReadHandler(_ asdu.Connect, rxAsdu *asdu.ASDU) error {
	ctx, finish := h.beginRecv(rxAsdu)
	defer finish()

	return h.call.OnRead(ctx, rxAsdu)
}

// TestCommandHandler 测试下发回复
func (h *ClientHandler) TestCommandHandler(_ asdu.Connect, rxAsdu *asdu.ASDU) error {
	ctx, finish := h.beginRecv(rxAsdu)
	defer finish()

	return h.call.OnTestCommand(ctx, rxAsdu)
}

// ClockSyncHandler 时钟同步回复
func (h *ClientHandler) ClockSyncHandler(_ asdu.Connect, rxAsdu *asdu.ASDU) error {
	ctx, finish := h.beginRecv(rxAsdu)
	defer finish()

	return h.call.OnClockSync(ctx, rxAsdu)
}

// ResetProcessHandler 进程重置回复
func (h *ClientHandler) ResetProcessHandler(_ asdu.Connect, rxAsdu *asdu.ASDU) error {
	ctx, finish := h.beginRecv(rxAsdu)
	defer finish()

	return h.call.OnResetProcess(ctx, rxAsdu)
}

// DelayAcquisitionHandler 延迟获取回复
func (h *ClientHandler) DelayAcquisitionHandler(_ asdu.Connect, rxAsdu *asdu.ASDU) error {
	ctx, finish := h.beginRecv(rxAsdu)
	defer finish()

	return h.call.OnDelayAcquisition(ctx, rxAsdu)
}

// ASDUHandler ASDU上报，ASDU数据
func (h *ClientHandler) ASDUHandler(_ asdu.Connect, rxAsdu *asdu.ASDU) error {
	ctx, finish := h.beginRecv(rxAsdu)
	defer finish()

	return h.call.OnASDU(ctx, rxAsdu)
}

func GetDataType(typeId asdu.TypeID) DataType {
	switch typeId {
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

func IecLogContext(ctx context.Context, packet *asdu.ASDU, traceOpts iec104.FrameTraceOptions) context.Context {
	ctx = context.WithValue(ctx, "stationId", traceOpts.StationId)
	typeCh := GetTypeCh(packet.Type)
	return logx.ContextWithFields(ctx,
		logx.Field("component", "iec104"),
		logx.Field("host", traceOpts.Host),
		logx.Field("port", traceOpts.Port),
		logx.Field("stationId", traceOpts.StationId),
		logx.Field("asduTypeId", typeCh.AsduTypeId),
		logx.Field("asdu", typeCh.Asdu),
		logx.Field("asduTypeCh", typeCh.AsduTypeCh),
		logx.Field("pointType", typeCh.PointType),
		logx.Field("pointTypeName", typeCh.PointTypeName),
		logx.Field("pointTypeCh", typeCh.PointTypeCh),
		logx.Field("coa", uint(packet.CommonAddr)),
		logx.Field("cot", GenCOTName(packet.Coa.Cause)),
		logx.Field("cotZh", GenCOTNameZh(packet.Coa.Cause)),
		logx.Field("cotCause", int(packet.Coa.Cause)),
		logx.Field("isNegative", packet.Coa.IsNegative),
	)
}

// logRawASDU 输出原始帧字节。Debugfn 只在 Debug 级别下执行闭包，
// 避免高帧率场景下即使关闭 Debug 也白白序列化一次整帧。
func logRawASDU(ctx context.Context, packet *asdu.ASDU) {
	logx.WithContext(ctx).Debugfn(func() any {
		raw, err := packet.MarshalBinary()
		if err != nil {
			return fmt.Sprintf("marshal raw asdu failed: %v", err)
		}

		return fmt.Sprintf("ASDU Raw[% X]", raw)
	})
}

func GenTypeName(typeId asdu.TypeID) string {
	return strutil.SubInBetween(typeId.String(), "<", ">")
}

// GenTypeNameZh 返回 ASDU 类型的中文名称，用于中文 debug/info 日志。
func GenTypeNameZh(typeId asdu.TypeID) string {
	switch typeId {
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
		return "未知类型(" + GenTypeName(typeId) + ")"
	}
}

// GenPointTypeNameZh 返回业务汇总分类（PointType）的中文名称，仅用于日志/查询展示。
func GenPointTypeNameZh(dataType DataType) string {
	switch dataType {
	case SinglePoint:
		return "单点信息"
	case DoublePoint:
		return "双点信息"
	case MeasuredValueScaled:
		return "标度化测量值"
	case MeasuredValueNormal:
		return "归一化测量值"
	case StepPosition:
		return "步位置信息"
	case BitString32:
		return "32位位串"
	case MeasuredValueFloat:
		return "短浮点测量值"
	case IntegratedTotals:
		return "累计量"
	case EventOfProtectionEquipment:
		return "继电保护事件"
	case PackedStartEventsOfProtectionEquipment:
		return "继电保护成组启动事件"
	case PackedOutputCircuitInfo:
		return "继电保护成组输出电路信息"
	case PackedSinglePointWithSCD:
		return "带变位检出的成组单点信息"
	case SetSingleCommand:
		return "单点命令"
	case SetDoubleCommand:
		return "双点命令"
	case SetStepCommand:
		return "步调节命令"
	case SetSetpointNormalized:
		return "归一化设点命令"
	case SetSetpointScaled:
		return "标度化设点命令"
	case SetSetpointFloat:
		return "短浮点设点命令"
	case SetBitstringCommand:
		return "32位位串命令"
	case EndOfInitialization:
		return "初始化结束"
	default:
		return "未知类型"
	}
}

// GenPointTypeName 返回业务汇总分类（PointType）的英文枚举名。
func GenPointTypeName(dataType DataType) string {
	switch dataType {
	case SinglePoint:
		return "SinglePoint"
	case DoublePoint:
		return "DoublePoint"
	case MeasuredValueScaled:
		return "MeasuredValueScaled"
	case MeasuredValueNormal:
		return "MeasuredValueNormal"
	case StepPosition:
		return "StepPosition"
	case BitString32:
		return "BitString32"
	case MeasuredValueFloat:
		return "MeasuredValueFloat"
	case IntegratedTotals:
		return "IntegratedTotals"
	case EventOfProtectionEquipment:
		return "EventOfProtectionEquipment"
	case PackedStartEventsOfProtectionEquipment:
		return "PackedStartEventsOfProtectionEquipment"
	case PackedOutputCircuitInfo:
		return "PackedOutputCircuitInfo"
	case PackedSinglePointWithSCD:
		return "PackedSinglePointWithSCD"
	case SetSingleCommand:
		return "SetSingleCommand"
	case SetDoubleCommand:
		return "SetDoubleCommand"
	case SetStepCommand:
		return "SetStepCommand"
	case SetSetpointNormalized:
		return "SetSetpointNormalized"
	case SetSetpointScaled:
		return "SetSetpointScaled"
	case SetSetpointFloat:
		return "SetSetpointFloat"
	case SetBitstringCommand:
		return "SetBitstringCommand"
	case EndOfInitialization:
		return "EndOfInitialization"
	default:
		return "UNKNOWN"
	}
}

// TypeCh 描述 ASDU 在 104 协议类型和业务汇总分类两个维度上的名称信息。
// 仅用于日志、查询和展示，不进入 Kafka/MQTT/gRPC 消息体。
type TypeCh struct {
	AsduTypeId    int
	Asdu          string
	AsduTypeCh    string
	PointType     int
	PointTypeName string
	PointTypeCh   string
}

// GetTypeCh 返回 typeId 对应的两个维度类型信息。
func GetTypeCh(typeId asdu.TypeID) TypeCh {
	dataType := GetDataType(typeId)
	return TypeCh{
		AsduTypeId:    int(typeId),
		Asdu:          GenTypeName(typeId),
		AsduTypeCh:    GenTypeNameZh(typeId),
		PointType:     int(dataType),
		PointTypeName: GenPointTypeName(dataType),
		PointTypeCh:   GenPointTypeNameZh(dataType),
	}
}

// allTypeIDs 是当前平台支持的全部 104 类型，用于业务侧一次性拉取中文映射并缓存。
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

// GetAllTypeCh 返回全部支持类型的中文映射，供业务系统启动时拉取并缓存。
func GetAllTypeCh() []TypeCh {
	items := make([]TypeCh, 0, len(allTypeIDs))
	for _, typeId := range allTypeIDs {
		items = append(items, GetTypeCh(typeId))
	}
	return items
}

// COTCh 是 104 传送原因（Cause Of Transmission）的中英文映射。
// 仅用于日志、接口展示和业务缓存，不进入 Kafka/MQTT/gRPC 消息体。
type COTCh struct {
	Cause  int    // 传送原因编码
	Name   string // 传送原因英文名，例如 Spontaneous
	NameZh string // 传送原因中文名，例如 突发/自发
}

// allCOTs 覆盖 go-iecp5 已定义的 104 传送原因。
// 17~19、42~43 为协议保留位，48~63 为专用范围，均不对外暴露。
var allCOTs = []COTCh{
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

// unknownCOTCh 是未定义传送原因的兜底映射，保持与历史日志一致的默认输出。
var unknownCOTCh = COTCh{Name: "Unknown", NameZh: "未知传送原因(Unknown)"}

// GetCOTCh 返回指定传送原因的中英文映射，未定义的值回退为 Unknown。
func GetCOTCh(cause asdu.Cause) COTCh {
	for _, item := range allCOTs {
		if item.Cause == int(cause) {
			return item
		}
	}
	fallback := unknownCOTCh
	fallback.Cause = int(cause)
	return fallback
}

// GetAllCOTCh 返回全部支持的传送原因映射，供业务系统启动时拉取并缓存。
func GetAllCOTCh() []COTCh {
	items := make([]COTCh, len(allCOTs))
	copy(items, allCOTs)
	return items
}

// GenCOTName 返回传送原因的英文名称。
func GenCOTName(cause asdu.Cause) string {
	return GetCOTCh(cause).Name
}

// GenCOTNameZh 返回传送原因的中文名称，用于中文 debug/info 日志。
func GenCOTNameZh(cause asdu.Cause) string {
	return GetCOTCh(cause).NameZh
}
