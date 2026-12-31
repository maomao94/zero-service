package logic

import (
	"context"
	"strings"
	"testing"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"
	"zero-service/common/carbonx"
	"zero-service/common/iec104/util"
	"zero-service/model"

	"github.com/doug-martin/goqu/v9"
)

func newTestChangesLogic() *QueryChangesLogic {
	return NewQueryChangesLogic(context.Background(), &svc.ServiceContext{})
}

// TestQueryChangesRejectsUnsupportedPointType 校验变位查询仅接受离散状态类点位类型。
func TestQueryChangesRejectsUnsupportedPointType(t *testing.T) {
	cases := []PointType{
		PointType_POINT_TYPE_UNSPECIFIED,
		PointType_POINT_TYPE_UNKNOWN,
		PointType_POINT_TYPE_MEASURED_SCALED,
		PointType_POINT_TYPE_MEASURED_NORMAL,
		PointType_POINT_TYPE_MEASURED_FLOAT,
		PointType_POINT_TYPE_COUNTER,
		PointType_POINT_TYPE_PROTECTION_EVENT,
		PointType(99),
	}
	for _, pointType := range cases {
		_, err := newTestChangesLogic().QueryChanges(&iecscope.QueryChangesReq{
			PointType: pointType,
			StartTime: "2026-12-01 00:00:00",
			EndTime:   "2026-12-01 01:00:00",
		})
		if err == nil {
			t.Fatalf("pointType=%v 应返回参数错误", pointType)
		}
	}
}

// TestSupportsChangePointType 校验离散状态类型清单，避免新增类型时静默支持或遗漏。
func TestSupportsChangePointType(t *testing.T) {
	allowed := map[PointType]bool{
		PointType_POINT_TYPE_SINGLE_POINT:        true,
		PointType_POINT_TYPE_DOUBLE_POINT:        true,
		PointType_POINT_TYPE_STEP_POSITION:       true,
		PointType_POINT_TYPE_BIT_STRING32:        true,
		PointType_POINT_TYPE_PACKED_SINGLE_POINT: true,
	}
	for _, info := range pointTypeInfos {
		if got, want := supportsChangePointType(info.pointType), allowed[info.pointType]; got != want {
			t.Fatalf("pointType=%v: supportsChangePointType=%v, want %v", info.pointType, got, want)
		}
	}
}

// TestQueryChangesRequiresTimeRange 校验变位查询必须同时提供起止时间，避免整表无界扫描。
func TestQueryChangesRequiresTimeRange(t *testing.T) {
	cases := [][2]string{
		{"", ""},
		{"2026-12-01 00:00:00", ""},
		{"", "2026-12-01 01:00:00"},
	}
	for _, tc := range cases {
		_, err := newTestChangesLogic().QueryChanges(&iecscope.QueryChangesReq{
			PointType: PointType_POINT_TYPE_SINGLE_POINT,
			StartTime: tc[0],
			EndTime:   tc[1],
		})
		if err == nil {
			t.Fatalf("startTime=%q endTime=%q 应返回参数缺失错误", tc[0], tc[1])
		}
	}
}

// TestChangeKeysetWhereSQL 校验翻页条件与排序方向一致，且第二排序键为 point_id。
func TestChangeKeysetWhereSQL(t *testing.T) {
	hash := util.BindingHash("h1_1_1001", "__unassigned__", "__unassigned__")
	cursor := recordCursor{Ts: 1764518520000000, BindingHash: hash}

	ascSQL, _, err := goqu.From("changes").Select(goqu.L("1")).
		Where(changeKeysetWhere(cursor, false)).ToSQL()
	if err != nil {
		t.Fatalf("asc ToSQL: %v", err)
	}
	if !strings.Contains(ascSQL, `"ts" >`) || !strings.Contains(ascSQL, `"binding_hash" >`) {
		t.Fatalf("升序游标 SQL 不符合预期: %s", ascSQL)
	}

	descSQL, _, err := goqu.From("changes").Select(goqu.L("1")).
		Where(changeKeysetWhere(cursor, true)).ToSQL()
	if err != nil {
		t.Fatalf("desc ToSQL: %v", err)
	}
	if !strings.Contains(descSQL, `"ts" <`) || !strings.Contains(descSQL, `"binding_hash" <`) {
		t.Fatalf("降序游标 SQL 不符合预期: %s", descSQL)
	}
}

// TestToPointChange 校验布尔主值转换、时间格式化与值类型透传。
func TestToPointChange(t *testing.T) {
	info := pointTypeInfoByType[PointType_POINT_TYPE_SINGLE_POINT]
	ts, err := carbonx.ParseDateTime("2026-12-01 00:02:00")
	if err != nil {
		t.Fatalf("ParseDateTime: %v", err)
	}
	prevTs, err := carbonx.ParseDateTime("2026-12-01 00:01:00")
	if err != nil {
		t.Fatalf("ParseDateTime: %v", err)
	}
	row := changeRow{
		Ts:           ts,
		PrevTs:       prevTs,
		PointID:      "h1_1_1001",
		StationID:    "S1",
		LinkID:       "h1",
		DeviceID:     "D1",
		BusinessType: "telesignal",
		PointValue:   true,
		PrevValue:    false,
	}
	change := toPointChange(row, info, &model.IecDevicePointMapping{PointName: model.NullableString("开关"), Coa: 1, Ioa: 1001})
	if change.GetPointName() != "开关" || change.GetCoa() != 1 || change.GetIoa() != 1001 {
		t.Fatalf("变位元数据不符合预期: %+v", change)
	}
	if change.GetPrevValue() != 0 || change.GetValue() != 1 {
		t.Fatalf("布尔主值转换为 0/1 失败: prev=%v value=%v", change.GetPrevValue(), change.GetValue())
	}
	if change.GetValueType() != int32(PointValueType_POINT_VALUE_TYPE_BOOL) {
		t.Fatalf("valueType=%v, want BOOL", change.GetValueType())
	}
	if !strings.HasPrefix(change.GetTs(), "2026-12-01 00:02:00") ||
		!strings.HasPrefix(change.GetPrevTs(), "2026-12-01 00:01:00") {
		t.Fatalf("时间格式化不符合预期: ts=%q prevTs=%q", change.GetTs(), change.GetPrevTs())
	}
}
