package logic

import (
	"context"
	"strings"
	"testing"
	"time"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"
)

func TestParseTimeParam(t *testing.T) {
	value, err := parseTimeParam("startTime", "2026-12-03 13:25:31")
	if err != nil {
		t.Fatalf("parseTimeParam() error = %v", err)
	}
	if value.IsZero() {
		t.Fatal("parseTimeParam() returned zero time")
	}
	if _, err := parseTimeParam("startTime", "2026/12/03"); err == nil {
		t.Fatal("parseTimeParam() error = nil for invalid format")
	}
	if value, err := parseTimeParam("startTime", ""); err != nil || !value.IsZero() {
		t.Fatalf("empty time = %v, %v; want zero, nil", value, err)
	}
}

func TestNormalizePageSize(t *testing.T) {
	if got, err := normalizePageSize(0, 200, 1000); err != nil || got != 200 {
		t.Fatalf("normalizePageSize(0) = %d, %v", got, err)
	}
	if _, err := normalizePageSize(-1, 200, 1000); err == nil {
		t.Fatal("normalizePageSize(-1) error = nil")
	}
	if _, err := normalizePageSize(1001, 200, 1000); err == nil {
		t.Fatal("normalizePageSize(1001) error = nil")
	}
}

func TestTokenRoundTrip(t *testing.T) {
	token := encodeToken("abc")
	value, err := decodeToken(token)
	if err != nil || value != "abc" {
		t.Fatalf("decodeToken() = %q, %v", value, err)
	}
	if _, err := decodeToken("not-base64!"); err == nil {
		t.Fatal("decodeToken() error = nil for invalid token")
	}

	timeToken := encodeTimeToken(1700000000000000)
	micro, err := decodeTimeToken(timeToken)
	if err != nil || micro != 1700000000000000 {
		t.Fatalf("decodeTimeToken() = %d, %v", micro, err)
	}

	offsetToken := encodeOffset(42)
	offset, err := decodeOffset(offsetToken)
	if err != nil || offset != 42 {
		t.Fatalf("decodeOffset() = %d, %v", offset, err)
	}
}

func TestParseScopeValidation(t *testing.T) {
	// 站点字符集与落库规则对齐（非空、≤64 字节），连字符、中文均合法可过滤。
	if _, err := parseScope(&iecscope.Scope{StationId: "330-KV 一号站"}); err != nil {
		t.Fatalf("parseScope(aligned station) error = %v, want nil", err)
	}
	if _, err := parseScope(&iecscope.Scope{StationId: strings.Repeat("a", 65)}); err == nil {
		t.Fatal("parseScope() error = nil for over-length station")
	}
	if _, err := parseScope(&iecscope.Scope{PointIds: []string{"bad point"}}); err == nil {
		t.Fatal("parseScope() error = nil for invalid point id")
	}
	if _, err := parseScope(&iecscope.Scope{}); err != nil {
		t.Fatalf("parseScope(empty) error = %v", err)
	}
	if _, err := parsePointType(iecscope.PointType(99)); err == nil {
		t.Fatal("parsePointType(unknown) error = nil")
	}
	if info, err := parsePointType(iecscope.PointType_POINT_TYPE_SINGLE_POINT); err != nil || info.stable == "" {
		t.Fatalf("parsePointType(single) = %+v, %v", info, err)
	}
	if types, err := typesFromList(nil); err != nil || len(types) != len(pointTypeInfos) {
		t.Fatalf("typesFromList(nil) = %d, %v", len(types), err)
	}
}

// TestPointTypeNumberingMatchesDataType 锁死 iecscope 枚举编号与消息体业务分类编号一致。
// 字典 point_type 的 value、ListTypeCh 的 point_type 与本服务请求参数是同一套编号，
// 任何人把枚举改回 +1 编号（UNSPECIFIED 占 0）都会在这里被拦下。
func TestPointTypeNumberingMatchesDataType(t *testing.T) {
	for _, info := range pointTypeInfos {
		if int(info.pointType) != int(info.dataType) {
			t.Fatalf("%s 枚举编号 %d 与消息体业务分类编号 %d 不一致",
				iecscope.PointType_name[int32(info.pointType)], info.pointType, info.dataType)
		}
	}
}

func TestParseEnergyGroup(t *testing.T) {
	if group, err := parseEnergyGroup(iecscope.EnergyGroup_ENERGY_GROUP_UNSPECIFIED); err != nil || group != iecscope.EnergyGroup_ENERGY_GROUP_NONE {
		t.Fatalf("parseEnergyGroup(UNSPECIFIED) = %v, %v", group, err)
	}
	if _, err := parseEnergyGroup(iecscope.EnergyGroup(99)); err == nil {
		t.Fatal("parseEnergyGroup(99) error = nil")
	}
}

func TestCountWindows(t *testing.T) {
	start := time.Date(2026, 12, 3, 0, 0, 0, 0, time.Local)
	// 保守口径：整除结果 +1，覆盖 start 落在窗口中间时的网格对齐多出的窗口。
	if got := countWindows(start, start.Add(time.Hour), time.Minute); got != 61 {
		t.Fatalf("countWindows(1h/1m) = %d, want 61", got)
	}
	if got := countWindows(start, start.Add(90*time.Second), time.Minute); got != 2 {
		t.Fatalf("countWindows(90s/1m) = %d, want 2", got)
	}
	if got := countWindows(start, start, time.Minute); got != 0 {
		t.Fatalf("countWindows(empty) = %d, want 0", got)
	}
}

// TestQueryConsumptionRequiresPointIDs 校验 POINT 分组必须带点位集合（无需数据库）。
func TestQueryConsumptionRequiresPointIDs(t *testing.T) {
	logic := NewQueryConsumptionLogic(context.Background(), &svc.ServiceContext{})
	if _, err := logic.QueryConsumption(&iecscope.QueryConsumptionReq{
		StartTime: "2026-12-03 00:00:00",
		EndTime:   "2026-12-04 00:00:00",
		Interval:  "1h",
		GroupBy:   iecscope.EnergyGroup_ENERGY_GROUP_POINT,
	}); err == nil {
		t.Fatal("QueryConsumption(POINT without pointIds) error = nil, want rejected")
	}
}

// TestQueryAnalogStatsRejectsNonAnalog 校验模拟量统计拒绝非模拟量点位类型（无需数据库）。
func TestQueryAnalogStatsRejectsNonAnalog(t *testing.T) {
	counter := iecscope.PointType_POINT_TYPE_COUNTER
	logic := NewQueryAnalogStatsLogic(context.Background(), &svc.ServiceContext{})
	if _, err := logic.QueryAnalogStats(&iecscope.QueryAnalogStatsReq{
		PointType: &counter,
		StartTime: "2026-12-03 00:00:00",
		EndTime:   "2026-12-04 00:00:00",
		Interval:  "1h",
	}); err == nil {
		t.Fatal("QueryAnalogStats(COUNTER) error = nil, want rejected")
	}
	if _, err := logic.QueryAnalogStats(&iecscope.QueryAnalogStatsReq{}); err == nil {
		t.Fatal("QueryAnalogStats(no pointType) error = nil, want rejected")
	}
}

func TestEnergyIntervalClause(t *testing.T) {
	if got := energyIntervalClause(24 * time.Hour); !strings.Contains(got, "16h") {
		t.Fatalf("energyIntervalClause(24h) = %q, want local midnight offset", got)
	}
	if got := energyIntervalClause(time.Hour); !strings.Contains(got, "INTERVAL(3600000000u)") {
		t.Fatalf("energyIntervalClause(1h) = %q", got)
	}
}

func TestApplyRawCursor(t *testing.T) {
	cursor := time.Date(2026, 12, 3, 12, 0, 0, 0, time.Local).UnixMicro()
	start, _ := applyRawCursor(time.Time{}, time.Time{}, cursor, false)
	if start.UnixMicro() != cursor+1 {
		t.Fatalf("asc start = %d, want %d", start.UnixMicro(), cursor+1)
	}
	_, end := applyRawCursor(time.Time{}, time.Time{}, cursor, true)
	if end.UnixMicro() != cursor-1 {
		t.Fatalf("desc end = %d, want %d", end.UnixMicro(), cursor-1)
	}
}
