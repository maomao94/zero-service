package client

import (
	"context"
	"fmt"
	"zero-service/common/iec104"
	"zero-service/common/iec104/asdutype"
	"zero-service/common/iec104/dictionary"

	"github.com/wendy512/go-iecp5/asdu"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stat"
	"github.com/zeromicro/go-zero/core/timex"
)

// DataType 信息体业务分类，映射关系维护在 asdutype 包，供采集与落库两侧共用。
type DataType = asdutype.DataType

// 数据模型分类别名，保留 ieccaller 现有调用习惯。
const (
	SinglePoint                            = asdutype.SinglePoint
	DoublePoint                            = asdutype.DoublePoint
	MeasuredValueScaled                    = asdutype.MeasuredValueScaled
	MeasuredValueNormal                    = asdutype.MeasuredValueNormal
	StepPosition                           = asdutype.StepPosition
	BitString32                            = asdutype.BitString32
	MeasuredValueFloat                     = asdutype.MeasuredValueFloat
	IntegratedTotals                       = asdutype.IntegratedTotals
	EventOfProtectionEquipment             = asdutype.EventOfProtectionEquipment
	PackedStartEventsOfProtectionEquipment = asdutype.PackedStartEventsOfProtectionEquipment
	PackedOutputCircuitInfo                = asdutype.PackedOutputCircuitInfo
	PackedSinglePointWithSCD               = asdutype.PackedSinglePointWithSCD
	SetSingleCommand                       = asdutype.SetSingleCommand
	SetDoubleCommand                       = asdutype.SetDoubleCommand
	SetStepCommand                         = asdutype.SetStepCommand
	SetSetpointNormalized                  = asdutype.SetSetpointNormalized
	SetSetpointScaled                      = asdutype.SetSetpointScaled
	SetSetpointFloat                       = asdutype.SetSetpointFloat
	SetBitstringCommand                    = asdutype.SetBitstringCommand
	EndOfInitialization                    = asdutype.EndOfInitialization
	UNKNOWN                                = asdutype.UNKNOWN
)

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

// GetDataType 按 ASDU 类型标识符返回信息体业务分类，映射关系维护在 asdutype 包。
func GetDataType(typeId asdu.TypeID) DataType {
	return asdutype.GetDataType(typeId)
}

func IecLogContext(ctx context.Context, packet *asdu.ASDU, traceOpts iec104.FrameTraceOptions) context.Context {
	ctx = context.WithValue(ctx, "station", traceOpts.Station)
	ctx = context.WithValue(ctx, "linkId", traceOpts.LinkID)
	typeCh := GetTypeCh(packet.Type)
	return logx.ContextWithFields(ctx,
		logx.Field("component", "iec104"),
		logx.Field("host", traceOpts.Host),
		logx.Field("port", traceOpts.Port),
		logx.Field("station", traceOpts.Station),
		logx.Field("linkId", traceOpts.LinkID),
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

// GenTypeName 返回 ASDU 类型英文名，映射关系维护在 asdutype 包。
func GenTypeName(typeId asdu.TypeID) string {
	return asdutype.GenTypeName(typeId)
}

// GenTypeNameZh 返回 ASDU 类型的中文名称，统一由业务字典维护。
func GenTypeNameZh(typeId asdu.TypeID) string {
	return dictionary.ASDUTypeNameZh(int(typeId))
}

// GenPointTypeNameZh 返回业务汇总分类的中文名称，统一由业务字典维护。
func GenPointTypeNameZh(dataType DataType) string {
	return dictionary.PointTypeNameZh(int(dataType))
}

// GenPointTypeName 返回业务汇总分类的英文名称。
func GenPointTypeName(dataType DataType) string {
	return dictionary.PointTypeName(int(dataType))
}

// TypeCh 描述 ASDU 在 104 协议类型和业务汇总分类两个维度上的名称信息。
// 仅用于日志、查询和展示，不进入 Kafka/MQTT/gRPC 消息体。
type TypeCh struct {
	AsduTypeId int
	Asdu       string
	AsduTypeCh string
	// PointType 业务汇总分类编号（1 基，0 表示未指定），与消息体 pointType、iecscope 查询参数同一套编号。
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

// GetAllTypeCh 返回全部支持类型的中文映射，供业务系统启动时拉取并缓存。
// 支持的类型集合统一由 dictionary 包维护。
func GetAllTypeCh() []TypeCh {
	typeIDs := dictionary.AllTypeIDs()
	items := make([]TypeCh, 0, len(typeIDs))
	for _, typeId := range typeIDs {
		items = append(items, GetTypeCh(typeId))
	}
	return items
}

// GetAllPointTypeCh 返回全部业务汇总分类（pointType 维度）的中英文映射，
// 与 GetAllTypeCh 的 point_type 字段同一套编号，供前端做类型下拉与多选。
func GetAllPointTypeCh() []dictionary.PointTypeCh {
	return dictionary.AllPointTypeCh()
}

// COTCh 是 104 传送原因（Cause Of Transmission）的中英文映射。
// 类型与数据统一由 dictionary 包维护，仅用于日志、接口展示和业务缓存。
type COTCh = dictionary.COT

// GetCOTCh 返回指定传送原因的中英文映射，未定义的值回退为 Unknown。
func GetCOTCh(cause asdu.Cause) COTCh {
	return dictionary.LookupCOT(int(cause))
}

// GetAllCOTCh 返回全部支持的传送原因映射，供业务系统启动时拉取并缓存。
func GetAllCOTCh() []COTCh {
	return dictionary.AllCOT()
}

// GenCOTName 返回传送原因的英文名称。
func GenCOTName(cause asdu.Cause) string {
	return GetCOTCh(cause).Name
}

// GenCOTNameZh 返回传送原因的中文名称，用于中文 debug/info 日志。
func GenCOTNameZh(cause asdu.Cause) string {
	return GetCOTCh(cause).NameZh
}
