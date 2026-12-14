package logic

import (
	"context"
	"strings"
	"testing"

	"zero-service/app/iecscope/iecscope"
)

// TestSQLConsoleCatalog 验证 SQL 管理器的目录、详情与结果单元格契约。
// 只依赖 TDengine，关系库未配置时仍可运行。
func TestSQLConsoleCatalog(t *testing.T) {
	svcCtx := newIntegrationContext(t)
	ctx := context.Background()

	catalog, err := NewListTablesLogic(ctx, svcCtx).ListTables(&iecscope.ListTablesReq{})
	if err != nil {
		t.Fatalf("ListTables: %v", err)
	}
	if catalog.GetDatabase() != "iec104" {
		t.Fatalf("database = %q", catalog.GetDatabase())
	}
	if len(catalog.GetTables()) < 13 {
		t.Fatalf("超表数 = %d，期望至少 13", len(catalog.GetTables()))
	}
	for _, summary := range catalog.GetTables() {
		if summary.GetStable() == "" || summary.GetComment() == "" {
			t.Fatalf("超表摘要缺少名称或注释: %+v", summary)
		}
		if summary.GetColumnCount() == 0 || summary.GetTagCount() == 0 {
			t.Fatalf("超表 %s 列/标签数为 0", summary.GetStable())
		}
	}

	// 关键字命中表名与业务注释。
	filtered, err := NewListTablesLogic(ctx, svcCtx).ListTables(&iecscope.ListTablesReq{Keyword: "measured_float"})
	if err != nil || len(filtered.GetTables()) != 1 {
		t.Fatalf("按表名过滤失败: err=%v tables=%d", err, len(filtered.GetTables()))
	}
	byComment, err := NewListTablesLogic(ctx, svcCtx).ListTables(&iecscope.ListTablesReq{Keyword: "短浮点"})
	if err != nil || len(byComment.GetTables()) != 1 {
		t.Fatalf("按注释过滤失败: err=%v tables=%d", err, len(byComment.GetTables()))
	}

	detail, err := NewDescribeTableLogic(ctx, svcCtx).DescribeTable(&iecscope.DescribeTableReq{Stable: "iec_measured_value_float"})
	if err != nil {
		t.Fatalf("DescribeTable: %v", err)
	}
	if detail.GetSummary().GetValueColumn() != "ioa_value" {
		t.Fatalf("主值列 = %q", detail.GetSummary().GetValueColumn())
	}
	if len(detail.GetColumns()) == 0 || len(detail.GetTags()) == 0 {
		t.Fatal("详情缺少列或标签")
	}
	if detail.GetColumns()[0].GetKind() != "timestamp" || detail.GetColumns()[0].GetComment() == "" {
		t.Fatalf("首列定义异常: %+v", detail.GetColumns()[0])
	}
	valueColumns := 0
	for _, column := range detail.GetColumns() {
		if column.GetIsValue() {
			valueColumns++
		}
	}
	if valueColumns != 1 {
		t.Fatalf("主值列数量 = %d", valueColumns)
	}
	if strings.TrimSpace(detail.GetDdl()) == "" {
		t.Fatal("DDL 为空，SHOW CREATE STABLE/TABLE 均未返回内容")
	}
	if !strings.Contains(strings.ToUpper(detail.GetDdl()), "CREATE STABLE") {
		t.Fatalf("DDL 内容异常: %s", detail.GetDdl())
	}
	t.Logf("describe %s: columns=%d tags=%d ddl=%d bytes",
		detail.GetSummary().GetStable(), len(detail.GetColumns()), len(detail.GetTags()), len(detail.GetDdl()))

	// 未知超表必须拒绝。
	if _, err := NewDescribeTableLogic(ctx, svcCtx).DescribeTable(&iecscope.DescribeTableReq{Stable: "iec_not_exists"}); err == nil {
		t.Fatal("未知超表应返回错误")
	}

	// 结果单元格：列数一致、行数与上限回显、审计字段齐全。
	raw, err := NewQueryRawLogic(ctx, svcCtx).QueryRaw(&iecscope.QueryRawReq{
		Sql:     "SELECT ts, ioa_value FROM iec_measured_value_float LIMIT 5",
		MaxRows: 5,
	})
	if err != nil {
		t.Fatalf("QueryRaw: %v", err)
	}
	if raw.GetQueryId() == "" || raw.GetExecutedAt() == "" || raw.GetDatabase() != "iec104" {
		t.Fatalf("审计字段缺失: %+v", raw)
	}
	if raw.GetRowLimit() != 5 || int(raw.GetRowCount()) != len(raw.GetRows()) {
		t.Fatalf("行数回显异常: rowLimit=%d rowCount=%d rows=%d", raw.GetRowLimit(), raw.GetRowCount(), len(raw.GetRows()))
	}
	for _, row := range raw.GetRows() {
		if len(row.GetCells()) != len(raw.GetColumns()) {
			t.Fatalf("单元格数与列数不一致: %d/%d", len(row.GetCells()), len(raw.GetColumns()))
		}
		if row.GetCells()[0].GetIsNull() {
			t.Fatal("时间戳列不应为 NULL")
		}
	}
	t.Logf("raw query: rows=%d limit=%d queryId=%s", raw.GetRowCount(), raw.GetRowLimit(), raw.GetQueryId())

	// 单元格裁剪：body_raw 是长 JSON，16 字符上限必然触发截断提示。
	long, err := NewQueryRawLogic(ctx, svcCtx).QueryRaw(&iecscope.QueryRawReq{
		Sql:          "SELECT body_raw FROM iec_measured_value_float LIMIT 3",
		MaxRows:      3,
		CellMaxChars: 16,
	})
	if err != nil {
		t.Fatalf("QueryRaw(cellMaxChars): %v", err)
	}
	if len(long.GetRows()) > 0 {
		if !long.GetRows()[0].GetCells()[0].GetTruncated() {
			t.Fatalf("长文本未标记裁剪: %q", long.GetRows()[0].GetCells()[0].GetValue())
		}
		if len(long.GetWarnings()) == 0 {
			t.Fatal("裁剪时应返回 warning")
		}
	}
}
