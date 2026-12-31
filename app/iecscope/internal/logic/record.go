package logic

import (
	"encoding/json"
	"strings"

	"zero-service/app/iecscope/iecscope"
	"zero-service/common/iec104/asdutype"
	"zero-service/common/iec104/util"
	"zero-service/common/tsdbx"
	"zero-service/model"

	"github.com/doug-martin/goqu/v9"
)

// pointTags 返回点位标签选择列。
func pointTags() []any {
	return []any{
		goqu.C("tag_point_id").As("point_id"),
		goqu.C("tag_binding_hash").As("binding_hash"),
		goqu.C("tag_station").As("station_id"),
		goqu.C("tag_link_id").As("link_id"),
		goqu.C("tag_device_id").As("device_id"),
		goqu.C("tag_business_type").As("business_type"),
	}
}

// pointColumnsForLatest 返回查询最新记录的列（使用 LAST_ROW() 函数）。
// 配合 PARTITION BY TBNAME 子句，先取每个绑定版本子表的最新记录。
func pointColumnsForLatest(info pointTypeInfo) []any {
	return buildPointColumns(info, true)
}

// pointColumnsForRecords 返回查询历史记录的列（不使用 LAST_ROW()）。
func pointColumnsForRecords(info pointTypeInfo) []any {
	return buildPointColumns(info, false)
}

// buildPointColumns 内部实现：生成数据列选择表达式。
//
// body_raw 始终查询并返回；bsi、st、cd 已作为派生列落库，查询时直接取列，
// 空值时再从 body_raw 兜底，保证历史数据与推送报文口径一致。
func buildPointColumns(info pointTypeInfo, useLastRow bool) []any {
	schema, ok := schemaByStable[info.stable]
	if !ok {
		return nil
	}
	columns := make([]any, 0, len(schema.Columns))
	for _, column := range schema.Columns {
		if useLastRow {
			// 生成 LAST_ROW(column) AS column
			// 示例：LAST_ROW(ts) AS ts, LAST_ROW(value) AS value
			columns = append(columns, tsdbx.LastRow(column.Name).As(column.Name))
		} else {
			columns = append(columns, goqu.C(column.Name))
		}
	}
	return columns
}

// recordDerived 采集侧已经算好的派生字段，查询层直接从 body_raw 解析复用、不重新计算，
// 保证接口输出与推送报文一致（格式化口径只有 ieccaller 一份）。
// 其中 bsi、st、cd、成组启动事件/输出电路解析位在时序库另有同名派生列，供 SQL 直查。
type recordDerived struct {
	// qdsDesc QDS 品质描述字符串。
	qdsDesc string
	// qdpDesc QDP 品质描述字符串。
	qdpDesc string
	// nva 归一化值的浮点换算结果。
	nva float32
	// st scd 低 16 位状态字串。
	st string
	// cd scd 高 16 位变位检出串。
	cd string
	// bsi value 的 32 位二进制串。
	bsi string
	// gc 总命令输出至输出电路。
	gc bool
	// cl1 A 相保护命令输出至输出电路。
	cl1 bool
	// cl2 B 相保护命令输出至输出电路。
	cl2 bool
	// cl3 C 相保护命令输出至输出电路。
	cl3 bool
	// res1 保留位：输出电路 BS4[5] / 成组启动事件 BS2[7]。
	res1 bool
	// res2 保留位：输出电路 BS4[6] / 成组启动事件 BS2[8]。
	res2 bool
	// res3 输出电路信息：保留位 BS4[7]。
	res3 bool
	// res4 输出电路信息：保留位 BS4[8]。
	res4 bool
	// gs 成组启动事件：总启动。
	gs bool
	// sl1 成组启动事件：A 相保护启动。
	sl1 bool
	// sl2 成组启动事件：B 相保护启动。
	sl2 bool
	// sl3 成组启动事件：C 相保护启动。
	sl3 bool
	// sie 成组启动事件：接地电流保护启动。
	sie bool
	// srd 成组启动事件：反向保护启动。
	srd bool
}

// parseRecordDerived 从 body_raw 解析派生字段。
// body_raw 缺失或不是合法 JSON 时返回零值，不影响其余字段。
func parseRecordDerived(bodyRaw string) recordDerived {
	if bodyRaw == "" {
		return recordDerived{}
	}
	var body struct {
		QdsDesc string  `json:"qdsDesc"`
		QdpDesc string  `json:"qdpDesc"`
		Nva     float32 `json:"nva"`
		St      string  `json:"st"`
		Cd      string  `json:"cd"`
		Bsi     string  `json:"bsi"`
		Gc      bool    `json:"gc"`
		Cl1     bool    `json:"cl1"`
		Cl2     bool    `json:"cl2"`
		Cl3     bool    `json:"cl3"`
		Res1    bool    `json:"res1"`
		Res2    bool    `json:"res2"`
		Res3    bool    `json:"res3"`
		Res4    bool    `json:"res4"`
		Gs      bool    `json:"gs"`
		Sl1     bool    `json:"sl1"`
		Sl2     bool    `json:"sl2"`
		Sl3     bool    `json:"sl3"`
		Sie     bool    `json:"sie"`
		Srd     bool    `json:"srd"`
	}
	if err := json.Unmarshal([]byte(bodyRaw), &body); err != nil {
		return recordDerived{}
	}
	return recordDerived{
		qdsDesc: body.QdsDesc,
		qdpDesc: body.QdpDesc,
		nva:     body.Nva,
		st:      body.St,
		cd:      body.Cd,
		bsi:     body.Bsi,
		gc:      body.Gc,
		cl1:     body.Cl1,
		cl2:     body.Cl2,
		cl3:     body.Cl3,
		res1:    body.Res1,
		res2:    body.Res2,
		res3:    body.Res3,
		res4:    body.Res4,
		gs:      body.Gs,
		sl1:     body.Sl1,
		sl2:     body.Sl2,
		sl3:     body.Sl3,
		sie:     body.Sie,
		srd:     body.Srd,
	}
}

// boolFieldOr 读取落库派生列；列值为 NULL（历史数据/迁移前）时回退到 body_raw 解析值。
func boolFieldOr(value any, fallback bool) bool {
	if value == nil {
		return fallback
	}
	return valueBool(value)
}

// qdsFields 一组 QDS 品质字段，状态量与模拟量共用。
type qdsFields struct {
	// qds 品质描述字原始值。
	qds uint32
	// ov 溢出标志。
	ov bool
	// bl 闭锁标志。
	bl bool
	// sb 取代标志。
	sb bool
	// nt 非当前值标志。
	nt bool
	// iv 无效标志。
	iv bool
}

// qdpFields 一组 QDP 品质字段，继电保护事件族共用。
//
// QDP 用 ei 表示动作时间无效，没有 ov；与 QDS 不能互相顶替。
type qdpFields struct {
	// qdp 品质描述字原始值。
	qdp uint32
	// ei 动作时间无效标志。
	ei bool
	// bl 闭锁标志。
	bl bool
	// sb 取代标志。
	sb bool
	// nt 非当前值标志。
	nt bool
	// iv 无效标志。
	iv bool
}

// qds 读取当前超表的 QDS 品质字段；超表没有该列时返回零值。
func (r pointRecordRow) qds(info pointTypeInfo) qdsFields {
	fields := qdsFields{}
	if info.hasColumn("qds") {
		fields.qds = valueUint32(r.Qds)
	}
	if info.hasColumn("ov") {
		fields.ov = valueBool(r.Ov)
	}
	if info.hasColumn("bl") {
		fields.bl = valueBool(r.Bl)
	}
	if info.hasColumn("sb") {
		fields.sb = valueBool(r.Sb)
	}
	if info.hasColumn("nt") {
		fields.nt = valueBool(r.Nt)
	}
	if info.hasColumn("iv") {
		fields.iv = valueBool(r.Iv)
	}
	return fields
}

// qdp 读取当前超表的 QDP 品质字段；超表没有该列时返回零值。
func (r pointRecordRow) qdp(info pointTypeInfo) qdpFields {
	fields := qdpFields{}
	if info.hasColumn("qdp") {
		fields.qdp = valueUint32(r.Qdp)
	}
	if info.hasColumn("ei") {
		fields.ei = valueBool(r.Ei)
	}
	if info.hasColumn("bl") {
		fields.bl = valueBool(r.Bl)
	}
	if info.hasColumn("sb") {
		fields.sb = valueBool(r.Sb)
	}
	if info.hasColumn("nt") {
		fields.nt = valueBool(r.Nt)
	}
	if info.hasColumn("iv") {
		fields.iv = valueBool(r.Iv)
	}
	return fields
}

// resolvePointAddress 返回点位 104 公共地址与信息对象地址。
// 时序库不再单独落 tag_coa/tag_ioa：有查询关系库补齐逻辑时以关系库映射行为准，
// 映射缺失（如历史点位已删除）时回退解析 point_id；非法格式返回 0。
func resolvePointAddress(pointID string, mapping *model.IecDevicePointMapping) (uint32, uint32) {
	if mapping != nil {
		return uint32(mapping.Coa), uint32(mapping.Ioa)
	}
	_, coa, ioa, ok := util.ParsePointID(pointID)
	if !ok {
		return 0, 0
	}
	return coa, uint32(ioa)
}

// toPointRecord 把一条记录行转换为点位记录。
// mapping 为关系库映射行（含 coa/ioa），为 nil 时从 point_id 解析地址。
// mappingPtr 从按点位 ID 索引的映射表中取映射指针，不存在返回 nil。
func mappingPtr(mappings map[string]model.IecDevicePointMapping, pointID string) *model.IecDevicePointMapping {
	mapping, ok := mappings[pointID]
	if !ok {
		return nil
	}
	return &mapping
}

// mappingBindingHash 返回关系库当前映射的绑定指纹；映射缺失或为空时返回空串。
func mappingBindingHash(mapping *model.IecDevicePointMapping) string {
	if mapping == nil {
		return ""
	}
	return strings.TrimSpace(mapping.BindingHash)
}

func toPointRecord(row pointRecordRow, info pointTypeInfo, mapping *model.IecDevicePointMapping) *iecscope.PointRecord {
	coa, ioa := resolvePointAddress(row.PointID, mapping)
	record := &iecscope.PointRecord{
		Ts:                  formatMicroTime(row.Ts),
		PointId:             row.PointID,
		StationId:           row.StationID,
		LinkId:              row.LinkID,
		DeviceId:            row.DeviceID,
		PointType:           info.pointType,
		Asdu:                valueString(row.Asdu),
		AsduTypeId:          valueInt32(row.AsduTypeID),
		Cot:                 valueInt32(row.Cot),
		BodyTime:            valueString(row.BodyTime),
		Coa:                 coa,
		Ioa:                 ioa,
		BusinessType:        row.BusinessType,
		RelationBindingHash: mappingBindingHash(mapping),
		TsdbBindingHash:     row.BindingHash,
	}
	bodyRaw := valueString(row.BodyRaw)
	fillRecordBody(record, row, info, parseRecordDerived(bodyRaw))
	record.BodyRaw = bodyRaw
	return record
}

// fillRecordBody 按点位类型装配类型专属信息体。
//
// 原始字段取自落库列，派生字段取自 body_raw 或同名派生列：
// qdsDesc、qdpDesc、nva、st/cd、bsi、gc/cl1/cl2/cl3、gs/sl1/sl2/sl3/sie/srd、res1~res4
// 不参与查询层计算，ieccaller 推送时已经算好并写进 body，这里直接复用，查询层不重算。
func fillRecordBody(record *iecscope.PointRecord, row pointRecordRow, info pointTypeInfo, derived recordDerived) {
	ioa := record.GetIoa()
	bodyTime := valueString(row.BodyTime)
	switch info.dataType {
	case asdutype.SinglePoint:
		q := row.qds(info)
		record.Body = &iecscope.PointRecord_SinglePoint{SinglePoint: &iecscope.SinglePointInfo{
			Ioa: ioa, Value: valueBool(row.IoaValue),
			Qds: q.qds, QdsDesc: derived.qdsDesc,
			Ov: q.ov, Bl: q.bl, Sb: q.sb, Nt: q.nt, Iv: q.iv, Time: bodyTime,
		}}
	case asdutype.DoublePoint:
		q := row.qds(info)
		record.Body = &iecscope.PointRecord_DoublePoint{DoublePoint: &iecscope.DoublePointInfo{
			Ioa: ioa, Value: valueUint32(row.IoaValue),
			Qds: q.qds, QdsDesc: derived.qdsDesc,
			Ov: q.ov, Bl: q.bl, Sb: q.sb, Nt: q.nt, Iv: q.iv, Time: bodyTime,
		}}
	case asdutype.MeasuredValueScaled:
		q := row.qds(info)
		record.Body = &iecscope.PointRecord_MeasuredScaled{MeasuredScaled: &iecscope.MeasuredValueScaledInfo{
			Ioa: ioa, Value: valueInt32(row.IoaValue),
			Qds: q.qds, QdsDesc: derived.qdsDesc,
			Ov: q.ov, Bl: q.bl, Sb: q.sb, Nt: q.nt, Iv: q.iv, Time: bodyTime,
		}}
	case asdutype.MeasuredValueNormal:
		q := row.qds(info)
		record.Body = &iecscope.PointRecord_MeasuredNormal{MeasuredNormal: &iecscope.MeasuredValueNormalInfo{
			Ioa: ioa, Value: valueInt32(row.IoaValue), Nva: derived.nva,
			Qds: q.qds, QdsDesc: derived.qdsDesc,
			Ov: q.ov, Bl: q.bl, Sb: q.sb, Nt: q.nt, Iv: q.iv, Time: bodyTime,
		}}
	case asdutype.StepPosition:
		q := row.qds(info)
		record.Body = &iecscope.PointRecord_StepPosition{StepPosition: &iecscope.StepPositionInfo{
			Ioa: ioa,
			Value: &iecscope.StepPosition{
				Val:          valueInt32(row.IoaValue),
				HasTransient: valueBool(row.HasTransient),
			},
			Qds: q.qds, QdsDesc: derived.qdsDesc,
			Ov: q.ov, Bl: q.bl, Sb: q.sb, Nt: q.nt, Iv: q.iv, Time: bodyTime,
		}}
	case asdutype.BitString32:
		q := row.qds(info)
		bsi := valueString(row.Bsi)
		if bsi == "" {
			bsi = derived.bsi
		}
		record.Body = &iecscope.PointRecord_BitString32{BitString32: &iecscope.BitString32Info{
			Ioa: ioa, Value: valueUint32(row.IoaValue), Bsi: bsi,
			Qds: q.qds, QdsDesc: derived.qdsDesc,
			Ov: q.ov, Bl: q.bl, Sb: q.sb, Nt: q.nt, Iv: q.iv, Time: bodyTime,
		}}
	case asdutype.MeasuredValueFloat:
		q := row.qds(info)
		record.Body = &iecscope.PointRecord_MeasuredFloat{MeasuredFloat: &iecscope.MeasuredValueFloatInfo{
			Ioa: ioa, Value: float32(valueFloat(row.IoaValue)),
			Qds: q.qds, QdsDesc: derived.qdsDesc,
			Ov: q.ov, Bl: q.bl, Sb: q.sb, Nt: q.nt, Iv: q.iv, Time: bodyTime,
		}}
	case asdutype.IntegratedTotals:
		record.Body = &iecscope.PointRecord_Counter{Counter: &iecscope.BinaryCounterReadingInfo{
			Ioa: ioa,
			Value: &iecscope.BinaryCounterReading{
				CounterReading: valueInt32(row.CounterReading),
				SeqNumber:      valueUint32(row.SeqNumber),
				HasCarry:       valueBool(row.HasCarry),
				IsAdjusted:     valueBool(row.IsAdjusted),
				IsInvalid:      valueBool(row.IsInvalid),
			},
			Time: bodyTime,
		}}
	case asdutype.EventOfProtectionEquipment:
		q := row.qdp(info)
		record.Body = &iecscope.PointRecord_ProtectionEvent{ProtectionEvent: &iecscope.EventOfProtectionEquipmentInfo{
			Ioa: ioa, Event: valueUint32(row.Event),
			Qdp: q.qdp, QdpDesc: derived.qdpDesc,
			Ei: q.ei, Bl: q.bl, Sb: q.sb, Nt: q.nt, Iv: q.iv,
			Msec: valueUint32(row.Msec), Time: bodyTime,
		}}
	case asdutype.PackedStartEventsOfProtectionEquipment:
		q := row.qdp(info)
		record.Body = &iecscope.PointRecord_PackedStartEvent{PackedStartEvent: &iecscope.PackedStartEventsOfProtectionEquipmentInfo{
			Ioa: ioa, Event: valueUint32(row.Event),
			Gs: boolFieldOr(row.Gs, derived.gs), Sl1: boolFieldOr(row.Sl1, derived.sl1),
			Sl2: boolFieldOr(row.Sl2, derived.sl2), Sl3: boolFieldOr(row.Sl3, derived.sl3),
			Sie: boolFieldOr(row.Sie, derived.sie), Srd: boolFieldOr(row.Srd, derived.srd),
			Res1: boolFieldOr(row.Res1, derived.res1), Res2: boolFieldOr(row.Res2, derived.res2),
			Qdp: q.qdp, QdpDesc: derived.qdpDesc,
			Ei: q.ei, Bl: q.bl, Sb: q.sb, Nt: q.nt, Iv: q.iv,
			Msec: valueUint32(row.Msec), Time: bodyTime,
		}}
	case asdutype.PackedOutputCircuitInfo:
		q := row.qdp(info)
		record.Body = &iecscope.PointRecord_PackedOutputCircuit{PackedOutputCircuit: &iecscope.PackedOutputCircuitInfo{
			Ioa: ioa, Oci: valueUint32(row.Oci),
			Gc: boolFieldOr(row.Gc, derived.gc), Cl1: boolFieldOr(row.Cl1, derived.cl1),
			Cl2: boolFieldOr(row.Cl2, derived.cl2), Cl3: boolFieldOr(row.Cl3, derived.cl3),
			Res1: boolFieldOr(row.Res1, derived.res1), Res2: boolFieldOr(row.Res2, derived.res2),
			Res3: boolFieldOr(row.Res3, derived.res3), Res4: boolFieldOr(row.Res4, derived.res4),
			Qdp: q.qdp, QdpDesc: derived.qdpDesc,
			Ei: q.ei, Bl: q.bl, Sb: q.sb, Nt: q.nt, Iv: q.iv,
			Msec: valueUint32(row.Msec), Time: bodyTime,
		}}
	case asdutype.PackedSinglePointWithSCD:
		q := row.qds(info)
		st := valueString(row.St)
		if st == "" {
			st = derived.st
		}
		cd := valueString(row.Cd)
		if cd == "" {
			cd = derived.cd
		}
		record.Body = &iecscope.PointRecord_PackedSinglePoint{PackedSinglePoint: &iecscope.PackedSinglePointWithSCDInfo{
			Ioa: ioa, Scd: valueUint32(row.Scd), St: st, Cd: cd,
			Qds: q.qds, QdsDesc: derived.qdsDesc,
			Ov: q.ov, Bl: q.bl, Sb: q.sb, Nt: q.nt, Iv: q.iv,
		}}
	}
}
