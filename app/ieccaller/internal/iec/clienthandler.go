package iec

import (
	"context"
	"fmt"
	"maps"
	"time"
	"zero-service/app/ieccaller/internal/svc"
	"zero-service/common/copierx"
	"zero-service/common/iec104/client"
	"zero-service/common/iec104/types"
	"zero-service/common/iec104/util"
	"zero-service/common/tool"

	"github.com/jinzhu/copier"
	"github.com/wendy512/go-iecp5/asdu"
	"github.com/zeromicro/go-zero/core/logx"
)

// asduTaskTimeout 单条 ASDU 处理的整体超时，仅作为兜底防止异常任务永久卡住接收回调。
// 正常路径上各通道已有自己的短超时（Kafka 10s、MQTT 2s×topic 数），只有 DB 查询等环节
// 可能长时间挂住，因此这里取宽松值，宁可晚释放也不误杀仍在推进的推送。
const asduTaskTimeout = 5 * time.Minute

type ClientCall struct {
	svcCtx *svc.ServiceContext
	cfg    client.ClientConfig
}

var _ client.ASDUCall = (*ClientCall)(nil)

func NewClientCall(svcCtx *svc.ServiceContext, cfg client.ClientConfig) *ClientCall {
	logx.WithContext(context.Background()).WithFields(
		logx.Field("component", "iec104"),
		logx.Field("host", cfg.Host),
		logx.Field("port", cfg.Port),
		logx.Field("station", cfg.Station),
		logx.Field("linkId", cfg.LinkID),
	).Infof("client handler created | IEC104 从站处理器已创建")

	return &ClientCall{
		svcCtx: svcCtx,
		cfg:    cfg,
	}
}

// OnInterrogation 总召唤回复
func (c *ClientCall) OnInterrogation(ctx context.Context, packet *asdu.ASDU) error {
	addr, value := packet.GetInterrogationCmd()
	logx.WithContext(ctx).Debugf("interrogation reply received | 总召唤回复, addr: %d, value: %d", addr, value)
	return nil
}

// OnCounterInterrogation 总计数器回复
func (c *ClientCall) OnCounterInterrogation(ctx context.Context, packet *asdu.ASDU) error {
	addr, value := packet.GetCounterInterrogationCmd()
	logx.WithContext(ctx).Debugf("counter interrogation reply received | 累计量召唤回复, addr: %d, request: 0x%02X, freeze: 0x%02X",
		addr, value.Request, value.Freeze)
	return nil
}

// OnRead 读定值回复
func (c *ClientCall) OnRead(ctx context.Context, packet *asdu.ASDU) error {
	return c.OnASDU(ctx, packet)
}

// OnTestCommand 测试下发回复
func (c *ClientCall) OnTestCommand(ctx context.Context, packet *asdu.ASDU) error {
	addr, value := packet.GetTestCommand()
	logx.WithContext(ctx).Debugf("test command reply received | 测试命令回复, addr: %d, value: %t", addr, value)
	return nil
}

// OnClockSync 时钟同步回复
func (c *ClientCall) OnClockSync(ctx context.Context, packet *asdu.ASDU) error {
	addr, value := packet.GetClockSynchronizationCmd()
	logx.WithContext(ctx).Debugf("clock sync reply received | 时钟同步回复, addr: %d, timeMs: %d", addr, value.UnixMilli())
	return nil
}

// OnResetProcess 进程重置回复
func (c *ClientCall) OnResetProcess(ctx context.Context, packet *asdu.ASDU) error {
	addr, value := packet.GetResetProcessCmd()
	logx.WithContext(ctx).Debugf("reset process reply received | 复位进程回复, addr: %d, value: 0x%02X", addr, value)
	return nil
}

// OnDelayAcquisition 延迟获取回复
func (c *ClientCall) OnDelayAcquisition(ctx context.Context, packet *asdu.ASDU) error {
	addr, value := packet.GetDelayAcquireCommand()
	logx.WithContext(ctx).Debugf("delay acquisition reply received | 延迟获取回复, addr: %d, value: %d", addr, value)
	return nil
}

// OnASDU 数据正体
// 处理在接收回调内同步完成，不额外起并发：go-iecp5 的 handlerLoop 本身是单协程串行，
// 这样同一从站的 ASDU 严格按到达顺序入队，配合下游按 key 分区才能保证同点位有序。
func (c *ClientCall) OnASDU(ctx context.Context, packet *asdu.ASDU) error {
	ctx, cancel := c.newTaskContext(ctx)
	defer cancel()
	typeCh := client.GetTypeCh(packet.Type)
	logx.WithContext(ctx).Debugf("received asdu | 收到 ASDU, asdu: %s(%d/%s), pointType: %s(%d/%s), cot: %d(%s/%s), coa: %d",
		typeCh.AsduTypeCh, typeCh.AsduTypeId, typeCh.Asdu,
		typeCh.PointTypeCh, typeCh.PointType, typeCh.PointTypeName,
		int(packet.Coa.Cause), client.GenCOTName(packet.Coa.Cause), client.GenCOTNameZh(packet.Coa.Cause), packet.CommonAddr)
	c.handleASDU(ctx, packet)
	return nil
}

// newTaskContext 在接收上下文上叠加单条 ASDU 的处理超时。
func (c *ClientCall) newTaskContext(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, asduTaskTimeout)
}

// handleASDU 按 ASDU 类型分发到具体处理函数。
func (c *ClientCall) handleASDU(ctx context.Context, packet *asdu.ASDU) {
	if packet.Type == asdu.C_RD_NA_1 {
		c.onReadResponse(ctx, packet)
		return
	}
	dataType := client.GetDataType(packet.Type)
	// 读取设备数据
	switch dataType {
	case client.SinglePoint:
		c.onSinglePoint(ctx, packet)
	case client.DoublePoint:
		c.onDoublePoint(ctx, packet)
	case client.MeasuredValueScaled:
		c.onMeasuredValueScaled(ctx, packet)
	case client.MeasuredValueNormal:
		c.onMeasuredValueNormal(ctx, packet)
	case client.StepPosition:
		c.onStepPosition(ctx, packet)
	case client.BitString32:
		c.onBitString32(ctx, packet)
	case client.MeasuredValueFloat:
		c.onMeasuredValueFloat(ctx, packet)
	case client.IntegratedTotals:
		c.onIntegratedTotals(ctx, packet)
	case client.EventOfProtectionEquipment:
		c.onEventOfProtectionEquipment(ctx, packet)
	case client.PackedStartEventsOfProtectionEquipment:
		c.onPackedStartEventsOfProtectionEquipment(ctx, packet)
	case client.PackedOutputCircuitInfo:
		c.onPackedOutputCircuitInfo(ctx, packet)
	case client.PackedSinglePointWithSCD:
		c.onPackedSinglePointWithSCD(ctx, packet)
	case client.EndOfInitialization:
		c.onEndOfInitialization(ctx, packet)
	case client.SetSingleCommand, client.SetDoubleCommand, client.SetStepCommand,
		client.SetSetpointNormalized, client.SetSetpointScaled,
		client.SetSetpointFloat, client.SetBitstringCommand:
		c.onCommandAck(ctx, packet)
	default:
		c.onUnknownASDU(ctx)
	}
}

func (c *ClientCall) pushASDU(ctx context.Context, data *types.MsgBody, ioa uint) error {
	if err := c.svcCtx.PushASDU(ctx, data, ioa); err != nil {
		pushCtx := logx.ContextWithFields(ctx,
			logx.Field("msgId", data.MsgId),
			logx.Field("asduTypeId", data.AsduTypeId),
			logx.Field("pointType", data.PointType),
			logx.Field("coa", data.Coa),
			logx.Field("cot", data.Cot),
			logx.Field("ioa", ioa),
		)
		logx.WithContext(pushCtx).Errorf("push asdu failed | ASDU 推送失败, error: %v", err)
		return err
	}
	return nil
}

func (c *ClientCall) newMsgBody(ctx context.Context, packet *asdu.ASDU, msgId string, coa asdu.CommonAddr, body types.IoaGetter) *types.MsgBody {
	return &types.MsgBody{
		MsgId:      msgId,
		Station:    c.cfg.Station,
		LinkKey:    c.cfg.LinkKey,
		LinkId:     c.cfg.LinkID,
		Host:       c.cfg.Host,
		Port:       c.cfg.Port,
		PointId:    util.PointID(c.cfg.LinkID, uint32(coa), int64(body.GetIoa())),
		Asdu:       client.GenTypeName(packet.Type),
		AsduTypeId: int(packet.Type),
		PointType:  int(client.GetDataType(packet.Type)),
		Coa:        uint(coa),
		Cot:        int(packet.Coa.Cause),
		Body:       body,
		MetaData:   copyMetaData(c.cfg.MetaData),
	}
}

func copyMetaData(meta map[string]any) map[string]any {
	copyMap := make(map[string]any, len(meta)+1)
	maps.Copy(copyMap, meta)
	return copyMap
}

func (c *ClientCall) onSinglePoint(ctx context.Context, packet *asdu.ASDU) {
	coa := packet.CommonAddr
	asduDataList := packet.GetSinglePoint()
	logx.WithContext(ctx).Debugf("single point batch | 单点信息, size: %d", len(asduDataList))
	// [M_SP_NA_1], [M_SP_TA_1] or [M_SP_TB_1] 获取单点信息信息体集合
	for _, p := range asduDataList {
		msgId, _ := tool.SimpleUUID()
		logx.WithContext(ctx).Debugf("single point | 单点信息, msgId: %s, ioa: %d, ioaHex: %s, value: %v", msgId, p.Ioa, types.IoaHexAddress(p.Ioa), p.Value)
		var obj types.SinglePointInfo
		//obj.Time = carbon.Now().ToDateTimeString()
		copier.CopyWithOption(&obj, &p, copierx.Option)
		obj.QdsDesc = util.QdsString(p.Qds)
		obj.Ov = util.QdsIsOverflow(p.Qds)
		obj.Bl = util.QdsIsBlocked(p.Qds)
		obj.Sb = util.QdsIsSubstituted(p.Qds)
		obj.Nt = util.QdsIsNotTopical(p.Qds)
		obj.Iv = util.QdsIsInvalid(p.Qds)
		_ = c.pushASDU(ctx, c.newMsgBody(ctx, packet, msgId, coa, &obj), obj.Ioa)
	}
}

func (c *ClientCall) onDoublePoint(ctx context.Context, packet *asdu.ASDU) {
	coa := packet.CommonAddr
	asduDataList := packet.GetDoublePoint()
	logx.WithContext(ctx).Debugf("double point batch | 双点信息, size: %d", len(asduDataList))
	// [M_DP_NA_1], [M_DP_TA_1] or [M_DP_TB_1] 获得双点信息体集合
	for _, p := range asduDataList {
		msgId, _ := tool.SimpleUUID()
		logx.WithContext(ctx).Debugf("double point | 双点信息, msgId: %s, ioa: %d, ioaHex: %s, value: %v, bl: %v, sb: %v, nt: %v, iv:%v", msgId, p.Ioa, types.IoaHexAddress(p.Ioa), p.Value,
			util.QdsIsBlocked(p.Qds), util.QdsIsSubstituted(p.Qds), util.QdsIsNotTopical(p.Qds), util.QdsIsInvalid(p.Qds))
		logx.WithContext(ctx).Debugf("quality descriptor | 品质描述, qds: %s", util.QdsString(p.Qds))
		var obj types.DoublePointInfo
		//obj.Time = carbon.Now().ToDateTimeString()
		copier.CopyWithOption(&obj, &p, copierx.Option)
		obj.QdsDesc = util.QdsString(p.Qds)
		obj.Ov = util.QdsIsOverflow(p.Qds)
		obj.Bl = util.QdsIsBlocked(p.Qds)
		obj.Sb = util.QdsIsSubstituted(p.Qds)
		obj.Nt = util.QdsIsNotTopical(p.Qds)
		obj.Iv = util.QdsIsInvalid(p.Qds)
		_ = c.pushASDU(ctx, c.newMsgBody(ctx, packet, msgId, coa, &obj), obj.Ioa)
	}
}

func (c *ClientCall) onMeasuredValueScaled(ctx context.Context, packet *asdu.ASDU) {
	coa := packet.CommonAddr
	asduDataList := packet.GetMeasuredValueScaled()
	logx.WithContext(ctx).Debugf("measured value scaled batch | 标度化测量值, size: %d", len(asduDataList))
	// [M_ME_NB_1], [M_ME_TB_1] or [M_ME_TE_1] 获得测量值,标度化值信息体集合
	for _, p := range asduDataList {
		msgId, _ := tool.SimpleUUID()
		logx.WithContext(ctx).Debugf("measured value scaled | 标度化测量值, msgId: %s, ioa: %d, ioaHex: %s, value: %v", msgId, p.Ioa, types.IoaHexAddress(p.Ioa), p.Value)
		var obj types.MeasuredValueScaledInfo
		//obj.Time = carbon.Now().ToDateTimeString()
		copier.CopyWithOption(&obj, &p, copierx.Option)
		obj.QdsDesc = util.QdsString(p.Qds)
		obj.Ov = util.QdsIsOverflow(p.Qds)
		obj.Bl = util.QdsIsBlocked(p.Qds)
		obj.Sb = util.QdsIsSubstituted(p.Qds)
		obj.Nt = util.QdsIsNotTopical(p.Qds)
		obj.Iv = util.QdsIsInvalid(p.Qds)
		_ = c.pushASDU(ctx, c.newMsgBody(ctx, packet, msgId, coa, &obj), obj.Ioa)
	}
}

func (c *ClientCall) onMeasuredValueNormal(ctx context.Context, packet *asdu.ASDU) {
	coa := packet.CommonAddr
	asduDataList := packet.GetMeasuredValueNormal()
	logx.WithContext(ctx).Debugf("measured value normalized batch | 归一化测量值, size: %d", len(asduDataList))
	// [M_ME_NA_1], [M_ME_TA_1],[ M_ME_TD_1] or [M_ME_ND_1] 获得测量值,规一化值信息体集合
	for _, p := range asduDataList {
		msgId, _ := tool.SimpleUUID()
		nva := util.NormalizeToFloat(p.Value)
		logx.WithContext(ctx).Debugf("measured value normalized | 归一化测量值, msgId: %s, ioa: %d, ioaHex: %s, value: %v, nva: %.5f", msgId, p.Ioa, types.IoaHexAddress(p.Ioa), p.Value, nva)
		var obj types.MeasuredValueNormalInfo
		//obj.Time = carbon.Now().ToDateTimeString()
		copier.CopyWithOption(&obj, &p, copierx.Option)
		obj.Nva = nva
		obj.QdsDesc = util.QdsString(p.Qds)
		obj.Ov = util.QdsIsOverflow(p.Qds)
		obj.Bl = util.QdsIsBlocked(p.Qds)
		obj.Sb = util.QdsIsSubstituted(p.Qds)
		obj.Nt = util.QdsIsNotTopical(p.Qds)
		obj.Iv = util.QdsIsInvalid(p.Qds)
		_ = c.pushASDU(ctx, c.newMsgBody(ctx, packet, msgId, coa, &obj), obj.Ioa)
	}
}

func (c *ClientCall) onStepPosition(ctx context.Context, packet *asdu.ASDU) {
	coa := packet.CommonAddr
	asduDataList := packet.GetStepPosition()
	logx.WithContext(ctx).Debugf("step position batch | 步位置信息, size: %d", len(asduDataList))
	// [M_ST_NA_1], [M_ST_TA_1] or [M_ST_TB_1] 获得步位置信息体集合
	for _, p := range asduDataList {
		msgId, _ := tool.SimpleUUID()
		// state：false: 设备未在瞬变状态 true： 设备处于瞬变状态
		logx.WithContext(ctx).Debugf("step position | 步位置信息, msgId: %s, ioa: %d, ioaHex: %s, state: %t, value: %d", msgId, p.Ioa, types.IoaHexAddress(p.Ioa), p.Value.HasTransient, p.Value.Val)
		var obj types.StepPositionInfo
		//obj.Time = carbon.Now().ToDateTimeString()
		copier.CopyWithOption(&obj, &p, copierx.Option)
		obj.QdsDesc = util.QdsString(p.Qds)
		obj.Ov = util.QdsIsOverflow(p.Qds)
		obj.Bl = util.QdsIsBlocked(p.Qds)
		obj.Sb = util.QdsIsSubstituted(p.Qds)
		obj.Nt = util.QdsIsNotTopical(p.Qds)
		obj.Iv = util.QdsIsInvalid(p.Qds)
		_ = c.pushASDU(ctx, c.newMsgBody(ctx, packet, msgId, coa, &obj), obj.Ioa)
	}
}

func (c *ClientCall) onBitString32(ctx context.Context, packet *asdu.ASDU) {
	coa := packet.CommonAddr
	asduDataList := packet.GetBitString32()
	logx.WithContext(ctx).Debugf("bitstring32 batch | 32位位串, size: %d", len(asduDataList))
	// [M_BO_NA_1], [M_BO_TA_1] or [M_BO_TB_1].获得比特位串信息体集合
	for _, p := range asduDataList {
		msgId, _ := tool.SimpleUUID()
		bsi := fmt.Sprintf("%032b", p.Value)
		logx.WithContext(ctx).Debugf("bitstring32 | 32位位串, msgId: %s, ioa: %d, ioaHex: %s, value: %v, bsi: %s", msgId, p.Ioa, types.IoaHexAddress(p.Ioa), p.Value, bsi)
		var obj types.BitString32Info
		//obj.Time = carbon.Now().ToDateTimeString()
		copier.CopyWithOption(&obj, &p, copierx.Option)
		obj.Bsi = bsi
		obj.QdsDesc = util.QdsString(p.Qds)
		obj.Ov = util.QdsIsOverflow(p.Qds)
		obj.Bl = util.QdsIsBlocked(p.Qds)
		obj.Sb = util.QdsIsSubstituted(p.Qds)
		obj.Nt = util.QdsIsNotTopical(p.Qds)
		obj.Iv = util.QdsIsInvalid(p.Qds)
		_ = c.pushASDU(ctx, c.newMsgBody(ctx, packet, msgId, coa, &obj), obj.Ioa)
	}
}

func (c *ClientCall) onMeasuredValueFloat(ctx context.Context, packet *asdu.ASDU) {
	coa := packet.CommonAddr
	asduDataList := packet.GetMeasuredValueFloat()
	logx.WithContext(ctx).Debugf("measured value float batch | 短浮点测量值, size: %d", len(asduDataList))
	// [M_ME_NC_1], [M_ME_TC_1] or [M_ME_TF_1].获得测量值,短浮点数信息体集合
	for _, p := range asduDataList {
		msgId, _ := tool.SimpleUUID()
		logx.WithContext(ctx).Debugf("measured value float | 短浮点测量值, msgId: %s, ioa: %d, ioaHex: %s, value: %v", msgId, p.Ioa, types.IoaHexAddress(p.Ioa), p.Value)
		var obj types.MeasuredValueFloatInfo
		//obj.Time = carbon.Now().ToDateTimeString()
		copier.CopyWithOption(&obj, &p, copierx.Option)
		obj.QdsDesc = util.QdsString(p.Qds)
		obj.Ov = util.QdsIsOverflow(p.Qds)
		obj.Bl = util.QdsIsBlocked(p.Qds)
		obj.Sb = util.QdsIsSubstituted(p.Qds)
		obj.Nt = util.QdsIsNotTopical(p.Qds)
		obj.Iv = util.QdsIsInvalid(p.Qds)
		_ = c.pushASDU(ctx, c.newMsgBody(ctx, packet, msgId, coa, &obj), obj.Ioa)
	}
}

func (c *ClientCall) onIntegratedTotals(ctx context.Context, packet *asdu.ASDU) {
	coa := packet.CommonAddr
	asduDataList := packet.GetIntegratedTotals()
	logx.WithContext(ctx).Debugf("integrated totals batch | 累计量, size: %d", len(asduDataList))
	// [M_IT_NA_1], [M_IT_TA_1] or [M_IT_TB_1]. 获得累计量信息体集合
	for _, p := range asduDataList {
		msgId, _ := tool.SimpleUUID()
		logx.WithContext(ctx).Debugf("integrated totals | 累计量, msgId: %s, ioa: %d, ioaHex: %s, counter: %d, sq: %d, cy: %t, ca: %t, iv: %t",
			msgId, p.Ioa, types.IoaHexAddress(p.Ioa), p.Value.CounterReading, p.Value.SeqNumber, p.Value.HasCarry, p.Value.IsAdjusted, p.Value.IsInvalid)
		var obj types.BinaryCounterReadingInfo
		//obj.Time = carbon.Now().ToDateTimeString()
		copier.CopyWithOption(&obj, &p, copierx.Option)
		_ = c.pushASDU(ctx, c.newMsgBody(ctx, packet, msgId, coa, &obj), obj.Ioa)
	}
}

func (c *ClientCall) onEventOfProtectionEquipment(ctx context.Context, packet *asdu.ASDU) {
	coa := packet.CommonAddr
	asduDataList := packet.GetEventOfProtectionEquipment()
	logx.WithContext(ctx).Debugf("event of protection equipment batch | 继电保护事件, size: %d", len(asduDataList))
	// [M_EP_TA_1] [M_EP_TD_1] 获取继电器保护设备事件信息体
	for _, p := range asduDataList {
		msgId, _ := tool.SimpleUUID()
		logx.WithContext(ctx).Debugf("event of protection equipment | 继电保护事件, msgId: %s, ioa: %d, ioaHex: %s, event: %d, qdp: %d, mesc: %d, time: %d",
			msgId, p.Ioa, types.IoaHexAddress(p.Ioa), p.Event, p.Qdp, p.Msec, p.Time.UnixMilli())
		var obj types.EventOfProtectionEquipmentInfo
		//obj.Time = carbon.Now().ToDateTimeString()
		copier.CopyWithOption(&obj, &p, copierx.Option)
		obj.QdpDesc = util.QdpString(p.Qdp)
		obj.Ei = util.QdpIsElapsedTimeInvalid(p.Qdp)
		obj.Bl = util.QdpIsBlocked(p.Qdp)
		obj.Sb = util.QdpIsSubstituted(p.Qdp)
		obj.Nt = util.QdpIsNotTopical(p.Qdp)
		obj.Iv = util.QdpIsInvalid(p.Qdp)
		_ = c.pushASDU(ctx, c.newMsgBody(ctx, packet, msgId, coa, &obj), obj.Ioa)
	}
}

func (c *ClientCall) onPackedStartEventsOfProtectionEquipment(ctx context.Context, packet *asdu.ASDU) {
	coa := packet.CommonAddr
	// [M_EP_TB_1] [M_EP_TE_1] 获取继电器保护设备事件信息体
	p := packet.GetPackedStartEventsOfProtectionEquipment()
	msgId, _ := tool.SimpleUUID()
	logx.WithContext(ctx).Debugf("packed start events of protection equipment | 继电保护成组启动事件, msgId: %s, ioa: %d, ioaHex: %s, event: %d, gs: %v, sl1: %v, sl2: %v, sl3: %v, sie: %v, srd: %v, res1: %v, res2: %v, qdp: %d, mesc: %d, time: %d",
		msgId, p.Ioa, types.IoaHexAddress(p.Ioa), p.Event,
		util.StartEventHas(p.Event, asdu.SEPGeneralStart),
		util.StartEventHas(p.Event, asdu.SEPStartL1),
		util.StartEventHas(p.Event, asdu.SEPStartL2),
		util.StartEventHas(p.Event, asdu.SEPStartL3),
		util.StartEventHas(p.Event, asdu.SEPStartEarthCurrent),
		util.StartEventHas(p.Event, asdu.SEPStartReverseDirection),
		util.StartEventHas(p.Event, util.SEPReserve1),
		util.StartEventHas(p.Event, util.SEPReserve2),
		p.Qdp, p.Msec, p.Time.UnixMilli())
	var obj types.PackedStartEventsOfProtectionEquipmentInfo
	//obj.Time = carbon.Now().ToDateTimeString()
	copier.CopyWithOption(&obj, &p, copierx.Option)
	obj.Gs = util.StartEventHas(p.Event, asdu.SEPGeneralStart)
	obj.Sl1 = util.StartEventHas(p.Event, asdu.SEPStartL1)
	obj.Sl2 = util.StartEventHas(p.Event, asdu.SEPStartL2)
	obj.Sl3 = util.StartEventHas(p.Event, asdu.SEPStartL3)
	obj.Sie = util.StartEventHas(p.Event, asdu.SEPStartEarthCurrent)
	obj.Srd = util.StartEventHas(p.Event, asdu.SEPStartReverseDirection)
	obj.Res1 = util.StartEventHas(p.Event, util.SEPReserve1)
	obj.Res2 = util.StartEventHas(p.Event, util.SEPReserve2)
	obj.QdpDesc = util.QdpString(p.Qdp)
	obj.Ei = util.QdpIsElapsedTimeInvalid(p.Qdp)
	obj.Bl = util.QdpIsBlocked(p.Qdp)
	obj.Sb = util.QdpIsSubstituted(p.Qdp)
	obj.Nt = util.QdpIsNotTopical(p.Qdp)
	obj.Iv = util.QdpIsInvalid(p.Qdp)
	_ = c.pushASDU(ctx, c.newMsgBody(ctx, packet, msgId, coa, &obj), obj.Ioa)
}

func (c *ClientCall) onPackedOutputCircuitInfo(ctx context.Context, packet *asdu.ASDU) {
	coa := packet.CommonAddr
	// [M_EP_TC_1] [M_EP_TF_1] 获取继电器保护设备成组输出电路信息信息体
	p := packet.GetPackedOutputCircuitInfo()
	msgId, _ := tool.SimpleUUID()
	gc := util.OutputCircuitHas(p.Oci, asdu.OCIGeneralCommand)
	cl1 := util.OutputCircuitHas(p.Oci, asdu.OCICommandL1)
	cl2 := util.OutputCircuitHas(p.Oci, asdu.OCICommandL2)
	cl3 := util.OutputCircuitHas(p.Oci, asdu.OCICommandL3)
	res1 := util.OutputCircuitHas(p.Oci, util.OCIReserve1)
	res2 := util.OutputCircuitHas(p.Oci, util.OCIReserve2)
	res3 := util.OutputCircuitHas(p.Oci, util.OCIReserve3)
	res4 := util.OutputCircuitHas(p.Oci, util.OCIReserve4)
	logx.WithContext(ctx).Debugf("packed output circuit info | 继电保护成组输出电路信息, msgId: %s, ioa: %d, ioaHex: %s, qci: %d, gc: %v, cl1: %v, cl2: %v, cl3: %v, res1: %v, res2: %v, res3: %v, res4: %v, qdp: %d, mesc: %d, time: %d",
		msgId, p.Ioa, types.IoaHexAddress(p.Ioa), p.Oci, gc, cl1, cl2, cl3, res1, res2, res3, res4, p.Qdp, p.Msec, p.Time.UnixMilli())
	var obj types.PackedOutputCircuitInfoInfo
	//obj.Time = carbon.Now().ToDateTimeString()
	copier.CopyWithOption(&obj, &p, copierx.Option)
	obj.Gc = gc
	obj.Cl1 = cl1
	obj.Cl2 = cl2
	obj.Cl3 = cl3
	obj.Res1 = res1
	obj.Res2 = res2
	obj.Res3 = res3
	obj.Res4 = res4
	obj.QdpDesc = util.QdpString(p.Qdp)
	obj.Ei = util.QdpIsElapsedTimeInvalid(p.Qdp)
	obj.Bl = util.QdpIsBlocked(p.Qdp)
	obj.Sb = util.QdpIsSubstituted(p.Qdp)
	obj.Nt = util.QdpIsNotTopical(p.Qdp)
	obj.Iv = util.QdpIsInvalid(p.Qdp)
	_ = c.pushASDU(ctx, c.newMsgBody(ctx, packet, msgId, coa, &obj), obj.Ioa)
}

func (c *ClientCall) onPackedSinglePointWithSCD(ctx context.Context, packet *asdu.ASDU) {
	coa := packet.CommonAddr
	asduDataList := packet.GetPackedSinglePointWithSCD()
	logx.WithContext(ctx).Debugf("packed single point with SCD batch | 带变位检出的成组单点信息, size: %d", len(asduDataList))
	// [M_PS_NA_1]. 获得带变位检出的成组单点信息
	for _, p := range asduDataList {
		msgId, _ := tool.SimpleUUID()
		logx.WithContext(ctx).Debugf("packed single point with SCD | 带变位检出的成组单点信息, msgId: %s, ioa: %d, ioaHex: %s, scd: %d, qds: %d", msgId, p.Ioa, types.IoaHexAddress(p.Ioa), p.Scd, p.Qds)
		var obj types.PackedSinglePointWithSCDInfo
		currentStatus := p.Scd & 0xFFFF // 低16位（当前状态）
		st := fmt.Sprintf("%016b", currentStatus)
		statusChange := (p.Scd >> 16) & 0xFFFF // 高16位（状态变化）
		cd := fmt.Sprintf("%016b", statusChange)
		var activePoints []int
		var changedPoints []int
		logx.WithContext(ctx).Debugf("scd detail | 成组单点状态明细, st: %d, stBin: %s, cd: %d, cdBin: %s", currentStatus, st, statusChange, cd)
		for i := range 16 {
			if currentStatus&(1<<i) != 0 {
				activePoints = append(activePoints, i)
			}
			if statusChange&(1<<i) != 0 {
				changedPoints = append(changedPoints, i)
			}
		}
		logx.WithContext(ctx).Debugf("active points | 当前闭合的位, points: %v", activePoints)
		logx.WithContext(ctx).Debugf("changed points | 状态变化的位, points: %v", changedPoints)
		copier.CopyWithOption(&obj, &p, copierx.Option)
		obj.Scd = uint32(p.Scd)
		obj.St = st
		obj.Cd = cd
		obj.QdsDesc = util.QdsString(p.Qds)
		obj.Ov = util.QdsIsOverflow(p.Qds)
		obj.Bl = util.QdsIsBlocked(p.Qds)
		obj.Sb = util.QdsIsSubstituted(p.Qds)
		obj.Nt = util.QdsIsNotTopical(p.Qds)
		obj.Iv = util.QdsIsInvalid(p.Qds)
		_ = c.pushASDU(ctx, c.newMsgBody(ctx, packet, msgId, coa, &obj), obj.Ioa)
	}
}

func (c *ClientCall) onEndOfInitialization(ctx context.Context, packet *asdu.ASDU) {
	ioa, coi := packet.GetEndOfInitialization()
	logx.WithContext(ctx).Infow("end of initialization received | 收到初始化结束",
		logx.Field("ioa", uint(ioa)),
		logx.Field("cause", fmt.Sprintf("0x%02X", byte(coi.Cause))),
		logx.Field("isLocalChange", coi.IsLocalChange),
	)
}

func (c *ClientCall) onReadResponse(ctx context.Context, packet *asdu.ASDU) {
	ioa := packet.GetReadCmd()
	if packet.Coa.IsNegative {
		logx.WithContext(ctx).Errorw("read command rejected | 读命令被拒绝",
			logx.Field("ioa", uint(ioa)),
		)
		return
	}
	logx.WithContext(ctx).Infow("read command response received | 收到读命令回复",
		logx.Field("ioa", uint(ioa)),
	)
}

func (c *ClientCall) onCommandAck(ctx context.Context, packet *asdu.ASDU) {
	uid, _ := tool.SimpleUUID()
	ioa, value := parseCommandAck(packet)
	logx.WithContext(ctx).Infow("command ack received | 收到控制命令确认",
		logx.Field("seq", uid),
		logx.Field("asduTypeCh", client.GenTypeNameZh(packet.Type)),
		logx.Field("ioa", uint(ioa)),
		logx.Field("isNegative", packet.Coa.IsNegative),
	)

	// IEC104 短浮点设点 ACK：格式化为两位小数，避免 float32 二进制误差暴露给调用方
	cli, err := c.svcCtx.ClientManager.GetClient(c.cfg.Host, c.cfg.Port)
	if err != nil {
		logx.WithContext(ctx).Debugf("command ack client not found | 控制命令确认未找到客户端, host: %s, port: %d, error: %v",
			c.cfg.Host, c.cfg.Port, err)
		return
	}

	key := client.CommandKey(uint(packet.CommonAddr), int(packet.Type), uint(ioa))
	if !cli.HasCommandAck(key) {
		logx.WithContext(ctx).Debugf("command ack no pending entry | 控制命令确认无等待项, key: %s", key)
		return
	}

	ack := &client.CommandAck{
		TypeID:     int(packet.Type),
		Coa:        uint(packet.CommonAddr),
		Ioa:        uint(ioa),
		Value:      value,
		Cot:        client.GenCOTName(packet.Coa.Cause),
		CotCause:   int(packet.Coa.Cause),
		IsNegative: packet.Coa.IsNegative,
	}

	if packet.Coa.IsNegative {
		ack.Status = client.AckRejected
		cli.RejectCommandAck(key, &client.CommandRejectedError{
			TypeID:     int(packet.Type),
			Coa:        uint(packet.CommonAddr),
			Ioa:        uint(ioa),
			Cot:        client.GenCOTName(packet.Coa.Cause),
			CotCause:   int(packet.Coa.Cause),
			IsNegative: true,
			Status:     client.AckRejected,
		})
		return
	}

	switch packet.Coa.Cause {
	case asdu.ActivationCon, asdu.ActivationTerm:
		ack.Status = client.AckAccepted
		cli.ResolveCommandAck(key, ack)
		logx.WithContext(ctx).Debugf("command ack accepted | 控制命令确认已接受, key: %s", key)
	default:
		ack.Status = client.AckCotError
		cli.RejectCommandAck(key, &client.CommandRejectedError{
			TypeID:     int(packet.Type),
			Coa:        uint(packet.CommonAddr),
			Ioa:        uint(ioa),
			Cot:        client.GenCOTName(packet.Coa.Cause),
			CotCause:   int(packet.Coa.Cause),
			IsNegative: false,
			Status:     client.AckCotError,
		})
		logx.WithContext(ctx).Debugf("command ack cot error | 控制命令确认传送原因异常, key: %s, cause: %s(%s)",
			key, client.GenCOTName(packet.Coa.Cause), client.GenCOTNameZh(packet.Coa.Cause))
	}
}

func parseCommandAck(packet *asdu.ASDU) (ioa asdu.InfoObjAddr, value any) {
	switch {
	case packet.Type == asdu.C_SC_NA_1 || packet.Type == asdu.C_SC_TA_1:
		cmd := packet.GetSingleCmd()
		return cmd.Ioa, cmd.Value

	case packet.Type == asdu.C_DC_NA_1 || packet.Type == asdu.C_DC_TA_1:
		cmd := packet.GetDoubleCmd()
		return cmd.Ioa, cmd.Value

	case packet.Type == asdu.C_RC_NA_1 || packet.Type == asdu.C_RC_TA_1:
		cmd := packet.GetStepCmd()
		return cmd.Ioa, cmd.Value

	case packet.Type == asdu.C_SE_NA_1 || packet.Type == asdu.C_SE_TA_1:
		cmd := packet.GetSetpointNormalCmd()
		return cmd.Ioa, cmd.Value

	case packet.Type == asdu.C_SE_NB_1 || packet.Type == asdu.C_SE_TB_1:
		cmd := packet.GetSetpointCmdScaled()
		return cmd.Ioa, cmd.Value

	case packet.Type == asdu.C_SE_NC_1 || packet.Type == asdu.C_SE_TC_1:
		cmd := packet.GetSetpointFloatCmd()
		return cmd.Ioa, cmd.Value

	case packet.Type == asdu.C_BO_NA_1 || packet.Type == asdu.C_BO_TA_1:
		cmd := packet.GetBitsString32Cmd()
		return cmd.Ioa, cmd.Value

	default:
		return 0, nil
	}
}

func (c *ClientCall) onUnknownASDU(ctx context.Context) {
	logx.WithContext(ctx).Info("unknown asdu type | 收到未知 ASDU 类型")
}
