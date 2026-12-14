package logic

import (
	"strings"
	"testing"
	"time"

	"zero-service/app/iecscope/iecscope"

	"github.com/doug-martin/goqu/v9"
)

// TestBuildPointStatsKeysetHavingUsesAggregateExpressions 防止回归：
// TDengine 的 HAVING 不支持引用 SELECT 别名（data_count / last_ts），
// 必须直接使用 COUNT(*) / LAST(ts) 聚合表达式。
func TestBuildPointStatsKeysetHavingUsesAggregateExpressions(t *testing.T) {
	lastTs := time.Date(2026, 12, 10, 12, 0, 0, 0, time.Local)
	cases := []struct {
		name    string
		order   iecscope.PointStatsOrder
		want    []string
		notWant []string
	}{
		{
			name:    "数据量倒序",
			order:   iecscope.PointStatsOrder_POINT_STATS_ORDER_DATA_COUNT_DESC,
			want:    []string{"COUNT(*) < 157", "COUNT(*) = 157", "tag_point_id"},
			notWant: []string{"data_count"},
		},
		{
			name:    "最近上报升序",
			order:   iecscope.PointStatsOrder_POINT_STATS_ORDER_LAST_TS_ASC,
			want:    []string{"LAST(ts) >", "LAST(ts) =", "tag_point_id"},
			notWant: []string{"last_ts", "data_count"},
		},
		{
			name:    "最近上报倒序",
			order:   iecscope.PointStatsOrder_POINT_STATS_ORDER_LAST_TS_DESC,
			want:    []string{"LAST(ts) <", "LAST(ts) =", "tag_point_id"},
			notWant: []string{"last_ts", "data_count"},
		},
	}

	cursor := pointStatsCursor{
		DataCount: 157,
		LastTs:    lastTs.UnixMicro(),
		PointID:   "tenant_1_2002",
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

// TestBuildPointStatsHavingWithLastTsBefore 验证断流过滤与 keyset HAVING 是 AND 关系，
// 且 SQL 子句顺序符合 WHERE → GROUP BY → HAVING → ORDER BY → LIMIT。
func TestBuildPointStatsHavingWithLastTsBefore(t *testing.T) {
	cursor := pointStatsCursor{
		Order:     iecscope.PointStatsOrder_POINT_STATS_ORDER_DATA_COUNT_DESC,
		DataCount: 119,
		PointID:   "tenant_1_2002",
	}
	keyset := buildPointStatsKeysetHaving(cursor, cursor.Order)
	sql, _, err := goqu.From("iec_measured_value_float").
		Select(goqu.L("COUNT(*)").As("data_count")).
		Where(goqu.C("ts").Gte("2026-12-09 12:00:00")).
		GroupBy(goqu.L("TBNAME")).
		Having(keyset, goqu.L("LAST(ts) < ?", "2026-12-10 11:00:00")).
		Order(goqu.C("data_count").Desc(), goqu.C("tag_point_id").Asc()).
		Limit(201).
		ToSQL()
	if err != nil {
		t.Fatalf("渲染 SQL 失败: %v", err)
	}
	t.Logf("生成 SQL: %s", sql)
	if !strings.Contains(sql, "COUNT(*) < 119") || !strings.Contains(sql, "AND LAST(ts) < '2026-12-10 11:00:00'") {
		t.Fatalf("断流过滤与 keyset 条件未按 AND 组合:\n%s", sql)
	}
	assertClauseOrder(t, sql, "WHERE", "GROUP BY", "HAVING", "ORDER BY", "LIMIT")
}

// TestBuildPointStatsDefaultOrderKeyset 验证默认 point_id 升序使用 WHERE keyset。
func TestBuildPointStatsDefaultOrderKeyset(t *testing.T) {
	cursor := pointStatsCursor{PointID: "tenant_1_2002"}
	where := buildPointStatsKeysetWhere(cursor)
	if where == nil {
		t.Fatal("默认排序应生成 WHERE keyset 条件")
	}
	sql, _, err := goqu.From("iec_measured_value_float").
		Select(goqu.L("COUNT(*)").As("data_count")).
		Where(where).
		GroupBy(goqu.L("TBNAME")).
		Order(goqu.C("tag_point_id").Asc()).
		Limit(201).
		ToSQL()
	if err != nil {
		t.Fatalf("渲染 SQL 失败: %v", err)
	}
	t.Logf("生成 SQL: %s", sql)
	if !strings.Contains(sql, `"tag_point_id" > 'tenant_1_2002'`) {
		t.Fatalf("默认排序缺少 WHERE keyset:\n%s", sql)
	}
	if strings.Contains(sql, "HAVING") {
		t.Fatalf("默认排序不应生成 HAVING:\n%s", sql)
	}
	assertClauseOrder(t, sql, "WHERE", "GROUP BY", "ORDER BY", "LIMIT")
}

// TestParsePointStatsOrder 验证非法排序枚举被显式拒绝。
func TestParsePointStatsOrder(t *testing.T) {
	for _, order := range []iecscope.PointStatsOrder{
		iecscope.PointStatsOrder_POINT_STATS_ORDER_UNSPECIFIED,
		iecscope.PointStatsOrder_POINT_STATS_ORDER_DATA_COUNT_DESC,
		iecscope.PointStatsOrder_POINT_STATS_ORDER_LAST_TS_ASC,
		iecscope.PointStatsOrder_POINT_STATS_ORDER_LAST_TS_DESC,
	} {
		if _, err := parsePointStatsOrder(order); err != nil {
			t.Errorf("合法排序 %v 被拒绝: %v", order, err)
		}
	}
	for _, order := range []iecscope.PointStatsOrder{4, 99} {
		if _, err := parsePointStatsOrder(order); err == nil {
			t.Errorf("非法排序 %v 应被拒绝", order)
		}
	}
}

// TestDecodePointStatsCursorValidation 验证残缺/非法游标被拒绝，
// 避免退化成首页或产生重复、漏页。
func TestDecodePointStatsCursorValidation(t *testing.T) {
	lastTs := time.Date(2026, 12, 10, 12, 0, 0, 0, time.Local).UnixMicro()
	valid := []pointStatsCursor{
		{Order: iecscope.PointStatsOrder_POINT_STATS_ORDER_UNSPECIFIED, PointID: "h1_1_2002"},
		{Order: iecscope.PointStatsOrder_POINT_STATS_ORDER_DATA_COUNT_DESC, DataCount: 119, PointID: "h1_1_2002"},
		{Order: iecscope.PointStatsOrder_POINT_STATS_ORDER_LAST_TS_ASC, LastTs: lastTs, PointID: "h1_1_2002"},
		{Order: iecscope.PointStatsOrder_POINT_STATS_ORDER_LAST_TS_DESC, LastTs: lastTs, PointID: "h1_1_2002"},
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
		{Order: iecscope.PointStatsOrder_POINT_STATS_ORDER_UNSPECIFIED}, // 缺 point_id
		{Order: iecscope.PointStatsOrder_POINT_STATS_ORDER_DATA_COUNT_DESC, PointID: "h1_1_2002"},
		{Order: iecscope.PointStatsOrder_POINT_STATS_ORDER_LAST_TS_ASC, PointID: "h1_1_2002"},
		{Order: iecscope.PointStatsOrder_POINT_STATS_ORDER_LAST_TS_DESC, LastTs: 0, PointID: "h1_1_2002"},
		{Order: 9, PointID: "h1_1_2002"},
		{Order: iecscope.PointStatsOrder_POINT_STATS_ORDER_DATA_COUNT_DESC, DataCount: 1, PointID: "bad point id!"},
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

// assertClauseOrder 断言 SQL 子句按给定顺序出现。
func assertClauseOrder(t *testing.T, sql string, clauses ...string) {
	t.Helper()
	last := -1
	for _, clause := range clauses {
		idx := strings.Index(sql, clause)
		if idx < 0 {
			t.Fatalf("SQL 缺少子句 %q:\n%s", clause, sql)
		}
		if idx <= last {
			t.Fatalf("SQL 子句顺序错误，%q 出现在错误位置:\n%s", clause, sql)
		}
		last = idx
	}
}
