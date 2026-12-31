package logic

import (
	"context"
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"
	"zero-service/common/dbx"
	"zero-service/common/iec104/util"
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
	timeToken := encodeTimeToken(1700000000000000)
	micro, err := decodeTimeToken(timeToken)
	if err != nil || micro != 1700000000000000 {
		t.Fatalf("decodeTimeToken() = %d, %v", micro, err)
	}

	offsetToken := dbx.EncodeIntCursor(42)
	offset, err := decodeOffset(offsetToken)
	if err != nil || offset != 42 {
		t.Fatalf("decodeOffset() = %d, %v", offset, err)
	}
	if _, err := decodeOffset(dbx.EncodeIntCursor(math.MaxInt32 + 1)); err == nil {
		t.Fatal("decodeOffset() error = nil for offset beyond int32")
	}
	if _, err := decodeOffset("not-base64!"); err == nil {
		t.Fatal("decodeOffset() error = nil for invalid token")
	}

	// 测试点位统计游标编解码（各种排序方式）
	validPointID := util.PointID("h123", 1, 1)
	validBindingHash := util.BindingHash(validPointID, util.Unassigned, util.Unassigned)
	testCases := []struct {
		name   string
		cursor pointStatsCursor
	}{
		{
			name: "default_point_id_order",
			cursor: pointStatsCursor{
				Order:       PointStatsOrder_POINT_STATS_ORDER_UNSPECIFIED,
				PointID:     validPointID,
				BindingHash: validBindingHash,
			},
		},
		{
			name: "data_count_desc_order",
			cursor: pointStatsCursor{
				Order:       PointStatsOrder_POINT_STATS_ORDER_DATA_COUNT_DESC,
				DataCount:   1000,
				PointID:     validPointID,
				BindingHash: validBindingHash,
			},
		},
		{
			name: "last_ts_asc_order",
			cursor: pointStatsCursor{
				Order:       PointStatsOrder_POINT_STATS_ORDER_LAST_TS_ASC,
				LastTs:      1700000000000000,
				PointID:     validPointID,
				BindingHash: validBindingHash,
			},
		},
		{
			name: "last_ts_desc_order",
			cursor: pointStatsCursor{
				Order:       PointStatsOrder_POINT_STATS_ORDER_LAST_TS_DESC,
				LastTs:      1700000000000000,
				PointID:     validPointID,
				BindingHash: validBindingHash,
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			token, err := encodePointStatsCursor(tc.cursor)
			if err != nil {
				t.Fatalf("encodePointStatsCursor() error = %v", err)
			}
			decoded, err := decodePointStatsCursor(token)
			if err != nil {
				t.Fatalf("decodePointStatsCursor() error = %v", err)
			}
			if decoded.Order != tc.cursor.Order {
				t.Errorf("Order = %v, want %v", decoded.Order, tc.cursor.Order)
			}
			if decoded.DataCount != tc.cursor.DataCount {
				t.Errorf("DataCount = %d, want %d", decoded.DataCount, tc.cursor.DataCount)
			}
			if decoded.LastTs != tc.cursor.LastTs {
				t.Errorf("LastTs = %d, want %d", decoded.LastTs, tc.cursor.LastTs)
			}
			if decoded.PointID != tc.cursor.PointID || decoded.BindingHash != tc.cursor.BindingHash {
				t.Errorf("cursor = %+v, want %+v", decoded, tc.cursor)
			}
		})
	}

	// 测试空游标（首页）
	emptyDecoded, err := decodePointStatsCursor("")
	if err != nil {
		t.Fatalf("decodePointStatsCursor(\"\") error = %v", err)
	}
	if emptyDecoded.PointID != "" {
		t.Errorf("empty cursor PointID = %s, want empty", emptyDecoded.PointID)
	}

	// 测试无效游标
	if _, err := decodePointStatsCursor("invalid-base64!"); err == nil {
		t.Error("decodePointStatsCursor(invalid) error = nil, want error")
	}

	// 测试非法 point_id 的游标
	invalidCursor := pointStatsCursor{
		Order:       PointStatsOrder_POINT_STATS_ORDER_UNSPECIFIED,
		PointID:     "invalid point id",
		BindingHash: validBindingHash,
	}
	invalidToken, _ := encodePointStatsCursor(invalidCursor)
	if _, err := decodePointStatsCursor(invalidToken); err == nil {
		t.Error("decodePointStatsCursor(invalid point_id) error = nil, want error")
	}
}

func TestParseScopeValidation(t *testing.T) {
	// 站点字符集与落库规则对齐（非空、≤64 字节），连字符、中文均合法可过滤。
	if _, err := parseScope(&iecscope.Scope{StationId: "330-KV 一号站"}); err != nil {
		t.Fatalf("parseScope(aligned station) error = %v, want nil", err)
	}
	filter, err := parseScope(&iecscope.Scope{
		DeviceIds:     []string{" device-1 ", "device-1", "device-2"},
		BusinessTypes: []string{"telemetry", " telemetry ", "alarm"},
	})
	if err != nil {
		t.Fatalf("parseScope(device/business) error = %v", err)
	}
	if len(filter.deviceIDs) != 2 || filter.deviceIDs[0] != "device-1" || filter.deviceIDs[1] != "device-2" {
		t.Fatalf("deviceIDs = %#v (期望去空格并去重)", filter.deviceIDs)
	}
	if len(filter.businessTypes) != 2 || filter.businessTypes[0] != "telemetry" || filter.businessTypes[1] != "alarm" {
		t.Fatalf("businessTypes = %#v", filter.businessTypes)
	}
	if _, err := parseScope(&iecscope.Scope{DeviceIds: []string{strings.Repeat("d", 65)}}); err == nil {
		t.Fatal("parseScope() error = nil for over-length device id")
	}
	if _, err := parseScope(&iecscope.Scope{BusinessTypes: []string{strings.Repeat("b", 65)}}); err == nil {
		t.Fatal("parseScope() error = nil for over-length business type")
	}
	if _, err := parseScope(&iecscope.Scope{StationId: strings.Repeat("a", 65)}); err == nil {
		t.Fatal("parseScope() error = nil for over-length station")
	}
	if _, err := parseScope(&iecscope.Scope{PointIds: []string{"bad point"}}); err == nil {
		t.Fatal("parseScope() error = nil for invalid point id")
	}
	firstPoint := util.PointID("h123", 1, 1)
	secondPoint := util.PointID("h123", 1, 2)
	deduped, err := parseScope(&iecscope.Scope{PointIds: []string{firstPoint, " " + firstPoint + " ", secondPoint}})
	if err != nil {
		t.Fatalf("parseScope(duplicate point ids) error = %v", err)
	}
	if len(deduped.pointIDs) != 2 || deduped.pointIDs[0] != firstPoint || deduped.pointIDs[1] != secondPoint {
		t.Fatalf("pointIDs = %#v, want deduplicated order", deduped.pointIDs)
	}
	hash := util.BindingHash(firstPoint, util.Unassigned, util.Unassigned)
	filterWithHash, err := parseScope(&iecscope.Scope{BindingHashes: []string{" " + hash + " ", hash, ""}})
	if err != nil {
		t.Fatalf("parseScope(binding hashes) error = %v", err)
	}
	if len(filterWithHash.bindingHashes) != 1 || filterWithHash.bindingHashes[0] != hash {
		t.Fatalf("bindingHashes = %#v, want [%s]", filterWithHash.bindingHashes, hash)
	}
	if !filterWithHash.hasRangeFilter() {
		t.Fatal("仅绑定指纹过滤应识别为范围条件")
	}
	if _, err := parseScope(&iecscope.Scope{BindingHashes: []string{"not-a-binding-hash"}}); err == nil {
		t.Fatal("parseScope() error = nil for invalid binding hash")
	}
	tooManyHashes := make([]string, maxBindingHashes+1)
	for i := range tooManyHashes {
		tooManyHashes[i] = hash
	}
	if _, err := parseScope(&iecscope.Scope{BindingHashes: tooManyHashes}); err == nil {
		t.Fatal("parseScope() error = nil for too many binding hashes")
	}
	if _, err := parseScope(&iecscope.Scope{}); err != nil {
		t.Fatalf("parseScope(empty) error = %v", err)
	}
	if _, err := parsePointType(PointType(99)); err == nil {
		t.Fatal("parsePointType(unknown) error = nil")
	}
	if _, err := parsePointType(PointType_POINT_TYPE_UNSPECIFIED); err == nil {
		t.Fatal("parsePointType(unspecified) error = nil")
	}
	if info, err := parsePointType(PointType_POINT_TYPE_SINGLE_POINT); err != nil || info.stable == "" {
		t.Fatalf("parsePointType(single) = %+v, %v", info, err)
	}
	if types, err := typesFromList(nil); err != nil || len(types) != len(pointTypeInfos) {
		t.Fatalf("typesFromList(nil) = %d, %v", len(types), err)
	}
}

// TestPointTypeNumberingMatchesDataType 锁死 iecscope 枚举编号与消息体业务分类编号一致。
// 字典 point_type 的 value、ListTypeCh 的 point_type 与本服务请求参数是同一套编号：
// 0 固定为 UNSPECIFIED 未指定，有效业务分类从 1 开始。
func TestPointTypeNumberingMatchesDataType(t *testing.T) {
	if PointType_POINT_TYPE_UNSPECIFIED != 0 {
		t.Fatalf("UNSPECIFIED = %d, want 0", PointType_POINT_TYPE_UNSPECIFIED)
	}
	if PointType_POINT_TYPE_SINGLE_POINT != 1 {
		t.Fatalf("SINGLE_POINT = %d, want 1", PointType_POINT_TYPE_SINGLE_POINT)
	}
	for _, info := range pointTypeInfos {
		if int(info.pointType) != int(info.dataType) {
			t.Fatalf("%s 枚举编号 %d 与消息体业务分类编号 %d 不一致",
				PointType_name[int32(info.pointType)], info.pointType, info.dataType)
		}
	}
}

func TestParseEnergyGroup(t *testing.T) {
	if group, err := parseEnergyGroup(EnergyGroup_ENERGY_GROUP_UNSPECIFIED); err != nil || group != EnergyGroup_ENERGY_GROUP_NONE {
		t.Fatalf("parseEnergyGroup(UNSPECIFIED) = %v, %v", group, err)
	}
	if _, err := parseEnergyGroup(EnergyGroup(99)); err == nil {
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

func TestCountWindowsForGranularity(t *testing.T) {
	shanghai := shanghaiLoc
	cases := []struct {
		name        string
		start       time.Time
		end         time.Time
		granularity TimeGranularity
		want        int
	}{
		{
			name:        "hour",
			start:       time.Date(2026, 12, 3, 10, 0, 0, 0, shanghai),
			end:         time.Date(2026, 12, 3, 12, 0, 0, 0, shanghai),
			granularity: TimeGranularity_TIME_GRANULARITY_HOUR,
			want:        3,
		},
		{
			name:        "day",
			start:       time.Date(2026, 12, 3, 10, 0, 0, 0, shanghai),
			end:         time.Date(2026, 12, 5, 10, 0, 0, 0, shanghai),
			granularity: TimeGranularity_TIME_GRANULARITY_DAY,
			want:        3,
		},
		{
			name:        "month across year boundary",
			start:       time.Date(2026, 11, 15, 0, 0, 0, 0, shanghai),
			end:         time.Date(2027, 1, 10, 0, 0, 0, 0, shanghai),
			granularity: TimeGranularity_TIME_GRANULARITY_MONTH,
			want:        3,
		},
		{
			name:        "month same month",
			start:       time.Date(2026, 12, 3, 10, 0, 0, 0, shanghai),
			end:         time.Date(2026, 12, 4, 12, 0, 0, 0, shanghai),
			granularity: TimeGranularity_TIME_GRANULARITY_MONTH,
			want:        1,
		},
		{
			name:        "year across multiple years",
			start:       time.Date(2024, 6, 1, 0, 0, 0, 0, shanghai),
			end:         time.Date(2026, 3, 1, 0, 0, 0, 0, shanghai),
			granularity: TimeGranularity_TIME_GRANULARITY_YEAR,
			want:        3,
		},
		{
			name:        "empty range",
			start:       time.Date(2026, 12, 3, 10, 0, 0, 0, shanghai),
			end:         time.Date(2026, 12, 3, 10, 0, 0, 0, shanghai),
			granularity: TimeGranularity_TIME_GRANULARITY_MONTH,
			want:        0,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := countWindowsForGranularity(tc.start, tc.end, tc.granularity); got != tc.want {
				t.Fatalf("countWindowsForGranularity() = %d, want %d", got, tc.want)
			}
		})
	}
}

// TestQueryConsumptionRequiresPointIDs 校验 POINT 分组必须带点位集合（无需数据库）。
func TestQueryConsumptionRequiresPointIDs(t *testing.T) {
	logic := NewQueryConsumptionLogic(context.Background(), &svc.ServiceContext{})
	if _, err := logic.QueryConsumption(&iecscope.QueryConsumptionReq{
		StartTime: "2026-12-03 00:00:00",
		EndTime:   "2026-12-04 00:00:00",
		Interval:  "1h",
		GroupBy:   EnergyGroup_ENERGY_GROUP_POINT,
	}); err == nil {
		t.Fatal("QueryConsumption(POINT without pointIds) error = nil, want rejected")
	}
}

// TestAggregateStatsRejectPointIDs 校验聚合级统计拒收非法 point_ids（无需数据库）。
func TestAggregateStatsRejectPointIDs(t *testing.T) {
	badPointIDs := []string{"not-a-valid-point-id"}
	consumption := NewQueryConsumptionLogic(context.Background(), &svc.ServiceContext{})
	if _, err := consumption.QueryConsumption(&iecscope.QueryConsumptionReq{
		Scope:     &iecscope.Scope{PointIds: badPointIDs},
		StartTime: "2026-12-03 00:00:00",
		EndTime:   "2026-12-04 00:00:00",
		Interval:  "1h",
	}); err == nil {
		t.Fatal("QueryConsumption(bad pointIds) error = nil, want rejected")
	}
	analog := NewQueryAnalogStatsLogic(context.Background(), &svc.ServiceContext{})
	pointType := PointType_POINT_TYPE_MEASURED_FLOAT
	if _, err := analog.QueryAnalogStats(&iecscope.QueryAnalogStatsReq{
		Scope:     &iecscope.Scope{PointIds: badPointIDs},
		PointType: pointType,
		StartTime: "2026-12-03 00:00:00",
		EndTime:   "2026-12-04 00:00:00",
		Interval:  "1h",
	}); err == nil {
		t.Fatal("QueryAnalogStats(bad pointIds) error = nil, want rejected")
	}
}

// TestQueryAnalogStatsRejectsNonAnalog 校验模拟量统计拒绝非模拟量点位类型（无需数据库）。
func TestQueryAnalogStatsRejectsNonAnalog(t *testing.T) {
	counter := PointType_POINT_TYPE_COUNTER
	logic := NewQueryAnalogStatsLogic(context.Background(), &svc.ServiceContext{})
	if _, err := logic.QueryAnalogStats(&iecscope.QueryAnalogStatsReq{
		PointType: counter,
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
	if got := energyIntervalClause(24 * time.Hour); got != "INTERVAL(1d)" {
		t.Fatalf("energyIntervalClause(24h) = %q, want INTERVAL(1d)", got)
	}
	if got := energyIntervalClause(7 * 24 * time.Hour); got != "INTERVAL(7d)" {
		t.Fatalf("energyIntervalClause(7d) = %q, want INTERVAL(7d)", got)
	}
	if got := energyIntervalClause(30 * 24 * time.Hour); got != "INTERVAL(30d)" {
		t.Fatalf("energyIntervalClause(30d) = %q, want INTERVAL(30d)", got)
	}
	if got := energyIntervalClause(time.Hour); !strings.Contains(got, "INTERVAL(3600000000u)") {
		t.Fatalf("energyIntervalClause(1h) = %q", got)
	}
	if got := energyIntervalClause(6 * time.Hour); got != "INTERVAL(21600000000u, 14400000000u)" {
		t.Fatalf("energyIntervalClause(6h) = %q, want INTERVAL(21600000000u, 14400000000u)", got)
	}
	if got := energyIntervalClause(12 * time.Hour); got != "INTERVAL(43200000000u, 14400000000u)" {
		t.Fatalf("energyIntervalClause(12h) = %q, want INTERVAL(43200000000u, 14400000000u)", got)
	}
}

func TestValidateStatsInterval(t *testing.T) {
	for _, interval := range []time.Duration{time.Minute, 24 * time.Hour, 7 * 24 * time.Hour, 30 * 24 * time.Hour} {
		if err := validateStatsInterval(interval); err != nil {
			t.Fatalf("validateStatsInterval(%v) error = %v, want nil", interval, err)
		}
	}
	if err := validateStatsInterval(30 * time.Second); err == nil {
		t.Fatal("validateStatsInterval(30s) error = nil, want rejected")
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

func TestApplyWindowCursorDescKeepsPreviousWindow(t *testing.T) {
	cursor := time.Date(2026, 12, 3, 12, 0, 0, 0, time.Local).UnixMicro()
	// 倒序翻页时上一页最后一个窗口 start=12:00 已完整返回，
	// 下一页应取 <12:00 的数据，而不是直接跳到 <11:00。
	_, end := applyWindowCursor(time.Time{}, time.Time{}, cursor, time.Hour, true)
	want := cursor - 1
	if end.UnixMicro() != want {
		t.Fatalf("desc window end = %d, want %d", end.UnixMicro(), want)
	}
	start, _ := applyWindowCursor(time.Time{}, time.Time{}, cursor, time.Hour, false)
	if start.UnixMicro() != cursor+time.Hour.Microseconds() {
		t.Fatalf("asc window start = %d, want %d", start.UnixMicro(), cursor+time.Hour.Microseconds())
	}
}

// TestQueryPointAnalogStatsScopeFilter 校验点位级模拟量统计支持范围过滤：
// point_ids 为空时至少需要一个站点/链路/设备/业务类型条件。
func TestQueryPointAnalogStatsScopeFilter(t *testing.T) {
	logic := NewQueryPointAnalogStatsLogic(context.Background(), &svc.ServiceContext{})
	base := func(scope *iecscope.Scope) *iecscope.QueryPointAnalogStatsReq {
		return &iecscope.QueryPointAnalogStatsReq{
			Scope:     scope,
			PointType: PointType_POINT_TYPE_MEASURED_FLOAT,
			StartTime: "2026-12-03 00:00:00",
			EndTime:   "2026-12-04 00:00:00",
			Interval:  "1h",
		}
	}
	if _, err := logic.QueryPointAnalogStats(base(&iecscope.Scope{})); err == nil {
		t.Fatal("空 scope 应返回参数缺失错误")
	}
	tooMany := make([]string, maxPointIDs+1)
	for i := range tooMany {
		tooMany[i] = fmt.Sprintf("h1_1_%d", i+1)
	}
	if _, err := logic.QueryPointAnalogStats(base(&iecscope.Scope{PointIds: tooMany})); err == nil {
		t.Fatal("pointIds 超过上限应返回参数错误")
	}
	filter, err := parseScope(&iecscope.Scope{StationId: "S1"})
	if err != nil {
		t.Fatalf("parseScope: %v", err)
	}
	if !filter.hasRangeFilter() {
		t.Fatal("station 过滤应被识别为范围条件")
	}
	onlyPointIDs, err := parseScope(&iecscope.Scope{PointIds: []string{"h1_1_1"}})
	if err != nil {
		t.Fatalf("parseScope: %v", err)
	}
	if onlyPointIDs.hasRangeFilter() {
		t.Fatal("只有 pointIds 不应识别为范围条件")
	}
}
