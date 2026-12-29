package logic

import (
	"context"
	"os"
	"testing"

	"zero-service/app/iecscope/iecscope"
)

// TestIntegrationStorageStats 对真实 TDengine 校验存储容量、超表明细与运行态运维接口。
// 默认只验证元数据；IEC_SCOPE_TEST_STORAGE_METRICS=1 时额外验证数据指标。
func TestIntegrationStorageStats(t *testing.T) {
	svcCtx := newIntegrationContext(t)
	ctx := context.Background()

	overview, err := NewGetStorageStatsLogic(ctx, svcCtx).GetStorageStats(&iecscope.GetStorageStatsReq{})
	if err != nil {
		t.Fatalf("GetStorageStats: %v", err)
	}
	database := overview.GetDatabase()
	if database.GetName() != svcCtx.DB.DBName() {
		t.Fatalf("db name = %q, want %q", database.GetName(), svcCtx.DB.DBName())
	}

	stables, err := NewListStableStatsLogic(ctx, svcCtx).ListStableStats(&iecscope.ListStableStatsReq{})
	if err != nil {
		t.Fatalf("ListStableStats: %v", err)
	}
	if database.GetStableCount() == 0 || database.GetStableCount() != stables.GetStableCount() ||
		database.GetStableCount() != int64(len(stables.GetItems())) {
		t.Fatalf("stable count = %d, stats stableCount = %d, items = %d",
			database.GetStableCount(), stables.GetStableCount(), len(stables.GetItems()))
	}
	var childTables int64
	for _, stable := range stables.GetItems() {
		if stable.GetStable() == "" {
			t.Fatal("超表名为空")
		}
		if stable.GetComment() == "" {
			t.Fatalf("超表 %s 缺少业务说明", stable.GetStable())
		}
		if stable.GetTableCount() < 0 {
			t.Fatalf("子表数量异常: %+v", stable)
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
	t.Logf("db=%s version=%s stables=%d tables=%d total=%d bytes",
		database.GetName(), database.GetVersion(), database.GetStableCount(),
		database.GetTableCount(), database.GetTotalBytes())

	cluster, err := NewGetClusterStatsLogic(ctx, svcCtx).GetClusterStats(&iecscope.GetClusterStatsReq{})
	if err != nil {
		t.Fatalf("GetClusterStats: %v", err)
	}
	if cluster.GetCluster() == nil || len(cluster.GetCluster().GetDnodes()) == 0 {
		t.Fatalf("集群节点信息缺失: %+v", cluster)
	}
	if cluster.GetSampledAt() == "" {
		t.Fatal("GetClusterStats 缺少 sampledAt")
	}
	t.Logf("cluster=%s dnodes=%d mnodes=%d vgroups=%d",
		cluster.GetCluster().GetClusterName(), len(cluster.GetCluster().GetDnodes()),
		len(cluster.GetCluster().GetMnodes()), len(cluster.GetVgroups()))

	writeStats, err := NewGetWriteStatsLogic(ctx, svcCtx).GetWriteStats(&iecscope.GetWriteStatsReq{})
	if err != nil {
		t.Fatalf("GetWriteStats: %v", err)
	}
	ingest := writeStats.GetIngest()
	if ingest == nil || ingest.GetInsertRowCount() < 0 || ingest.GetInsertRequestCount() < 0 {
		t.Fatalf("写入统计异常: %+v", writeStats)
	}
	if writeStats.GetSampledAt() == "" {
		t.Fatal("GetWriteStats 缺少 sampledAt")
	}
	t.Logf("write apps=%d rows=%d reqs=%d",
		ingest.GetAppCount(), ingest.GetInsertRowCount(), ingest.GetInsertRequestCount())

	queryStats, err := NewGetQueryStatsLogic(ctx, svcCtx).GetQueryStats(&iecscope.GetQueryStatsReq{})
	if err != nil {
		t.Fatalf("GetQueryStats: %v", err)
	}
	query := queryStats.GetQuery()
	if query == nil || query.GetConnectionCount() < 0 || query.GetTotalRequestCount() < 0 {
		t.Fatalf("查询统计异常: %+v", queryStats)
	}
	if queryStats.GetSampledAt() == "" {
		t.Fatal("GetQueryStats 缺少 sampledAt")
	}
	t.Logf("query conns=%d totalReq=%d slow=%d running=%d",
		query.GetConnectionCount(), query.GetTotalRequestCount(),
		query.GetSlowQueryCount(), query.GetRunningQueryCount())

	running, err := NewListRunningQueriesLogic(ctx, svcCtx).ListRunningQueries(&iecscope.ListRunningQueriesReq{PageSize: 10})
	if err != nil {
		t.Fatalf("ListRunningQueries: %v", err)
	}
	if int(running.GetTotal()) < len(running.GetItems()) || len(running.GetItems()) > 10 {
		t.Fatalf("running queries total=%d items=%d", running.GetTotal(), len(running.GetItems()))
	}
	if running.GetSampledAt() == "" {
		t.Fatal("ListRunningQueries 缺少 sampledAt")
	}
	t.Logf("running queries total=%d items=%d", running.GetTotal(), len(running.GetItems()))

	apps, err := NewListStorageAppsLogic(ctx, svcCtx).ListStorageApps(&iecscope.ListStorageAppsReq{PageSize: 10})
	if err != nil {
		t.Fatalf("ListStorageApps: %v", err)
	}
	if apps.GetSampledAt() == "" {
		t.Fatal("ListStorageApps 缺少 sampledAt")
	}
	for _, app := range apps.GetItems() {
		if app.GetAppId() == "" {
			t.Fatalf("应用缺少 appId: %+v", app)
		}
		if app.GetInsertRequestCount() < 0 || app.GetTotalRequestCount() < 0 {
			t.Fatalf("应用计数异常: %+v", app)
		}
	}
	t.Logf("apps=%d", len(apps.GetItems()))

	target := ""
	for _, stable := range stables.GetItems() {
		if stable.GetTableCount() > 0 {
			target = stable.GetStable()
			break
		}
	}
	if target == "" {
		t.Skip("时序库没有子表，跳过单表过滤与数据指标验证")
	}

	filtered, err := NewListStableStatsLogic(ctx, svcCtx).ListStableStats(&iecscope.ListStableStatsReq{Stables: []string{target}})
	if err != nil {
		t.Fatalf("ListStableStats(filter): %v", err)
	}
	if len(filtered.GetItems()) != 1 || filtered.GetItems()[0].GetStable() != target {
		t.Fatalf("超表过滤失败: %+v", filtered.GetItems())
	}
	if filtered.GetStableCount() != stables.GetStableCount() {
		t.Fatalf("过滤请求的 stableCount = %d, want %d（数据库总数）",
			filtered.GetStableCount(), stables.GetStableCount())
	}

	if os.Getenv("IEC_SCOPE_TEST_STORAGE_METRICS") == "" {
		t.Skip("未设置 IEC_SCOPE_TEST_STORAGE_METRICS，跳过数据指标验证")
	}
	metrics, err := NewGetStableDataMetricsLogic(ctx, svcCtx).GetStableDataMetrics(&iecscope.GetStableDataMetricsReq{
		Stables: []string{target},
	})
	if err != nil {
		t.Fatalf("GetStableDataMetrics: %v", err)
	}
	if len(metrics.GetItems()) != 1 {
		t.Fatalf("数据指标 items = %d, want 1", len(metrics.GetItems()))
	}
	item := metrics.GetItems()[0]
	if item.GetMetricsStatus() != DataMetricsStatus_DATA_METRICS_STATUS_OK {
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
	t.Logf("stable=%s rows=%d first=%s last=%s",
		item.GetStable(), item.GetRowCount(), item.GetFirstTs(), item.GetLastTs())
}
