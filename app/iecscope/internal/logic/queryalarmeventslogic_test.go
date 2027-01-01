package logic

import (
	"context"
	"strings"
	"testing"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"
	"zero-service/model"

	"github.com/doug-martin/goqu/v9"
)

// TestQueryAlarmEventsValidations 校验告警查询在访问数据库前完成参数校验。
func TestQueryAlarmEventsValidations(t *testing.T) {
	ctx := context.Background()
	svcCtx := &svc.ServiceContext{}
	l := NewQueryAlarmEventsLogic(ctx, svcCtx)

	if _, err := l.QueryAlarmEvents(&iecscope.QueryAlarmEventsReq{}); err == nil {
		t.Fatal("缺少起止时间应返回错误")
	}
	if _, err := l.QueryAlarmEvents(&iecscope.QueryAlarmEventsReq{
		StartTime: "2026-12-30 00:00:00",
		EndTime:   "2026-12-31 00:00:00",
		PageSize:  maxRecordsPageSize + 1,
	}); err == nil {
		t.Fatal("pageSize 超上限应返回错误")
	}
	if _, err := l.QueryAlarmEvents(&iecscope.QueryAlarmEventsReq{
		StartTime: "2026-12-30 00:00:00",
		EndTime:   "2026-12-31 00:00:00",
		PageToken: "invalid",
	}); err == nil {
		t.Fatal("非法 pageToken 应返回错误")
	}
	if _, err := l.QueryAlarmEvents(&iecscope.QueryAlarmEventsReq{
		StartTime: "2026-12-30 00:00:00",
		EndTime:   "2026-12-31 00:00:00",
		MsgIds:    make([]string, maxAlarmMsgIDs+1),
	}); err == nil {
		t.Fatal("msgIds 超上限应返回错误")
	}
}

// TestAlarmDeviceID 校验设备 ID 优先取关系库映射，映射缺失时回退时序库 tag。
func TestAlarmDeviceID(t *testing.T) {
	if got := alarmDeviceID("tag-device", nil); got != "tag-device" {
		t.Fatalf("nil mapping deviceID = %q, want tag-device", got)
	}
	if got := alarmDeviceID("tag-device", &model.IecDevicePointMapping{DeviceId: " mapping-device "}); got != " mapping-device " {
		t.Fatalf("mapping deviceID = %q, want mapping-device", got)
	}
	if got := alarmDeviceID("tag-device", &model.IecDevicePointMapping{}); got != "tag-device" {
		t.Fatalf("empty mapping deviceID = %q, want tag-device", got)
	}
}
func TestAlarmInvalidRule(t *testing.T) {
	for _, rule := range []string{"humidity high", "a.b", strings.Repeat("a", 65)} {
		if err := validateAlarmRule(&iecscope.QueryAlarmEventsReq{RuleCode: rule}); err == nil {
			t.Fatalf("invalid rule accepted: %q", rule)
		}
	}
}

func TestAlarmRuleCursor(t *testing.T) {
	a := alarmEventRow{BindingHash: "b" + strings.Repeat("1", 50), RuleCode: "humidity_high"}
	want := recordCursor{Ts: 123456, BindingHash: a.BindingHash, RuleCode: a.RuleCode}
	token, err := marshalRecordCursor(want)
	if err != nil {
		t.Fatal(err)
	}
	got, err := decodeRecordCursor(token)
	if err != nil || got != want {
		t.Fatalf("cursor=%+v err=%v", got, err)
	}
	for desc, op := range map[bool]string{false: ">", true: "<"} {
		sql, _, err := goqu.From(alarmStable).Where(alarmKeysetWhere(got, desc)).ToSQL()
		if err != nil || !strings.Contains(sql, `"rule_code" `+op+` 'humidity_high'`) || !strings.Contains(sql, `"tag_binding_hash" =`) {
			t.Fatalf("desc=%v sql=%s err=%v", desc, sql, err)
		}
	}
}
