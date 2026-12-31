package logic

import (
	"context"
	"os"
	"testing"
	"time"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"
	"zero-service/common/dbx"
	"zero-service/common/tsdbx"
)

// TestIntegrationStorageOps 对真实 TDengine 校验运行态指标接口。
// 仅依赖 IEC_SCOPE_TEST_DSN，不访问关系库。
func TestIntegrationStorageOps(t *testing.T) {
	dsn := os.Getenv("IEC_SCOPE_TEST_DSN")
	if dsn == "" {
		t.Skip("IEC_SCOPE_TEST_DSN 未设置，跳过集成测试")
	}
	db, err := tsdbx.NewDB(tsdbx.Config{
		Type:     string(tsdbx.TypeTDengine),
		DBName:   "iec104",
		TaosConf: dbx.TaosConf{DataSource: dsn},
	})
	if err != nil {
		t.Fatalf("new db: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	svcCtx := &svc.ServiceContext{DB: db}
	ctx := context.Background()

	overview, err := NewGetStorageStatsLogic(ctx, svcCtx).GetStorageStats(&iecscope.GetStorageStatsReq{})
	if err != nil {
		t.Fatalf("GetStorageStats: %v", err)
	}
	database := overview.GetDatabase()
	if database == nil || database.GetName() != db.DBName() || database.GetStableCount() == 0 {
		t.Fatalf("storage overview invalid: %+v", overview)
	}
	stables, err := NewListStableStatsLogic(ctx, svcCtx).ListStableStats(&iecscope.ListStableStatsReq{})
	if err != nil {
		t.Fatalf("ListStableStats: %v", err)
	}
	if stables.GetStableCount() != database.GetStableCount() || int64(len(stables.GetItems())) != database.GetStableCount() {
		t.Fatalf("stable stats count mismatch: overview=%d stats=%d items=%d",
			database.GetStableCount(), stables.GetStableCount(), len(stables.GetItems()))
	}
	var childTables int64
	for _, item := range stables.GetItems() {
		childTables += item.GetTableCount()
	}
	if database.GetTableCount() > 0 && childTables != database.GetTableCount() {
		t.Fatalf("child table sum=%d, ins_databases.ntables=%d", childTables, database.GetTableCount())
	}
	t.Logf("storage db=%s version=%s stables=%d tables=%d totalBytes=%d",
		database.GetName(), database.GetVersion(), database.GetStableCount(),
		database.GetTableCount(), database.GetTotalBytes())

	cluster, err := NewGetClusterStatsLogic(ctx, svcCtx).GetClusterStats(&iecscope.GetClusterStatsReq{})
	if err != nil {
		t.Fatalf("GetClusterStats: %v", err)
	}
	if cluster.GetCluster() == nil || len(cluster.GetCluster().GetDnodes()) == 0 {
		t.Fatalf("cluster stats missing dnodes: %+v", cluster)
	}
	if cluster.GetSampledAt() == "" {
		t.Fatalf("cluster stats meta invalid: %+v", cluster)
	}
	t.Logf("cluster=%s dnodes=%d mnodes=%d vgroups=%d",
		cluster.GetCluster().GetClusterName(), len(cluster.GetCluster().GetDnodes()),
		len(cluster.GetCluster().GetMnodes()), len(cluster.GetVgroups()))

	writeStats, err := NewGetWriteStatsLogic(ctx, svcCtx).GetWriteStats(&iecscope.GetWriteStatsReq{})
	if err != nil {
		t.Fatalf("GetWriteStats: %v", err)
	}
	ingest := writeStats.GetIngest()
	if ingest == nil {
		t.Fatal("GetWriteStats ingest is nil")
	}
	if ingest.GetInsertRequestCount() < 0 || ingest.GetInsertRowCount() < 0 || ingest.GetInsertBytes() < 0 {
		t.Fatalf("negative write counters: %+v", ingest)
	}
	if writeStats.GetSampledAt() == "" {
		t.Fatal("GetWriteStats sampledAt empty")
	}
	t.Logf("write apps=%d rows=%d reqs=%d",
		ingest.GetAppCount(), ingest.GetInsertRowCount(), ingest.GetInsertRequestCount())

	queryStats, err := NewGetQueryStatsLogic(ctx, svcCtx).GetQueryStats(&iecscope.GetQueryStatsReq{})
	if err != nil {
		t.Fatalf("GetQueryStats: %v", err)
	}
	query := queryStats.GetQuery()
	if query == nil || query.GetConnectionCount() < 0 || query.GetTotalRequestCount() < 0 {
		t.Fatalf("query stats invalid: %+v", queryStats)
	}
	if queryStats.GetSampledAt() == "" {
		t.Fatal("GetQueryStats sampledAt empty")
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
		t.Fatal("ListRunningQueries sampledAt empty")
	}
	t.Logf("running queries total=%d items=%d", running.GetTotal(), len(running.GetItems()))

	// 用历史游标执行一次带 keyset 条件的查询，验证翻页 SQL 在真实库上可执行（不依赖当前恰好有慢查询）。
	runningToken, err := encodeRunningQueryCursor(time.Now().Add(-time.Hour), "1")
	if err != nil {
		t.Fatalf("encode running cursor: %v", err)
	}
	runningNext, err := NewListRunningQueriesLogic(ctx, svcCtx).ListRunningQueries(&iecscope.ListRunningQueriesReq{
		PageSize:  10,
		PageToken: runningToken,
	})
	if err != nil {
		t.Fatalf("ListRunningQueries(next): %v", err)
	}
	t.Logf("running queries next page total=%d items=%d", runningNext.GetTotal(), len(runningNext.GetItems()))

	apps, err := NewListStorageAppsLogic(ctx, svcCtx).ListStorageApps(&iecscope.ListStorageAppsReq{PageSize: 10, PageNum: 1})
	if err != nil {
		t.Fatalf("ListStorageApps: %v", err)
	}
	if apps.GetSampledAt() == "" {
		t.Fatal("ListStorageApps sampledAt empty")
	}
	for _, app := range apps.GetItems() {
		if app.GetAppId() == "" || app.GetStartTime() == "" {
			t.Fatalf("app identity missing: %+v", app)
		}
		if app.GetInsertRequestCount() < 0 || app.GetTotalRequestCount() < 0 {
			t.Fatalf("app counters invalid: %+v", app)
		}
	}
	t.Logf("apps=%d total=%d", len(apps.GetItems()), apps.GetTotal())

	// 第二页验证常规分页 SQL LIMIT/OFFSET 在真实库上可执行且不重复首页末条。
	next, err := NewListStorageAppsLogic(ctx, svcCtx).ListStorageApps(&iecscope.ListStorageAppsReq{PageSize: 10, PageNum: 2})
	if err != nil {
		t.Fatalf("ListStorageApps(page 2): %v", err)
	}
	if len(apps.GetItems()) > 0 {
		last := apps.GetItems()[len(apps.GetItems())-1].GetAppId()
		for _, app := range next.GetItems() {
			if app.GetAppId() == last {
				t.Fatalf("next page repeated appId %s", last)
			}
		}
	}
	t.Logf("apps page2 items=%d", len(next.GetItems()))

	tsmas, err := NewListTsmasLogic(ctx, svcCtx).ListTsmas(&iecscope.ListTsmasReq{})
	if err != nil {
		t.Fatalf("ListTsmas: %v", err)
	}
	if int(tsmas.GetTotal()) != len(tsmas.GetItems()) || tsmas.GetSampledAt() == "" {
		t.Fatalf("tsma list meta invalid: total=%d items=%d", tsmas.GetTotal(), len(tsmas.GetItems()))
	}
	t.Logf("tsmas total=%d", tsmas.GetTotal())

	streams, err := NewListStreamsLogic(ctx, svcCtx).ListStreams(&iecscope.ListStreamsReq{})
	if err != nil {
		t.Fatalf("ListStreams: %v", err)
	}
	if int(streams.GetTotal()) != len(streams.GetItems()) || streams.GetSampledAt() == "" {
		t.Fatalf("stream list meta invalid: total=%d items=%d", streams.GetTotal(), len(streams.GetItems()))
	}
	t.Logf("streams total=%d", streams.GetTotal())

	// 分页验证：存在多条流时，page_size=1 的第二页应返回不同条目且 total 保持不变。
	if streams.GetTotal() > 1 {
		first, err := NewListStreamsLogic(ctx, svcCtx).ListStreams(&iecscope.ListStreamsReq{PageNum: 1, PageSize: 1})
		if err != nil {
			t.Fatalf("ListStreams(page 1): %v", err)
		}
		second, err := NewListStreamsLogic(ctx, svcCtx).ListStreams(&iecscope.ListStreamsReq{PageNum: 2, PageSize: 1})
		if err != nil {
			t.Fatalf("ListStreams(page 2): %v", err)
		}
		if len(first.GetItems()) != 1 || len(second.GetItems()) != 1 ||
			first.GetItems()[0].GetStreamName() == second.GetItems()[0].GetStreamName() ||
			first.GetTotal() != streams.GetTotal() || second.GetTotal() != streams.GetTotal() {
			t.Fatalf("ListStreams pagination mismatch: total=%d first=%v second=%v",
				streams.GetTotal(), first.GetItems(), second.GetItems())
		}
	}
}
