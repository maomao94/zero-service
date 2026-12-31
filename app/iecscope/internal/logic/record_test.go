package logic

import (
	"testing"
	"time"

	"zero-service/app/iecscope/iecscope"
	"zero-service/common/iec104/util"
	"zero-service/model"
)

// newRecordRow 构造一条测试记录行，只填用例关心的列。
func newRecordRow(pointID string) pointRecordRow {
	return pointRecordRow{
		PointID:      pointID,
		StationID:    "330KV",
		LinkID:       "h1h52i5nxbw9yhfa3m90",
		DeviceID:     "device_123",
		BusinessType: "normal",
		BindingHash:  util.BindingHash(pointID, "device_123", "normal"),
		Ts:           time.Date(2026, 12, 10, 10, 30, 0, 123456000, time.Local),
		Asdu:         "M_SP_NA_1",
		AsduTypeID:   int32(1),
		Cot:          int32(3),
		BodyTime:     "2026-12-10 10:30:00.123456",
	}
}

// TestFillRecordBodySinglePoint 校验单点遥信按 QDS 口径装配。
func TestFillRecordBodySinglePoint(t *testing.T) {
	row := newRecordRow("h1h52i5nxbw9yhfa3m90_1_2001")
	row.IoaValue = true
	row.Qds = int64(160)
	row.Sb = true
	row.Iv = true
	row.BodyRaw = `{"ioa":2001,"value":true,"qds":160,"qdsDesc":"QDS(10100000)[Substituted|Invalid]"}`

	record := toPointRecord(row, pointTypeInfoByType[PointType_POINT_TYPE_SINGLE_POINT], nil)
	body, ok := record.GetBody().(*iecscope.PointRecord_SinglePoint)
	if !ok {
		t.Fatalf("body type = %T, want SinglePoint", record.GetBody())
	}
	if !body.SinglePoint.GetValue() {
		t.Fatal("value = false, want true")
	}
	if body.SinglePoint.GetQds() != 160 || !body.SinglePoint.GetSb() || !body.SinglePoint.GetIv() {
		t.Fatalf("quality = %+v, want qds=160 sb=true iv=true", body.SinglePoint)
	}
	if body.SinglePoint.GetQdsDesc() != "QDS(10100000)[Substituted|Invalid]" {
		t.Fatalf("qdsDesc = %q, want 取自 body_raw", body.SinglePoint.GetQdsDesc())
	}
	if body.SinglePoint.GetTime() != row.BodyTime {
		t.Fatalf("body time = %q, want %q", body.SinglePoint.GetTime(), row.BodyTime)
	}
}

// TestToPointRecordPrefersRelationAddress 校验关系库映射存在时以关系库 coa/ioa 为准，
// 即使与 point_id 中编码的地址不一致也按关系库输出（含 body.ioa），映射缺失才回退解析 point_id。
func TestToPointRecordPrefersRelationAddress(t *testing.T) {
	row := newRecordRow("h1h52i5nxbw9yhfa3m90_1_2001")
	row.IoaValue = true
	info := pointTypeInfoByType[PointType_POINT_TYPE_SINGLE_POINT]

	record := toPointRecord(row, info, &model.IecDevicePointMapping{Coa: 2, Ioa: 3002})
	if record.GetCoa() != 2 || record.GetIoa() != 3002 {
		t.Fatalf("record address = (%d, %d), want (2, 3002)", record.GetCoa(), record.GetIoa())
	}
	body, ok := record.GetBody().(*iecscope.PointRecord_SinglePoint)
	if !ok {
		t.Fatalf("body type = %T, want SinglePoint", record.GetBody())
	}
	if body.SinglePoint.GetIoa() != 3002 {
		t.Fatalf("body ioa = %d, want 3002", body.SinglePoint.GetIoa())
	}

	fallback := toPointRecord(row, info, nil)
	if fallback.GetCoa() != 1 || fallback.GetIoa() != 2001 {
		t.Fatalf("fallback address = (%d, %d), want (1, 2001)", fallback.GetCoa(), fallback.GetIoa())
	}
}

// TestFillRecordBodyCounter 校验累计量没有 QDS，品质位在 value 内。// TestFillRecordBodyCounter 校验累计量没有 QDS，品质位在 value 内。
func TestFillRecordBodyCounter(t *testing.T) {
	row := newRecordRow("h1h52i5nxbw9yhfa3m90_1_5001")
	row.CounterReading = int64(1000)
	row.SeqNumber = int64(5)
	row.HasCarry = true
	row.IsAdjusted = true
	row.IsInvalid = false

	record := toPointRecord(row, pointTypeInfoByType[PointType_POINT_TYPE_COUNTER], nil)
	body, ok := record.GetBody().(*iecscope.PointRecord_Counter)
	if !ok {
		t.Fatalf("body type = %T, want Counter", record.GetBody())
	}
	value := body.Counter.GetValue()
	if value.GetCounterReading() != 1000 || value.GetSeqNumber() != 5 {
		t.Fatalf("counter value = %+v, want reading=1000 seq=5", value)
	}
	if !value.GetHasCarry() || !value.GetIsAdjusted() || value.GetIsInvalid() {
		t.Fatalf("counter flags = %+v, want carry=true adjusted=true invalid=false", value)
	}
}

// TestFillRecordBodyProtectionEvent 校验保护事件按 QDP 口径装配，ei 不丢。
func TestFillRecordBodyProtectionEvent(t *testing.T) {
	row := newRecordRow("h1h52i5nxbw9yhfa3m90_1_6001")
	row.Event = int64(2)
	row.Qdp = int64(145)
	row.Ei = true
	row.Bl = true
	row.Iv = true
	row.Msec = int64(500)
	row.BodyRaw = `{"event":2,"qdp":145,"qdpDesc":"QDP(10010001)[Blocked|Invalid]","ei":false}`

	info := pointTypeInfoByType[PointType_POINT_TYPE_PROTECTION_EVENT]
	record := toPointRecord(row, info, nil)
	body, ok := record.GetBody().(*iecscope.PointRecord_ProtectionEvent)
	if !ok {
		t.Fatalf("body type = %T, want ProtectionEvent", record.GetBody())
	}
	if body.ProtectionEvent.GetEvent() != 2 || body.ProtectionEvent.GetMsec() != 500 {
		t.Fatalf("event = %+v, want event=2 msec=500", body.ProtectionEvent)
	}
	if !body.ProtectionEvent.GetEi() || !body.ProtectionEvent.GetBl() || !body.ProtectionEvent.GetIv() {
		t.Fatalf("qdp flags = %+v, want ei/bl/iv 全为 true", body.ProtectionEvent)
	}
	if body.ProtectionEvent.GetQdp() != 145 || body.ProtectionEvent.GetQdpDesc() == "" {
		t.Fatalf("qdp = %d desc=%q, want 145 且 desc 取自 body_raw",
			body.ProtectionEvent.GetQdp(), body.ProtectionEvent.GetQdpDesc())
	}
}

// TestFillRecordBodyPackedOutputCircuit 校验输出电路返回 oci 及解析位（含保留位）。
func TestFillRecordBodyPackedOutputCircuit(t *testing.T) {
	row := newRecordRow("h1h52i5nxbw9yhfa3m90_1_6003")
	row.Oci = int64(10) // 8 | 2 -> cl3 + cl1
	row.Gc = false
	row.Cl1 = true
	row.Cl2 = false
	row.Cl3 = true
	row.Res1 = false
	row.Res2 = true
	row.Res3 = false
	row.Res4 = true
	row.BodyRaw = `{"oci":10,"gc":false,"cl1":true,"cl2":false,"cl3":true,"res1":false,"res2":true,"res3":false,"res4":true,"qdp":0,"qdpDesc":"QDP(00000000)[]"}`

	info := pointTypeInfoByType[PointType_POINT_TYPE_PACKED_OUTPUT_CIRCUIT]
	record := toPointRecord(row, info, nil)
	body, ok := record.GetBody().(*iecscope.PointRecord_PackedOutputCircuit)
	if !ok {
		t.Fatalf("body type = %T, want PackedOutputCircuit", record.GetBody())
	}
	if body.PackedOutputCircuit.GetOci() != 10 {
		t.Fatalf("oci = %d, want 10", body.PackedOutputCircuit.GetOci())
	}
	if !body.PackedOutputCircuit.GetCl1() || body.PackedOutputCircuit.GetCl2() || !body.PackedOutputCircuit.GetCl3() {
		t.Fatalf("phase = cl1:%v cl2:%v cl3:%v, want true/false/true",
			body.PackedOutputCircuit.GetCl1(), body.PackedOutputCircuit.GetCl2(), body.PackedOutputCircuit.GetCl3())
	}
	if body.PackedOutputCircuit.GetRes1() || !body.PackedOutputCircuit.GetRes2() ||
		body.PackedOutputCircuit.GetRes3() || !body.PackedOutputCircuit.GetRes4() {
		t.Fatalf("reserve = res1:%v res2:%v res3:%v res4:%v, want false/true/false/true",
			body.PackedOutputCircuit.GetRes1(), body.PackedOutputCircuit.GetRes2(),
			body.PackedOutputCircuit.GetRes3(), body.PackedOutputCircuit.GetRes4())
	}
}

// TestFillRecordBodyPackedStartEvent 校验成组启动事件返回 event 及逐位展开字段。
func TestFillRecordBodyPackedStartEvent(t *testing.T) {
	row := newRecordRow("h1h52i5nxbw9yhfa3m90_1_6002")
	row.Event = int64(5) // 4 | 1 -> sl2 + gs
	row.Gs = true
	row.Sl1 = false
	row.Sl2 = true
	row.Sl3 = false
	row.Sie = false
	row.Srd = false
	row.Res1 = false
	row.Res2 = true
	row.BodyRaw = `{"event":5,"gs":true,"sl1":false,"sl2":true,"sl3":false,"sie":false,"srd":false,"res1":false,"res2":true,"qdp":0,"qdpDesc":"QDP(00000000)[]"}`

	info := pointTypeInfoByType[PointType_POINT_TYPE_PACKED_START_EVENT]
	record := toPointRecord(row, info, nil)
	body, ok := record.GetBody().(*iecscope.PointRecord_PackedStartEvent)
	if !ok {
		t.Fatalf("body type = %T, want PackedStartEvent", record.GetBody())
	}
	if body.PackedStartEvent.GetEvent() != 5 || !body.PackedStartEvent.GetGs() ||
		body.PackedStartEvent.GetSl1() || !body.PackedStartEvent.GetSl2() ||
		body.PackedStartEvent.GetSl3() || body.PackedStartEvent.GetSie() || body.PackedStartEvent.GetSrd() {
		t.Fatalf("start event = %+v, want event=5 gs/sl2=true 其余 false", body.PackedStartEvent)
	}
	if body.PackedStartEvent.GetRes1() || !body.PackedStartEvent.GetRes2() {
		t.Fatalf("reserve = res1:%v res2:%v, want false/true",
			body.PackedStartEvent.GetRes1(), body.PackedStartEvent.GetRes2())
	}
}

// TestFillRecordBodyPackedSinglePoint 校验成组单点返回落库的 scd 与派生的 st/cd。
func TestFillRecordBodyPackedSinglePoint(t *testing.T) {
	row := newRecordRow("h1h52i5nxbw9yhfa3m90_1_7001")
	row.Scd = int64(0x00FF00F0)
	row.BodyRaw = `{"scd":16711920,"st":"0000000011110000","cd":"0000000011111111","qds":0,"qdsDesc":"QDS(00000000)[QDSGood]"}`

	info := pointTypeInfoByType[PointType_POINT_TYPE_PACKED_SINGLE_POINT]
	record := toPointRecord(row, info, nil)
	body, ok := record.GetBody().(*iecscope.PointRecord_PackedSinglePoint)
	if !ok {
		t.Fatalf("body type = %T, want PackedSinglePoint", record.GetBody())
	}
	if body.PackedSinglePoint.GetScd() != 0x00FF00F0 {
		t.Fatalf("scd = %#x, want 0x00FF00F0", body.PackedSinglePoint.GetScd())
	}
	if body.PackedSinglePoint.GetSt() != "0000000011110000" || body.PackedSinglePoint.GetCd() != "0000000011111111" {
		t.Fatalf("st/cd 应取自 body_raw: %q/%q", body.PackedSinglePoint.GetSt(), body.PackedSinglePoint.GetCd())
	}
}

// TestFillRecordBodyMeasuredNormal 校验归一化值只返回原始值，不做换算。
func TestFillRecordBodyMeasuredNormal(t *testing.T) {
	row := newRecordRow("h1h52i5nxbw9yhfa3m90_1_4001")
	row.IoaValue = int64(16384)
	row.BodyRaw = `{"ioa":4001,"value":16384,"nva":0.5,"qds":0,"qdsDesc":"QDS(00000000)[QDSGood]"}`

	info := pointTypeInfoByType[PointType_POINT_TYPE_MEASURED_NORMAL]
	record := toPointRecord(row, info, nil)
	body, ok := record.GetBody().(*iecscope.PointRecord_MeasuredNormal)
	if !ok {
		t.Fatalf("body type = %T, want MeasuredNormal", record.GetBody())
	}
	if body.MeasuredNormal.GetValue() != 16384 || body.MeasuredNormal.GetNva() != 0.5 {
		t.Fatalf("normal = %+v, want value=16384 nva=0.5（nva 取自 body_raw）", body.MeasuredNormal)
	}
}

// TestFillRecordBodyStepPosition 校验步位置保留 hasTransient。
func TestFillRecordBodyStepPosition(t *testing.T) {
	row := newRecordRow("h1h52i5nxbw9yhfa3m90_1_3001")
	row.IoaValue = int64(-64)
	row.HasTransient = true

	info := pointTypeInfoByType[PointType_POINT_TYPE_STEP_POSITION]
	record := toPointRecord(row, info, nil)
	body, ok := record.GetBody().(*iecscope.PointRecord_StepPosition)
	if !ok {
		t.Fatalf("body type = %T, want StepPosition", record.GetBody())
	}
	if body.StepPosition.GetValue().GetVal() != -64 || !body.StepPosition.GetValue().GetHasTransient() {
		t.Fatalf("step = %+v, want val=-64 hasTransient=true", body.StepPosition.GetValue())
	}
}

// TestFillRecordBodyUnknown 校验未识别类型不装配 body。
func TestFillRecordBodyUnknown(t *testing.T) {
	record := toPointRecord(newRecordRow("h1h52i5nxbw9yhfa3m90_1_9001"), pointTypeInfoByType[PointType_POINT_TYPE_UNKNOWN], nil)
	if record.GetBody() != nil {
		t.Fatalf("body = %T, want nil", record.GetBody())
	}
	if record.GetPointType() != PointType_POINT_TYPE_UNKNOWN {
		t.Fatalf("pointType = %v", record.GetPointType())
	}
}
