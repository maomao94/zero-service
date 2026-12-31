package logic

import (
	"strings"
	"testing"
	"time"

	"zero-service/common/dbx"
)

// TestParseEndTimeParamInclusiveSecond 校验 endTime 整秒闭区间语义：
// 请求秒级 endTime 需覆盖该秒内全部微秒记录，不能截断到 .000000。
func TestParseEndTimeParamInclusiveSecond(t *testing.T) {
	start, err := parseStartTimeParam("startTime", "2026-12-31 23:59:59")
	if err != nil {
		t.Fatalf("parseStartTimeParam() error = %v", err)
	}
	if got := formatMicroTime(start); got != "2026-12-31 23:59:59" {
		t.Fatalf("startTime lower bound = %q, want 2026-12-31 23:59:59", got)
	}
	end, err := parseEndTimeParam("endTime", "2026-12-31 23:59:59")
	if err != nil {
		t.Fatalf("parseEndTimeParam() error = %v", err)
	}
	if got := formatMicroTime(end); got != "2026-12-31 23:59:59.999999" {
		t.Fatalf("endTime upper bound = %q, want 2026-12-31 23:59:59.999999", got)
	}
	if value, err := parseEndTimeParam("endTime", ""); err != nil || !value.IsZero() {
		t.Fatalf("empty endTime = %v, %v; want zero, nil", value, err)
	}
}

// TestApplyTimeRangeKeepsExactCursorPrecision 校验游标边界按微秒精确生效，
// 不允许再次扩展，否则倒序翻页会重复或串页。
func TestApplyTimeRangeKeepsExactCursorPrecision(t *testing.T) {
	db := dbx.NewGoqu(string(dbx.DatabaseTypeTAOS), nil)
	start, _ := parseTimeParam("startTime", "2026-12-31 00:00:00")
	end, _ := parseEndTimeParam("endTime", "2026-12-31 23:59:59")
	query := db.From("iec_single_point").Select("ts")
	sql, _, err := applyTimeRange(query, start, end).ToSQL()
	if err != nil {
		t.Fatalf("render sql: %v", err)
	}
	if !strings.Contains(sql, "2026-12-31 00:00:00") {
		t.Fatalf("sql missing start boundary: %s", sql)
	}
	if !strings.Contains(sql, "2026-12-31 23:59:59.999999") {
		t.Fatalf("sql missing inclusive second end boundary: %s", sql)
	}

	cursorEnd := time.Date(2026, 12, 31, 23, 59, 59, 123456000, end.Location())
	query = db.From("iec_single_point").Select("ts")
	sql, _, err = applyTimeRange(query, time.Time{}, cursorEnd).ToSQL()
	if err != nil {
		t.Fatalf("render cursor sql: %v", err)
	}
	if !strings.Contains(sql, "2026-12-31 23:59:59.123456") || strings.Contains(sql, ".999999") {
		t.Fatalf("cursor boundary should stay exact: %s", sql)
	}
}
