package logic

import (
	"context"
	"os"
	"testing"

	"zero-service/app/iecscope/iecscope"
)

// TestIntegrationStorageStats 对真实 TDengine 校验存储统计口径。
// 默认只验证元数据；IEC_SCOPE_TEST_STORAGE_METRICS=1 时额外验证数据指标。
func TestIntegrationStorageStats(t *testing.T) {
	svcCtx := newIntegrationContext(t)
	ctx := context.Background()

	all, err := NewGetStorageStatsLogic(ctx, svcCtx).GetStorageStats(&iecscope.GetStorageStatsReq{})
	if err != nil {
		t.Fatalf("GetStorageStats: %v", err)
	}
	database := all.GetDatabase()
	if database.GetName() != svcCtx.DB.DBName() {
		t.Fatalf("db name = %q, want %q", database.GetName(), svcCtx.DB.DBName())
	}
	if database.GetStableCount() == 0 || database.GetStableCount() != int64(len(all.GetStables())) {
		t.Fatalf("stable count = %d, items = %d", database.GetStableCount(), len(all.GetStables()))
	}
	var childTables int64
	for _, stable := range all.GetStables() {
		if stable.GetStable() == "" {
			t.Fatal("超表名为空")
		}
		if stable.GetComment() == "" {
			t.Fatalf("超表 %s 缺少业务说明", stable.GetStable())
		}
		if stable.GetTableCount() < 0 {
			t.Fatalf("子表数量异常: %+v", stable)
		}
		if stable.GetMetricsStatus() != iecscope.DataMetricsStatus_DATA_METRICS_STATUS_SKIPPED {
			t.Fatalf("未请求数据指标时应为 SKIPPED: %+v", stable)
		}
		childTables += stable.GetTableCount()
	}
	if database.GetTableCount() > 0 && childTables != database.GetTableCount() {
		t.Fatalf("子表数量合计 = %d, 数据库 ntables = %d", childTables, database.GetTableCount())
	}
	if database.GetTotalBytes() == 0 {
		// 空库或刚建库时磁盘占用可能为 0，不作为失败条件。
		t.Log("磁盘占用合计为 0，可能是空库")
	}
	t.Logf("db=%s version=%s stables=%d tables=%d total=%d bytes elapsed=%dms",
		database.GetName(), database.GetVersion(), database.GetStableCount(),
		database.GetTableCount(), database.GetTotalBytes(), all.GetElapsedMs())

	target := ""
	for _, stable := range all.GetStables() {
		if stable.GetTableCount() > 0 {
			target = stable.GetStable()
			break
		}
	}
	if target == "" {
		t.Skip("时序库没有子表，跳过单表过滤与数据指标验证")
	}

	filtered, err := NewGetStorageStatsLogic(ctx, svcCtx).GetStorageStats(&iecscope.GetStorageStatsReq{Stable: target})
	if err != nil {
		t.Fatalf("GetStorageStats(filter): %v", err)
	}
	if len(filtered.GetStables()) != 1 || filtered.GetStables()[0].GetStable() != target {
		t.Fatalf("超表过滤失败: %+v", filtered.GetStables())
	}
	if filtered.GetDatabase().GetStableCount() != all.GetDatabase().GetStableCount() {
		t.Fatalf("过滤请求的 stableCount = %d, want %d（数据库总数）",
			filtered.GetDatabase().GetStableCount(), all.GetDatabase().GetStableCount())
	}

	if os.Getenv("IEC_SCOPE_TEST_STORAGE_METRICS") == "" {
		t.Skip("未设置 IEC_SCOPE_TEST_STORAGE_METRICS，跳过数据指标验证")
	}
	metrics, err := NewGetStorageStatsLogic(ctx, svcCtx).GetStorageStats(&iecscope.GetStorageStatsReq{
		Stable:             target,
		IncludeDataMetrics: true,
	})
	if err != nil {
		t.Fatalf("GetStorageStats(metrics): %v", err)
	}
	item := metrics.GetStables()[0]
	if item.GetMetricsStatus() != iecscope.DataMetricsStatus_DATA_METRICS_STATUS_OK {
		t.Fatalf("数据指标状态 = %v, error=%q", item.GetMetricsStatus(), item.GetMetricsError())
	}
	// 子表存在但从未写入数据时 row_count 合法为 0，此时不校验首末时间。
	if item.GetRowCount() == 0 {
		t.Logf("超表 %s 无数据，跳过首末时间校验", item.GetStable())
		return
	}
	if item.GetFirstTs() == "" || item.GetLastTs() == "" {
		t.Fatalf("数据指标不完整: %+v", item)
	}
	t.Logf("stable=%s rows=%d first=%s last=%s metricsElapsed=%dms",
		item.GetStable(), item.GetRowCount(), item.GetFirstTs(), item.GetLastTs(), item.GetMetricsElapsedMs())
}
