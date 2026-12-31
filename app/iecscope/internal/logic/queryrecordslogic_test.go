package logic

import (
	"context"
	"strings"
	"testing"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"
	"zero-service/common/iec104/util"

	"github.com/doug-martin/goqu/v9"
)

// newTestRecordsLogic 构造不带 DB 的逻辑实例：本文件只覆盖访问数据库之前的参数校验。
func newTestRecordsLogic() *QueryRecordsLogic {
	return NewQueryRecordsLogic(context.Background(), &svc.ServiceContext{})
}

// TestQueryRecordsRejectsInvalidPointType 校验类型必填且 UNSPECIFIED/UNKNOWN 被拒绝：
// UNSPECIFIED 表示未指定，UNKNOWN 没有主值列，均无法定位查询口径。
func TestQueryRecordsRejectsInvalidPointType(t *testing.T) {
	cases := []PointType{
		PointType_POINT_TYPE_UNSPECIFIED,
		PointType_POINT_TYPE_UNKNOWN,
		PointType(99),
	}
	for _, pointType := range cases {
		_, err := newTestRecordsLogic().QueryRecords(&iecscope.QueryRecordsReq{
			PointType: pointType,
			PointIds:  []string{"h1_1_1"},
			StartTime: "2026-12-01 00:00:00",
			EndTime:   "2026-12-01 01:00:00",
		})
		if err == nil {
			t.Fatalf("pointType=%v 应返回参数错误", pointType)
		}
	}
}

// TestQueryRecordsRequiresTimeRangeWithoutPoints 校验不指定点位时必须带起止时间，
// 避免对整张超表做无界扫描。
func TestQueryRecordsRequiresTimeRangeWithoutPoints(t *testing.T) {
	cases := [][2]string{
		{"", ""},
		{"2026-12-01 00:00:00", ""},
		{"", "2026-12-01 01:00:00"},
	}
	for _, tc := range cases {
		_, err := newTestRecordsLogic().QueryRecords(&iecscope.QueryRecordsReq{
			PointType: PointType_POINT_TYPE_MEASURED_FLOAT,
			StartTime: tc[0],
			EndTime:   tc[1],
		})
		if err == nil {
			t.Fatalf("startTime=%q endTime=%q 应返回参数缺失错误", tc[0], tc[1])
		}
	}
}

// TestQueryRecordsRejectsBadPointIDs 校验点位数量上限与 ID 格式。
func TestQueryRecordsRejectsBadPointIDs(t *testing.T) {
	tooMany := make([]string, maxRecordsPointIDs+1)
	for i := range tooMany {
		tooMany[i] = "h1_1_1"
	}
	if _, err := normalizeRecordPointIDs(tooMany); err == nil {
		t.Fatal("超过点位上限应返回参数错误")
	}
	if _, err := normalizeRecordPointIDs([]string{"not-a-point-id"}); err == nil {
		t.Fatal("非法点位 ID 应返回参数错误")
	}

	ids, err := normalizeRecordPointIDs([]string{"h1_1_1", "h1_1_1", " h1_1_2 "})
	if err != nil {
		t.Fatalf("normalizeRecordPointIDs: %v", err)
	}
	if len(ids) != 2 || ids[1] != "h1_1_2" {
		t.Fatalf("去重/去空格结果 = %v", ids)
	}
}

// TestBuildRecordValueFilterRejectsUnsupported 校验主值过滤的类型限制与参数冲突。
func TestBuildRecordValueFilterRejectsUnsupported(t *testing.T) {
	floatInfo := pointTypeInfoByType[PointType_POINT_TYPE_MEASURED_FLOAT]
	singleInfo := pointTypeInfoByType[PointType_POINT_TYPE_SINGLE_POINT]
	doubleInfo := pointTypeInfoByType[PointType_POINT_TYPE_DOUBLE_POINT]
	bitStringInfo := pointTypeInfoByType[PointType_POINT_TYPE_BIT_STRING32]

	yes := true
	zero := 0.0
	ten := 10.0
	doubleStates := []uint32{1, 2}
	doubleOutOfRange := []uint32{4}
	cases := []struct {
		name   string
		info   pointTypeInfo
		filter *iecscope.ValueFilter
	}{
		{"bool 用在非单点", floatInfo, &iecscope.ValueFilter{BoolValue: &yes}},
		{"双点值用在非双点", singleInfo, &iecscope.ValueFilter{DoublePointValues: doubleStates}},
		{"双点值越界", doubleInfo, &iecscope.ValueFilter{DoublePointValues: doubleOutOfRange}},
		{"区间用在比特串", bitStringInfo, &iecscope.ValueFilter{Range: &iecscope.ValueRange{MinValue: &zero}}},
		{"区间用在单点遥信", singleInfo, &iecscope.ValueFilter{Range: &iecscope.ValueRange{MinValue: &zero}}},
		{"区间用在双点遥信", doubleInfo, &iecscope.ValueFilter{Range: &iecscope.ValueRange{MinValue: &zero}}},
		{"bool 与区间同时出现", singleInfo, &iecscope.ValueFilter{BoolValue: &yes, Range: &iecscope.ValueRange{MinValue: &zero}}},
		{"bool 与双点值同时出现", singleInfo, &iecscope.ValueFilter{BoolValue: &yes, DoublePointValues: doubleStates}},
		{"区间与双点值同时出现", doubleInfo, &iecscope.ValueFilter{Range: &iecscope.ValueRange{MinValue: &zero}, DoublePointValues: doubleStates}},
		{"区间没有边界", floatInfo, &iecscope.ValueFilter{Range: &iecscope.ValueRange{}}},
		{"下界大于上界", floatInfo, &iecscope.ValueFilter{Range: &iecscope.ValueRange{MinValue: &ten, MaxValue: &zero}}},
	}
	for _, tc := range cases {
		if _, err := buildRecordValueFilter(tc.info, tc.filter); err == nil {
			t.Fatalf("%s 应返回参数错误", tc.name)
		}
	}
}

// TestBuildRecordValueFilterBuildsSQL 校验开闭区间落到 SQL 的运算符。
func TestBuildRecordValueFilterBuildsSQL(t *testing.T) {
	info := pointTypeInfoByType[PointType_POINT_TYPE_MEASURED_SCALED]
	zero := 0.0
	ten := 10.0

	filter, err := buildRecordValueFilter(info, &iecscope.ValueFilter{
		Range: &iecscope.ValueRange{
			MinValue:     &zero,
			MinExclusive: true,
			MaxValue:     &ten,
		},
	})
	if err != nil {
		t.Fatalf("buildRecordValueFilter: %v", err)
	}
	sql, _, err := goqu.From(info.stable).Select(goqu.L("1")).Where(filter.rangeCond).ToSQL()
	if err != nil {
		t.Fatalf("ToSQL: %v", err)
	}
	if !strings.Contains(sql, `"ioa_value" > 0`) {
		t.Fatalf("下界应为开区间: %s", sql)
	}
	if !strings.Contains(sql, `"ioa_value" <= 10`) {
		t.Fatalf("上界应为闭区间: %s", sql)
	}
}

// TestBuildRecordValueFilterDoublePointSQL 校验双点遥信状态多选过滤落到主值列 IN。
func TestBuildRecordValueFilterDoublePointSQL(t *testing.T) {
	info := pointTypeInfoByType[PointType_POINT_TYPE_DOUBLE_POINT]

	filter, err := buildRecordValueFilter(info, &iecscope.ValueFilter{DoublePointValues: []uint32{1, 2}})
	if err != nil {
		t.Fatalf("buildRecordValueFilter: %v", err)
	}
	if len(filter.eqDoublePoints) != 2 {
		t.Fatalf("eqDoublePoints = %v", filter.eqDoublePoints)
	}
	sql, _, err := goqu.From(info.stable).Select(goqu.L("1")).
		Where(goqu.C(info.valueColumn).In(filter.eqDoublePoints)).ToSQL()
	if err != nil {
		t.Fatalf("ToSQL: %v", err)
	}
	if !strings.Contains(sql, `"ioa_value" IN (1, 2)`) {
		t.Fatalf("双点状态过滤 SQL 不符: %s", sql)
	}
}

// TestRecordKeysetWhereDirection 校验复合游标在正序/倒序下的比较方向。
func TestRecordKeysetWhereDirection(t *testing.T) {
	hash := util.BindingHash("h1_1_1", "__unassigned__", "__unassigned__")
	cursor := recordCursor{Ts: 1700000000000000, BindingHash: hash}

	ascSQL, _, err := goqu.From("iec_measured_value_float").Select(goqu.L("1")).
		Where(recordKeysetWhere(cursor, false)).ToSQL()
	if err != nil {
		t.Fatalf("ToSQL: %v", err)
	}
	if !strings.Contains(ascSQL, ">") || strings.Contains(ascSQL, "<") {
		t.Fatalf("正序应只出现大于比较: %s", ascSQL)
	}

	descSQL, _, err := goqu.From("iec_measured_value_float").Select(goqu.L("1")).
		Where(recordKeysetWhere(cursor, true)).ToSQL()
	if err != nil {
		t.Fatalf("ToSQL: %v", err)
	}
	if !strings.Contains(descSQL, "<") || strings.Contains(descSQL, ">") {
		t.Fatalf("倒序应只出现小于比较: %s", descSQL)
	}
}

// TestRecordCursorRoundTrip 校验游标编解码与残缺游标拒绝。
func TestRecordCursorRoundTrip(t *testing.T) {
	hash := util.BindingHash("h1_1_1", "__unassigned__", "__unassigned__")
	token, err := encodeRecordCursor(1700000000000000, hash)
	if err != nil {
		t.Fatalf("encodeRecordCursor: %v", err)
	}
	cursor, err := decodeRecordCursor(token)
	if err != nil {
		t.Fatalf("decodeRecordCursor: %v", err)
	}
	if cursor.Ts != 1700000000000000 || cursor.BindingHash != hash {
		t.Fatalf("游标 = %+v", cursor)
	}
	if _, err := decodeRecordCursor("not-a-token"); err == nil {
		t.Fatal("非法游标应返回分页错误")
	}
	badToken, err := encodeRecordCursor(0, hash)
	if err != nil {
		t.Fatalf("encodeRecordCursor: %v", err)
	}
	if _, err := decodeRecordCursor(badToken); err == nil {
		t.Fatal("缺少时间戳的游标应返回分页错误")
	}
}

// TestNormalizeRecordBindingHashes 校验绑定指纹过滤按规范编码校验、去重与去空格。
func TestNormalizeRecordBindingHashes(t *testing.T) {
	hash := util.BindingHash("h1_1_1", "device-1", "alarm")
	if hash == "" {
		t.Fatal("测试指纹生成失败")
	}
	got, err := normalizeRecordBindingHashes([]string{" " + hash + " ", hash, ""})
	if err != nil {
		t.Fatalf("normalizeRecordBindingHashes: %v", err)
	}
	if len(got) != 1 || got[0] != hash {
		t.Fatalf("去重/去空格结果 = %v", got)
	}
	if _, err := normalizeRecordBindingHashes([]string{"not-a-binding-hash"}); err == nil {
		t.Fatal("非法绑定指纹应返回参数错误")
	}
	tooMany := make([]string, maxRecordsBindingHashes+1)
	for i := range tooMany {
		tooMany[i] = hash
	}
	if _, err := normalizeRecordBindingHashes(tooMany); err == nil {
		t.Fatal("超过绑定指纹上限应返回参数错误")
	}
}

// TestNormalizeRecordCOTs 校验传送原因过滤的范围校验与去重。
func TestNormalizeRecordCOTs(t *testing.T) {
	got, err := normalizeRecordCOTs([]int32{3, 20, 3})
	if err != nil {
		t.Fatalf("normalizeRecordCOTs: %v", err)
	}
	if len(got) != 2 || got[0] != 3 || got[1] != 20 {
		t.Fatalf("去重结果 = %v", got)
	}
	if _, err := normalizeRecordCOTs([]int32{-1}); err == nil {
		t.Fatal("负数传送原因应返回参数错误")
	}
	if _, err := normalizeRecordCOTs([]int32{maxCOTValue + 1}); err == nil {
		t.Fatal("越界传送原因应返回参数错误")
	}
	tooMany := make([]int32, maxRecordCOTValues+1)
	if _, err := normalizeRecordCOTs(tooMany); err == nil {
		t.Fatal("超过数量上限应返回参数错误")
	}
}

// TestRecordCOTInSQL 校验传送原因多选落到 SQL 的 IN 条件。
func TestRecordCOTInSQL(t *testing.T) {
	sql, _, err := goqu.From("iec_measured_value_float").
		Select(goqu.L("1")).
		Where(goqu.C("cot").In([]int32{3, 20})).
		ToSQL()
	if err != nil {
		t.Fatalf("ToSQL: %v", err)
	}
	if !strings.Contains(sql, `"cot" IN (3, 20)`) {
		t.Fatalf("传送原因 IN 条件渲染异常: %s", sql)
	}
}

// TestNormalizeRecordDeviceIDs 校验设备过滤参数的去重、空值忽略与长度上限。
func TestNormalizeRecordDeviceIDs(t *testing.T) {
	ids, err := normalizeRecordDeviceIDs([]string{" device-1 ", "device-1", "", "__unassigned__"})
	if err != nil {
		t.Fatalf("normalizeRecordDeviceIDs: %v", err)
	}
	if len(ids) != 2 || ids[0] != "device-1" || ids[1] != "__unassigned__" {
		t.Fatalf("deviceIds 去重结果 = %v", ids)
	}
	if _, err := normalizeRecordDeviceIDs([]string{strings.Repeat("d", util.DeviceIDMaxBytes+1)}); err == nil {
		t.Fatal("超长 deviceId 应返回参数错误")
	}
	tooMany := make([]string, maxDeviceIDs+1)
	for i := range tooMany {
		tooMany[i] = "device-1"
	}
	if _, err := normalizeRecordDeviceIDs(tooMany); err == nil {
		t.Fatal("超过设备数量上限应返回参数错误")
	}
}

// TestNormalizeRecordLinkIDsAndBusinessTypes 校验链路/业务类型过滤的格式与去重。
func TestNormalizeRecordLinkIDsAndBusinessTypes(t *testing.T) {
	links, err := normalizeRecordLinkIDs([]string{" h1jaznsxoz9hrdxfpc8i ", "h1jaznsxoz9hrdxfpc8i", ""})
	if err != nil {
		t.Fatalf("normalizeRecordLinkIDs: %v", err)
	}
	if len(links) != 1 || links[0] != "h1jaznsxoz9hrdxfpc8i" {
		t.Fatalf("linkIds 去重结果 = %v", links)
	}
	if _, err := normalizeRecordLinkIDs([]string{"bad link"}); err == nil {
		t.Fatal("非法 linkId 应返回参数错误")
	}

	types, err := normalizeRecordBusinessTypes([]string{"telemetry", "telemetry", " alarm "})
	if err != nil {
		t.Fatalf("normalizeRecordBusinessTypes: %v", err)
	}
	if len(types) != 2 || types[0] != "telemetry" || types[1] != "alarm" {
		t.Fatalf("businessTypes 去重结果 = %v", types)
	}
	tooMany := make([]string, maxBusinessTypes+1)
	if _, err := normalizeRecordBusinessTypes(tooMany); err == nil {
		t.Fatal("超过业务类型数量上限应返回参数错误")
	}
}
