package logic

import (
	"testing"

	"zero-service/app/iecscope/iecscope"
	"zero-service/facade/streamevent/streamevent"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// TestRecordBodyMatchesStreamEvent 校验 iecscope 的信息体与 streamevent 的同名 message 完全一致。
//
// 查询侧与推送侧承载的是同一份 104 信息体：原始字段来自落库列，
// 派生字段（qdsDesc/qdpDesc/nva/st/cd/bsi/gc/cl1/cl2/cl3）来自 body_raw。
// 两边 proto 各自维护，字段增删或改名必须同步，否则下游一套代码解析两种来源会出错。
func TestRecordBodyMatchesStreamEvent(t *testing.T) {
	cases := []struct {
		name   string
		local  proto.Message
		remote proto.Message
	}{
		{"SinglePointInfo", &iecscope.SinglePointInfo{}, &streamevent.SinglePointInfo{}},
		{"DoublePointInfo", &iecscope.DoublePointInfo{}, &streamevent.DoublePointInfo{}},
		{"MeasuredValueScaledInfo", &iecscope.MeasuredValueScaledInfo{}, &streamevent.MeasuredValueScaledInfo{}},
		{"MeasuredValueNormalInfo", &iecscope.MeasuredValueNormalInfo{}, &streamevent.MeasuredValueNormalInfo{}},
		{"StepPositionInfo", &iecscope.StepPositionInfo{}, &streamevent.StepPositionInfo{}},
		{"StepPosition", &iecscope.StepPosition{}, &streamevent.StepPosition{}},
		{"BitString32Info", &iecscope.BitString32Info{}, &streamevent.BitString32Info{}},
		{"MeasuredValueFloatInfo", &iecscope.MeasuredValueFloatInfo{}, &streamevent.MeasuredValueFloatInfo{}},
		{"BinaryCounterReadingInfo", &iecscope.BinaryCounterReadingInfo{}, &streamevent.BinaryCounterReadingInfo{}},
		{"BinaryCounterReading", &iecscope.BinaryCounterReading{}, &streamevent.BinaryCounterReading{}},
		{"EventOfProtectionEquipmentInfo", &iecscope.EventOfProtectionEquipmentInfo{}, &streamevent.EventOfProtectionEquipmentInfo{}},
		{"PackedStartEventsOfProtectionEquipmentInfo", &iecscope.PackedStartEventsOfProtectionEquipmentInfo{}, &streamevent.PackedStartEventsOfProtectionEquipmentInfo{}},
		{"PackedOutputCircuitInfo", &iecscope.PackedOutputCircuitInfo{}, &streamevent.PackedOutputCircuitInfo{}},
		{"PackedSinglePointWithSCDInfo", &iecscope.PackedSinglePointWithSCDInfo{}, &streamevent.PackedSinglePointWithSCDInfo{}},
	}
	for _, c := range cases {
		compareMessageFields(t, c.name, c.local.ProtoReflect().Descriptor(), c.remote.ProtoReflect().Descriptor())
	}
}

// TestRecordBodyOneofCoverage 校验 PointRecord 的 oneof 分支数量与点位类型一一对应。
func TestRecordBodyOneofCoverage(t *testing.T) {
	descriptor := (&iecscope.PointRecord{}).ProtoReflect().Descriptor()
	oneof := descriptor.Oneofs().ByName("body")
	if oneof == nil {
		t.Fatal("PointRecord 缺少 body oneof")
	}
	// 12 个命中类型 + 未识别（无 body）。
	if oneof.Fields().Len() != len(pointTypeInfoByType)-1 {
		t.Fatalf("body 分支数 = %d, 期望 %d", oneof.Fields().Len(), len(pointTypeInfoByType)-1)
	}
}

// compareMessageFields 逐字段比较两个 message 的结构定义。
func compareMessageFields(t *testing.T, name string, local, remote protoreflect.MessageDescriptor) {
	t.Helper()
	if local.Fields().Len() != remote.Fields().Len() {
		t.Fatalf("%s 字段数不一致：iecscope=%d streamevent=%d", name, local.Fields().Len(), remote.Fields().Len())
	}
	for i := 0; i < local.Fields().Len(); i++ {
		localField := local.Fields().Get(i)
		remoteField := remote.Fields().ByName(localField.Name())
		if remoteField == nil {
			t.Fatalf("%s.%s 在 streamevent 中不存在", name, localField.Name())
		}
		if localField.Number() != remoteField.Number() ||
			localField.JSONName() != remoteField.JSONName() ||
			localField.Kind() != remoteField.Kind() {
			t.Fatalf("%s.%s 定义不一致：iecscope=#%d(%s,%v) streamevent=#%d(%s,%v)",
				name, localField.Name(),
				localField.Number(), localField.JSONName(), localField.Kind(),
				remoteField.Number(), remoteField.JSONName(), remoteField.Kind())
		}
		if localField.Kind() == protoreflect.MessageKind {
			compareMessageFields(t, name+"."+string(localField.Name()), localField.Message(), remoteField.Message())
		}
	}
}
