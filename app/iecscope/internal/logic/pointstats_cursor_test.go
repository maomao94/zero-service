package logic

import (
	"strings"
	"testing"
	"time"

	"zero-service/common/iec104/util"

	"github.com/doug-martin/goqu/v9"
)

// TestBuildPointStatsKeysetHavingUsesAggregateExpressions 防止回归：
// TDengine 的 HAVING 不支持引用 SELECT 别名（data_count / last_ts），
// 必须直接使用 COUNT(*) / LAST(ts) 聚合表达式；无数据行 last_ts 为 NULL，统一 COALESCE 为 0。
func TestBuildPointStatsKeysetHavingUsesAggregateExpressions(t *testing.T) {
	lastTs := time.Date(2026, 12, 10, 12, 0, 0, 0, time.Local)
	cases := []struct {
		name    string
		order   PointStatsOrder
		want    []string
		notWant []string
	}{
		{
			name:    "数据量倒序",
			order:   PointStatsOrder_POINT_STATS_ORDER_DATA_COUNT_DESC,
			want:    []string{"COUNT(*) < 157", "COUNT(*) = 157", "tag_point_id"},
			notWant: []string{"data_count"},
		},
		{
			name:    "最近上报升序",
			order:   PointStatsOrder_POINT_STATS_ORDER_LAST_TS_ASC,
			want:    []string{"LAST(ts) >", "LAST(ts) =", "tag_point_id"},
			notWant: []string{"last_ts", "data_count"},
		},
		{
			name:    "最近上报倒序",
			order:   PointStatsOrder_POINT_STATS_ORDER_LAST_TS_DESC,
			want:    []string{"COUNT(*) = 0", "LAST(ts) <", "LAST(ts) =", "tag_point_id"},
			notWant: []string{"last_ts", "data_count"},
		},
	}

	bh := util.BindingHash("tenant_1_2002", util.Unassigned, util.Unassigned)
	cursor := pointStatsCursor{
		DataCount:   157,
		LastTs:      lastTs.UnixMicro(),
		PointID:     "tenant_1_2002",
		BindingHash: bh,
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			expr := buildPointStatsKeysetHaving(cursor, tc.order)
			if expr == nil {
				t.Fatalf("期望生成 HAVING 条件，实际为 nil")
			}
			sql, _, err := goqu.From("iec_measured_value_float").
				Select(goqu.L("COUNT(*)").As("data_count"), goqu.L("LAST(ts)").As("last_ts")).
				GroupBy("tag_point_id").
				Having(expr).
				ToSQL()
			if err != nil {
				t.Fatalf("渲染 SQL 失败: %v", err)
			}
			havingIdx := strings.Index(sql, "HAVING")
			if havingIdx < 0 {
				t.Fatalf("SQL 缺少 HAVING 子句:\n%s", sql)
			}
			having := sql[havingIdx:]
			t.Logf("生成 SQL: %s", sql)
			for _, want := range tc.want {
				if !strings.Contains(having, want) {
					t.Errorf("HAVING 缺少 %q:\n%s", want, sql)
				}
			}
			for _, notWant := range tc.notWant {
				if strings.Contains(having, notWant) {
					t.Errorf("HAVING 不应包含别名 %q:\n%s", notWant, sql)
				}
			}
		})
	}
}

// TestBuildPointStatsKeysetHavingAllowsZeroSortKeys 验证无数据点位的 0 排序键游标不会丢失条件。
func TestBuildPointStatsKeysetHavingAllowsZeroSortKeys(t *testing.T) {
	cursor := pointStatsCursor{
		Order:       PointStatsOrder_POINT_STATS_ORDER_DATA_COUNT_DESC,
		PointID:     "tenant_1_2002",
		BindingHash: util.BindingHash("tenant_1_2002", util.Unassigned, util.Unassigned),
	}
	expr := buildPointStatsKeysetHaving(cursor, PointStatsOrder_POINT_STATS_ORDER_DATA_COUNT_DESC)
	if expr == nil {
		t.Fatal("dataCount=0 游标应生成 HAVING keyset 条件")
	}
	sql, _, err := goqu.From("iec_measured_value_float").
		Select(goqu.L("COUNT(*)").As("data_count")).
		GroupBy("tag_point_id").
		Having(expr).
		ToSQL()
	if err != nil {
		t.Fatalf("渲染 SQL 失败: %v", err)
	}
	if !strings.Contains(sql, "COUNT(*) < 0") || !strings.Contains(sql, "COUNT(*) = 0") {
		t.Fatalf("dataCount=0 keyset 条件不完整:\n%s", sql)
	}

	lastCursor := pointStatsCursor{
		Order:       PointStatsOrder_POINT_STATS_ORDER_LAST_TS_ASC,
		PointID:     "tenant_1_2002",
		BindingHash: util.BindingHash("tenant_1_2002", util.Unassigned, util.Unassigned),
	}
	lastExpr := buildPointStatsKeysetHaving(lastCursor, PointStatsOrder_POINT_STATS_ORDER_LAST_TS_ASC)
	if lastExpr == nil {
		t.Fatal("lastTs=0 游标应生成 HAVING keyset 条件")
	}
	sql, _, err = goqu.From("iec_measured_value_float").
		Select(goqu.L("COUNT(*)").As("data_count")).
		GroupBy("tag_point_id").
		Having(lastExpr).
		ToSQL()
	if err != nil {
		t.Fatalf("渲染 SQL 失败: %v", err)
	}
	if !strings.Contains(sql, "COUNT(*) = 0") || !strings.Contains(sql, "COUNT(*) > 0") || !strings.Contains(sql, "tag_point_id") {
		t.Fatalf("lastTs=0 keyset 条件不完整:\n%s", sql)
	}
}

// TestBuildPointStatsDefaultOrderKeyset 验证默认 point_id 升序使用 WHERE keyset。
func TestBuildPointStatsDefaultOrderKeyset(t *testing.T) {
	cursor := pointStatsCursor{PointID: "tenant_1_2002", BindingHash: util.BindingHash("tenant_1_2002", util.Unassigned, util.Unassigned)}
	where := buildPointStatsKeysetWhere(cursor)
	if where == nil {
		t.Fatal("默认排序应生成 WHERE keyset 条件")
	}
	sql, _, err := goqu.From("iec_measured_value_float").
		Select(goqu.L("COUNT(*)").As("data_count")).
		Where(where).
		GroupBy("tag_point_id").
		Order(goqu.C("tag_point_id").Asc()).
		Limit(201).
		ToSQL()
	if err != nil {
		t.Fatalf("渲染 SQL 失败: %v", err)
	}
	if !strings.Contains(sql, `"tag_point_id" > 'tenant_1_2002'`) {
		t.Fatalf("默认排序缺少 WHERE keyset:\n%s", sql)
	}
	if strings.Contains(sql, "HAVING") {
		t.Fatalf("默认排序不应生成 HAVING:\n%s", sql)
	}
}

// TestParsePointStatsOrder 验证非法排序枚举被显式拒绝。
func TestParsePointStatsOrder(t *testing.T) {
	for _, order := range []PointStatsOrder{
		PointStatsOrder_POINT_STATS_ORDER_UNSPECIFIED,
		PointStatsOrder_POINT_STATS_ORDER_DATA_COUNT_DESC,
		PointStatsOrder_POINT_STATS_ORDER_LAST_TS_ASC,
		PointStatsOrder_POINT_STATS_ORDER_LAST_TS_DESC,
	} {
		if _, err := parsePointStatsOrder(order); err != nil {
			t.Errorf("合法排序 %v 被拒绝: %v", order, err)
		}
	}
	for _, order := range []PointStatsOrder{4, 99} {
		if _, err := parsePointStatsOrder(order); err == nil {
			t.Errorf("非法排序 %v 应被拒绝", order)
		}
	}
}

// TestDecodePointStatsCursorValidation 验证残缺/非法游标被拒绝，
// 同时允许无数据点位的 dataCount=0 / lastTs=0 游标。
func TestDecodePointStatsCursorValidation(t *testing.T) {
	lastTs := time.Date(2026, 12, 10, 12, 0, 0, 0, time.Local).UnixMicro()
	validHash := util.BindingHash("h1_1_2002", util.Unassigned, util.Unassigned)
	valid := []pointStatsCursor{
		{Order: PointStatsOrder_POINT_STATS_ORDER_UNSPECIFIED, PointID: "h1_1_2002", BindingHash: validHash},
		{Order: PointStatsOrder_POINT_STATS_ORDER_DATA_COUNT_DESC, DataCount: 119, PointID: "h1_1_2002", BindingHash: validHash},
		{Order: PointStatsOrder_POINT_STATS_ORDER_DATA_COUNT_DESC, DataCount: 0, PointID: "h1_1_2002", BindingHash: validHash},
		{Order: PointStatsOrder_POINT_STATS_ORDER_LAST_TS_ASC, LastTs: lastTs, PointID: "h1_1_2002", BindingHash: validHash},
		{Order: PointStatsOrder_POINT_STATS_ORDER_LAST_TS_ASC, LastTs: 0, PointID: "h1_1_2002", BindingHash: validHash},
		{Order: PointStatsOrder_POINT_STATS_ORDER_LAST_TS_DESC, LastTs: 0, PointID: "h1_1_2002", BindingHash: validHash},
	}
	for _, cursor := range valid {
		token, err := encodePointStatsCursor(cursor)
		if err != nil {
			t.Fatalf("编码游标失败: %v", err)
		}
		if _, err := decodePointStatsCursor(token); err != nil {
			t.Errorf("合法游标被拒绝: %+v, err=%v", cursor, err)
		}
	}

	invalid := []pointStatsCursor{
		{Order: PointStatsOrder_POINT_STATS_ORDER_UNSPECIFIED},                       // 缺 point_id
		{Order: PointStatsOrder_POINT_STATS_ORDER_UNSPECIFIED, PointID: "h1_1_2002"}, // 缺 binding_hash
		{Order: PointStatsOrder_POINT_STATS_ORDER_DATA_COUNT_DESC, DataCount: -1, PointID: "h1_1_2002", BindingHash: validHash},
		{Order: PointStatsOrder_POINT_STATS_ORDER_LAST_TS_ASC, LastTs: -1, PointID: "h1_1_2002", BindingHash: validHash},
		{Order: 9, PointID: "h1_1_2002", BindingHash: validHash},
		{Order: PointStatsOrder_POINT_STATS_ORDER_DATA_COUNT_DESC, DataCount: 1, PointID: "bad point id!", BindingHash: validHash},
	}
	for _, cursor := range invalid {
		token, err := encodePointStatsCursor(cursor)
		if err != nil {
			t.Fatalf("编码游标失败: %v", err)
		}
		if _, err := decodePointStatsCursor(token); err == nil {
			t.Errorf("非法游标应被拒绝: %+v", cursor)
		}
	}
}
