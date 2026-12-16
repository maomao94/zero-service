package types

import (
	"errors"
	"fmt"
)

type MsgBody struct {
	MsgId string `json:"msgId"`
	// Station 业务站点标识，来自 IecServerConfig[].Station，必填。
	Station string `json:"station"`
	// LinkKey 链路业务键，来自 IecServerConfig[].LinkKey；link_id 由它可逆编码生成，
	// host/port 变更时保持不变。
	LinkKey string `json:"linkKey"`
	// LinkId 链路技术标识，= h + base36(linkKey)，由 NewClient 计算。
	LinkId string `json:"linkId"`
	Host   string `json:"host"`
	Port   int    `json:"port"`
	// PointId 点位全局唯一标识，格式 <linkId>_<coa>_<ioa>（明文十进制）。
	PointId    string `json:"pointId"`
	Asdu       string `json:"asdu"`
	AsduTypeId int    `json:"asduTypeId"` // 104 类型标识符
	PointType  int    `json:"pointType"`  // 业务汇总分类
	Coa        uint   `json:"coa"`        // 公共地址
	// Cot 传送原因（COT），直接取自 ASDU 报文，不做名称映射：
	// 3=突发/自发（真实变化），20=响应站召唤（总召唤快照）。
	Cot      int            `json:"cot"`
	Body     IoaGetter      `json:"body"`
	Time     string         `json:"time"`
	MetaData map[string]any `json:"metaData,omitempty"`
	Pm       *PointMapping  `json:"pm,omitempty"`
	TraceId  string         `json:"traceId,omitempty"`
}

type PointMapping struct {
	DeviceId     string `json:"deviceId"`     // 设备编号/ID
	DeviceName   string `json:"deviceName"`   // 设备名称
	PointName    string `json:"pointName"`    // 点位名称，通过点位维护接口维护
	BusinessType string `json:"businessType"` // 业务类型编码
	Ext1         string `json:"ext1"`         // 扩展字段1，如：alarm, normal, control等，用于主题拆分
	Ext2         string `json:"ext2"`         // 扩展字段2
	Ext3         string `json:"ext3"`         // 扩展字段3
	Ext4         string `json:"ext4"`         // 扩展字段4
	Ext5         string `json:"ext5"`         // 扩展字段5
}

func (m *MsgBody) GetKey() (string, error) {
	if m == nil {
		return "", errors.New("msg body is nil")
	}
	if m.PointId == "" {
		return "", errors.New("pointId is empty")
	}
	return m.PointId, nil
}

func IoaHexAddress[T ~uint](ioa T) string {
	return fmt.Sprintf("0x%06x", ioa)
}

type IoaGetter interface {
	GetIoa() uint
}

// asdu.M_SP_NA_1, asdu.M_SP_TA_1, asdu.M_SP_TB_1
// 单点信息体
type SinglePointInfo struct {
	Ioa     uint   `json:"ioa"`   // 信息对象地址
	Value   bool   `json:"value"` // 状态值
	Qds     byte   `json:"qds"`
	QdsDesc string `json:"qdsDesc"`
	Ov      bool   `json:"ov"`
	Bl      bool   `json:"bl"`
	Sb      bool   `json:"sb"`
	Nt      bool   `json:"nt"`
	Iv      bool   `json:"iv"`
	Time    string `json:"time"`
}

func (s *SinglePointInfo) GetIoa() uint {
	return s.Ioa
}

// asdu.M_DP_NA_1, asdu.M_DP_TA_1, asdu.M_DP_TB_1
// 双点信息体
type DoublePointInfo struct {
	Ioa     uint   `json:"ioa"`   // 信息对象地址
	Value   byte   `json:"value"` // 状态值
	Qds     byte   `json:"qds"`
	QdsDesc string `json:"qdsDesc"`
	Ov      bool   `json:"ov"`
	Bl      bool   `json:"bl"`
	Sb      bool   `json:"sb"`
	Nt      bool   `json:"nt"`
	Iv      bool   `json:"iv"`
	Time    string `json:"time"`
}

func (s *DoublePointInfo) GetIoa() uint {
	return s.Ioa
}

// asdu.M_ME_NB_1, asdu.M_ME_TB_1, asdu.M_ME_TE_1
// 测量值,标度化值信息
type MeasuredValueScaledInfo struct {
	Ioa     uint   `json:"ioa"` // 信息对象地址
	Value   int16  `json:"value"`
	Qds     byte   `json:"qds"`
	QdsDesc string `json:"qdsDesc"`
	Ov      bool   `json:"ov"`
	Bl      bool   `json:"bl"`
	Sb      bool   `json:"sb"`
	Nt      bool   `json:"nt"`
	Iv      bool   `json:"iv"`
	Time    string `json:"time"`
}

func (s *MeasuredValueScaledInfo) GetIoa() uint {
	return s.Ioa
}

// asdu.M_ME_NA_1, asdu.M_ME_TA_1, asdu.M_ME_TD_1, asdu.M_ME_ND_1
// 测量值,规一化值信息
type MeasuredValueNormalInfo struct {
	Ioa uint `json:"ioa"` // 信息对象地址
	// Normalize is a 16-bit normalized value in[-1, 1 − 2⁻¹⁵]..
	// 规一化值 f归一= 32768 * f真实 / 满码值
	// See companion standard 101, subclass 7.2.6.6.
	Value   int16   `json:"value"`
	Nva     float32 `json:"nva"`
	Qds     byte    `json:"qds"`
	QdsDesc string  `json:"qdsDesc"`
	Ov      bool    `json:"ov"`
	Bl      bool    `json:"bl"`
	Sb      bool    `json:"sb"`
	Nt      bool    `json:"nt"`
	Iv      bool    `json:"iv"`
	Time    string  `json:"time"`
}

func (s *MeasuredValueNormalInfo) GetIoa() uint {
	return s.Ioa
}

// asdu.M_ST_NA_1, asdu.M_ST_TA_1, asdu.M_ST_TB_1
// 步位置信息
type StepPositionInfo struct {
	Ioa     uint         `json:"ioa"` // 信息对象地址
	Value   StepPosition `json:"value"`
	Qds     byte         `json:"qds"`
	QdsDesc string       `json:"qdsDesc"`
	Ov      bool         `json:"ov"`
	Bl      bool         `json:"bl"`
	Sb      bool         `json:"sb"`
	Nt      bool         `json:"nt"`
	Iv      bool         `json:"iv"`
	Time    string       `json:"time"`
}

// StepPosition is a measured value with transient state indication.
// 带瞬变状态指示的测量值，用于变压器步位置或其它步位置的值
// See companion standard 101, subclass 7.2.6.5.
// Val range <-64..63>
// bit[0-5]: <-64..63>
// NOTE: bit6 为符号位
// bit7: 0: 设备未在瞬变状态 1： 设备处于瞬变状态
type StepPosition struct {
	Val          int  `json:"val"`
	HasTransient bool `json:"hasTransient"`
}

func (s *StepPositionInfo) GetIoa() uint {
	return s.Ioa
}

// asdu.M_BO_NA_1, asdu.M_BO_TA_1, asdu.M_BO_TB_1
type BitString32Info struct {
	Ioa uint `json:"ioa"` // 信息对象地址
	// Value 32 位比特串原始十进制值。
	Value uint32 `json:"value"`
	// Bsi 由 value 派生的 32 位二进制字符串，固定 32 位、最左为 bit31；
	// 业务侧可直接按位读取，无需自行换算。
	Bsi     string `json:"bsi"`
	Qds     byte   `json:"qds"`
	QdsDesc string `json:"qdsDesc"`
	Ov      bool   `json:"ov"`
	Bl      bool   `json:"bl"`
	Sb      bool   `json:"sb"`
	Nt      bool   `json:"nt"`
	Iv      bool   `json:"iv"`
	Time    string `json:"time"`
}

func (s *BitString32Info) GetIoa() uint {
	return s.Ioa
}

// asdu.M_ME_NC_1, asdu.M_ME_TC_1, asdu.M_ME_TF_1
// 测量值,短浮点数信息
type MeasuredValueFloatInfo struct {
	Ioa     uint    `json:"ioa"` // 信息对象地址
	Value   float32 `json:"value"`
	Qds     byte    `json:"qds"`
	QdsDesc string  `json:"qdsDesc"`
	Ov      bool    `json:"ov"`
	Bl      bool    `json:"bl"`
	Sb      bool    `json:"sb"`
	Nt      bool    `json:"nt"`
	Iv      bool    `json:"iv"`
	Time    string  `json:"time"`
}

func (s *MeasuredValueFloatInfo) GetIoa() uint {
	return s.Ioa
}

// asdu.M_IT_NA_1, asdu.M_IT_TA_1, asdu.M_IT_TB_1
// 累计量信息体
type BinaryCounterReadingInfo struct {
	Ioa   uint                 `json:"ioa"` // 信息对象地址
	Value BinaryCounterReading `json:"value"`
	Time  string               `json:"time"`
}

// BinaryCounterReading is binary counter reading
// See companion standard 101, subclass 7.2.6.9.
// CounterReading: 计数器读数 [bit0...bit31]
// SeqNumber: 顺序记法 [bit32...bit40]
// SQ: 顺序号 [bit32...bit36]
// CY: 进位 [bit37]
// CA: 计数量被调整
// IV: 无效
type BinaryCounterReading struct {
	CounterReading int32 `json:"counterReading"`
	SeqNumber      byte  `json:"seqNumber"`
	HasCarry       bool  `json:"hasCarry"`
	IsAdjusted     bool  `json:"isAdjusted"`
	IsInvalid      bool  `json:"isInvalid"`
}

func (s *BinaryCounterReadingInfo) GetIoa() uint {
	return s.Ioa
}

// asdu.M_EP_TA_1, asdu.M_EP_TD_1
// asdu.M_EP_TD_1 EOF
// 继电器保护设备事件信息
type EventOfProtectionEquipmentInfo struct {
	Ioa     uint   `json:"ioa"` // 信息对象地址
	Event   byte   `json:"event"`
	Qdp     byte   `json:"qdp"`
	QdpDesc string `json:"qdpDesc"`
	Ei      bool   `json:"ei"`
	Bl      bool   `json:"bl"`
	Sb      bool   `json:"sb"`
	Nt      bool   `json:"nt"`
	Iv      bool   `json:"iv"`
	Msec    uint16 `json:"msec"`
	Time    string `json:"time"`
}

func (s *EventOfProtectionEquipmentInfo) GetIoa() uint {
	return s.Ioa
}

// asdu.M_EP_TB_1, asdu.M_EP_TE_1
// 继电器保护设备成组启动事件
type PackedStartEventsOfProtectionEquipmentInfo struct {
	Ioa uint `json:"ioa"` // 信息对象地址
	// Event 成组启动事件位串，按设备点表解释；解析位见 gs/sl1/sl2/sl3/sie/srd。
	Event   byte   `json:"event"`
	Gs      bool   `json:"gs"`   // 总启动（BS1 bit0）
	Sl1     bool   `json:"sl1"`  // A 相保护启动（BS1 bit1）
	Sl2     bool   `json:"sl2"`  // B 相保护启动（BS1 bit2）
	Sl3     bool   `json:"sl3"`  // C 相保护启动（BS1 bit3）
	Sie     bool   `json:"sie"`  // 接地电流保护启动（BS1 bit4）
	Srd     bool   `json:"srd"`  // 反向保护启动（BS1 bit5）
	Res1    bool   `json:"res1"` // 保留位 BS2[7]
	Res2    bool   `json:"res2"` // 保留位 BS2[8]
	Qdp     byte   `json:"qdp"`
	QdpDesc string `json:"qdpDesc"`
	Ei      bool   `json:"ei"`
	Bl      bool   `json:"bl"`
	Sb      bool   `json:"sb"`
	Nt      bool   `json:"nt"`
	Iv      bool   `json:"iv"`
	Msec    uint16 `json:"msec"`
	Time    string `json:"time"`
}

func (s *PackedStartEventsOfProtectionEquipmentInfo) GetIoa() uint {
	return s.Ioa
}

// asdu.M_EP_TC_1, asdu.M_EP_TF_1
// 继电器保护设备成组输出电路信息
type PackedOutputCircuitInfoInfo struct {
	Ioa     uint   `json:"ioa"` // 信息对象地址
	Oci     byte   `json:"oci"`
	Gc      bool   `json:"gc"`   // 总命令输出至输出电路（BS1 bit0）
	Cl1     bool   `json:"cl1"`  // A 相保护命令输出至输出电路（BS1 bit1）
	Cl2     bool   `json:"cl2"`  // B 相保护命令输出至输出电路（BS1 bit2）
	Cl3     bool   `json:"cl3"`  // C 相保护命令输出至输出电路（BS1 bit3）
	Res1    bool   `json:"res1"` // 保留位 BS4[5]
	Res2    bool   `json:"res2"` // 保留位 BS4[6]
	Res3    bool   `json:"res3"` // 保留位 BS4[7]
	Res4    bool   `json:"res4"` // 保留位 BS4[8]
	Qdp     byte   `json:"qdp"`
	QdpDesc string `json:"qdpDesc"`
	Ei      bool   `json:"ei"`
	Bl      bool   `json:"bl"`
	Sb      bool   `json:"sb"`
	Nt      bool   `json:"nt"`
	Iv      bool   `json:"iv"`
	Msec    uint16 `json:"msec"`
	// the type does not include timing will ignore
	Time string `json:"time"`
}

func (s *PackedOutputCircuitInfoInfo) GetIoa() uint {
	return s.Ioa
}

// asdu.M_PS_NA_1
// 带变位检出的成组单点信息
type PackedSinglePointWithSCDInfo struct {
	Ioa uint `json:"ioa"` // 信息对象地址
	// StatusAndStatusChangeDetection 状态和状态变位检出
	// See companion standard 101, subclass 7.2.6.40.
	Scd uint32 `json:"scd"`
	// St scd 低 16 位状态字串（最左为 bit15）。
	St string `json:"st"`
	// Cd scd 高 16 位变位检出串（最左为 bit15）。
	Cd      string `json:"cd"`
	Qds     byte   `json:"qds"`
	QdsDesc string `json:"qdsDesc"`
	Ov      bool   `json:"ov"`
	Bl      bool   `json:"bl"`
	Sb      bool   `json:"sb"`
	Nt      bool   `json:"nt"`
	Iv      bool   `json:"iv"`
}

func (s *PackedSinglePointWithSCDInfo) GetIoa() uint {
	return s.Ioa
}
