package logic

import (
	"context"
	"testing"
	"time"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"
	"zero-service/common/tsdbx"
)

// TestBuildStorageIngest 校验写入原始累计值汇总口径。
func TestBuildStorageIngest(t *testing.T) {
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	rows := []tsdbx.AppStat{
		{
			StartTime:   now.Add(-100 * time.Second),
			InsertReq:   10,
			InsertRow:   1000,
			InsertTime:  20 * time.Millisecond,
			InsertBytes: 4096,
		},
		{
			StartTime:   now.Add(-50 * time.Second),
			InsertReq:   30,
			InsertRow:   3000,
			InsertTime:  60 * time.Millisecond,
			InsertBytes: 8192,
		},
	}
	ingest := buildStorageIngest(rows)
	if ingest.GetAppCount() != 2 {
		t.Fatalf("appCount = %d, want 2", ingest.GetAppCount())
	}
	if ingest.GetInsertRequestCount() != 40 || ingest.GetInsertRowCount() != 4000 || ingest.GetInsertBytes() != 12288 {
		t.Fatalf("unexpected cumulative counters: %+v", ingest)
	}
	if ingest.GetInsertTimeMs() != 80 {
		t.Fatalf("insertTimeMs = %d, want 80", ingest.GetInsertTimeMs())
	}
}

// TestBuildStorageQuery 校验查询原始累计汇总、非 INSERT 请求带符号估算与慢查询口径。
func TestBuildStorageQuery(t *testing.T) {
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	rows := []tsdbx.AppStat{
		{
			StartTime:  now.Add(-100 * time.Second),
			InsertReq:  10,
			TotalReq:   15, // +5 个非 INSERT
			FetchBytes: 1000,
			QueryTime:  5 * time.Millisecond,
			SlowQuery:  1,
			CurrentReq: 2,
		},
		{
			StartTime:  now.Add(-50 * time.Second),
			InsertReq:  10,
			TotalReq:   2, // -8：累计起点差异保留负值，供窗口差分抵消
			FetchBytes: 500,
			QueryTime:  1 * time.Millisecond,
			SlowQuery:  2,
			CurrentReq: 1,
		},
	}
	query := buildStorageQuery(rows)
	if query.GetTotalRequestCount() != 17 || query.GetQueryRequestCount() != -3 {
		t.Fatalf("request counts = %d/%d, want 17/-3", query.GetTotalRequestCount(), query.GetQueryRequestCount())
	}
	if query.GetFetchBytes() != 1500 || query.GetQueryTimeMs() != 6 {
		t.Fatalf("bytes/time = %d/%d, want 1500/6", query.GetFetchBytes(), query.GetQueryTimeMs())
	}
	if query.GetSlowQueryCount() != 3 || query.GetCurrentRequestCount() != 3 {
		t.Fatalf("slow/current = %d/%d, want 3/3", query.GetSlowQueryCount(), query.GetCurrentRequestCount())
	}
}

// TestBuildStorageApps 校验应用原始累计明细映射。
func TestBuildStorageApps(t *testing.T) {
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	rows := []tsdbx.AppStat{
		{
			AppID:       "100",
			IP:          "172.25.0.2",
			PID:         950,
			Name:        "taosadapter",
			StartTime:   now.Add(-100 * time.Second),
			InsertReq:   10,
			InsertRow:   500,
			InsertBytes: 2048,
			TotalReq:    20,
			FetchBytes:  4096,
			QueryTime:   20 * time.Millisecond,
			InsertTime:  30 * time.Millisecond,
			SlowQuery:   1,
			CurrentReq:  2,
		},
		{
			AppID:     "200",
			Name:      "no-start",
			StartTime: time.Time{},
			InsertReq: 5,
			TotalReq:  3, // 保留带符号差值，与汇总口径一致
		},
	}
	apps := buildStorageApps(rows)
	if len(apps) != 2 {
		t.Fatalf("apps = %d, want 2", len(apps))
	}
	first := apps[0]
	if first.GetAppId() != "100" || first.GetPid() != 950 || first.GetName() != "taosadapter" {
		t.Fatalf("unexpected app identity: %+v", first)
	}
	if first.GetInsertTimeMs() != 30 || first.GetQueryTimeMs() != 20 {
		t.Fatalf("time ms = %d/%d, want 30/20", first.GetInsertTimeMs(), first.GetQueryTimeMs())
	}
	if first.GetInsertRowCount() != 500 || first.GetInsertBytes() != 2048 || first.GetFetchBytes() != 4096 {
		t.Fatalf("unexpected raw counters: %+v", first)
	}
	if first.GetSlowQueryCount() != 1 || first.GetCurrentRequestCount() != 2 {
		t.Fatalf("unexpected query counters: %+v", first)
	}
	if first.GetQueryRequestCount() != 10 {
		t.Fatalf("queryRequestCount = %d, want 10", first.GetQueryRequestCount())
	}

	second := apps[1]
	if second.GetQueryRequestCount() != -2 {
		t.Fatalf("queryRequestCount should keep signed difference, got %d", second.GetQueryRequestCount())
	}
	if second.GetStartTime() != "" {
		t.Fatalf("zero start time should format empty, got %q", second.GetStartTime())
	}
}

// TestRunningQueryCursor 校验当前查询列表游标的编解码与非法 token 拦截。
func TestRunningQueryCursor(t *testing.T) {
	created := time.Date(2026, 12, 17, 10, 0, 0, 123456000, time.UTC)
	token, err := encodeRunningQueryCursor(created, "123456789")
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	cursor, err := decodeRunningQueryCursor(token)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !cursor.CreateTime.Equal(created.Truncate(time.Microsecond)) || cursor.QueryID != "123456789" {
		t.Fatalf("decoded cursor = %+v", cursor)
	}
	if empty, err := decodeRunningQueryCursor(""); err != nil || !empty.CreateTime.IsZero() || empty.QueryID != "" {
		t.Fatalf("empty token = %+v, %v", empty, err)
	}
	for _, invalid := range []string{"not-base64", "c2E6", token + "x"} {
		if _, err := decodeRunningQueryCursor(invalid); err == nil {
			t.Fatalf("invalid token %q should be rejected", invalid)
		}
	}
	if _, err := encodeRunningQueryCursor(time.Time{}, "1"); err == nil {
		t.Fatal("zero create time should be rejected")
	}
	if _, err := encodeRunningQueryCursor(created, "abc"); err == nil {
		t.Fatal("non-numeric queryId should be rejected")
	}
}

// TestStorageOpsLogicValidations 校验分页参数与游标在访问数据库前被拦截。
func TestStorageOpsLogicValidations(t *testing.T) {
	ctx := context.Background()
	svcCtx := &svc.ServiceContext{}
	if NewGetClusterStatsLogic(ctx, svcCtx) == nil ||
		NewGetWriteStatsLogic(ctx, svcCtx) == nil ||
		NewGetQueryStatsLogic(ctx, svcCtx) == nil ||
		NewListRunningQueriesLogic(ctx, svcCtx) == nil ||
		NewListStorageAppsLogic(ctx, svcCtx) == nil {
		t.Fatal("logic constructors should not return nil")
	}

	runningLogic := NewListRunningQueriesLogic(ctx, svcCtx)
	if _, err := runningLogic.ListRunningQueries(&iecscope.ListRunningQueriesReq{PageSize: maxStorageListPageSize + 1}); err == nil {
		t.Fatal("pageSize 超上限应返回错误")
	}
	if _, err := runningLogic.ListRunningQueries(&iecscope.ListRunningQueriesReq{PageSize: 10, PageToken: "invalid"}); err == nil {
		t.Fatal("非法 pageToken 应返回错误")
	}
	appLogic := NewListStorageAppsLogic(ctx, svcCtx)
	if _, err := appLogic.ListStorageApps(&iecscope.ListStorageAppsReq{PageSize: maxStorageListPageSize + 1}); err == nil {
		t.Fatal("应用 pageSize 超上限应返回错误")
	}
	if _, err := appLogic.ListStorageApps(&iecscope.ListStorageAppsReq{PageSize: -1}); err == nil {
		t.Fatal("应用 pageSize 为负数应返回错误")
	}
}
