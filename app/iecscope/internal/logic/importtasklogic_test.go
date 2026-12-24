package logic

import (
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/config"
	"zero-service/app/iecscope/internal/importer"
	"zero-service/app/iecscope/internal/svc"
	"zero-service/common/authctx"
	"zero-service/common/errx"
	"zero-service/common/filex"
	"zero-service/common/gormx"
	"zero-service/model"
	"zero-service/third_party/extproto"
)

func newImportLogicTestContext(t *testing.T) (*svc.ServiceContext, *model.IecImportTaskStore, string) {
	t.Helper()
	dsn := "file:" + t.TempDir() + "/importlogic.db?_loc=auto&parseTime=true"
	db := gormx.MustOpenWithConf(gormx.Config{DataSource: dsn})
	db.MustAutoMigrate(&model.IecDevice{}, &model.IecDevicePointMapping{}, &model.IecImportTask{}, &model.IecLink{})
	t.Cleanup(func() {
		if sqlDB, err := db.DB.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	store := model.NewIecImportTaskStore(db)
	deviceStore := model.NewIecDeviceStore(db)
	mappingStore := model.NewDevicePointMappingStore(db)
	root := t.TempDir()
	manager, err := importer.NewManager(config.ImportConfig{
		PathPrefix:      "iecscope/test/import",
		MaxFileBytes:    1 << 20,
		DownloadTimeout: 5 * time.Second,
	}, root, store, deviceStore, mappingStore, nil)
	if err != nil {
		t.Fatalf("importer.NewManager: %v", err)
	}
	t.Cleanup(manager.Stop)
	return &svc.ServiceContext{
		ImportTaskStore:         store,
		ImportManager:           manager,
		IecDeviceStore:          deviceStore,
		DevicePointMappingStore: mappingStore,
	}, store, root
}

func TestCreateImportTaskRunsAsyncWithOperator(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("ticket") != "secret" {
			http.Error(w, "bad ticket", http.StatusForbidden)
			return
		}
		_, _ = w.Write([]byte("场站,设备ID,设备名称,设备类型,机构编码\nS1,D1,设备1,一次设备,dept-1\n"))
	}))
	defer server.Close()
	svcCtx, store, root := newImportLogicTestContext(t)
	filePath := "app_123/ledger/20261221/a.csv"
	fileURL := server.URL + "/v1/file/download?path=" + filePath + "&ticket=secret"
	ctx := authctx.WithAppID(context.Background(), "app_123")
	res, err := NewCreateImportTaskLogic(ctx, svcCtx).CreateImportTask(&iecscope.CreateImportTaskReq{
		Url:        fileURL,
		FileName:   `..\..\设备台账.csv`,
		LedgerType: LedgerType_LEDGER_TYPE_DEVICE,
	})
	if err != nil {
		t.Fatalf("CreateImportTask: %v", err)
	}
	task := res.GetTask()
	if task.GetId() == "" || task.GetFileName() != "设备台账.csv" || task.GetLedgerType() != LedgerType_LEDGER_TYPE_DEVICE {
		t.Fatalf("created task = %+v", task)
	}
	if task.GetCreateUser() != "app_123" {
		t.Fatalf("createUser = %q, want app_123", task.GetCreateUser())
	}
	if task.GetSourceFilePath() != "" {
		t.Fatalf("sourceFilePath before run = %q, want empty", task.GetSourceFilePath())
	}

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		finished, findErr := store.FindOne(context.Background(), task.GetId())
		if findErr != nil {
			t.Fatalf("find task: %v", findErr)
		}
		if finished.Status == model.ImportTaskStatusSucceeded {
			if finished.CreateUser != "app_123" || finished.UpdateUser != "app_123" || finished.Created != 1 {
				t.Fatalf("finished task = %+v", finished)
			}
			if finished.FileUrl != fileURL || !finished.SourceFilePath.Valid ||
				!strings.HasPrefix(finished.SourceFilePath.String, "iecscope/test/import/") ||
				!strings.HasSuffix(finished.SourceFilePath.String, "-source.csv") {
				t.Fatalf("finished audit file info = %+v", finished)
			}
			_, fullPath, resolveErr := filex.ResolveStoredPath(root, finished.SourceFilePath.String)
			if resolveErr != nil {
				t.Fatalf("resolve source path: %v", resolveErr)
			}
			if _, statErr := os.Stat(fullPath); statErr != nil {
				t.Fatalf("archived source file missing: %v", statErr)
			}
			return
		}
		if finished.Status == model.ImportTaskStatusFailed {
			t.Fatalf("task failed: %+v", finished)
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("task not finished before timeout")
}

func TestCreateImportTaskRejectsWhenPoolFull(t *testing.T) {
	svcCtx, store, _ := newImportLogicTestContext(t)
	for _, id := range []string{"hold-1", "hold-2", "hold-3", "hold-4", "hold-5"} {
		if err := svcCtx.ImportManager.Start(id, func(ctx context.Context) {
			<-ctx.Done()
		}); err != nil {
			t.Fatalf("occupy import pool %s: %v", id, err)
		}
	}
	_, err := NewCreateImportTaskLogic(context.Background(), svcCtx).CreateImportTask(&iecscope.CreateImportTaskReq{
		Url:        "https://example.com/third.csv",
		FileName:   "third.csv",
		LedgerType: LedgerType_LEDGER_TYPE_DEVICE,
	})
	if !errx.IsErrorByPbCode(err, extproto.Code__1_00_BIZ) || !strings.Contains(err.Error(), "并发数已达上限（5 个）") {
		t.Fatalf("pool full err = %v", err)
	}
	tasks, total, listErr := store.List(context.Background(), model.ImportTaskFilter{}, 1, 10)
	if listErr != nil || total != 1 || len(tasks) != 1 {
		t.Fatalf("failed task list = (%+v,%d,%v)", tasks, total, listErr)
	}
	if tasks[0].Status != model.ImportTaskStatusFailed || !strings.Contains(tasks[0].ErrorMessage.String, "并发数已达上限（5 个）") {
		t.Fatalf("pool full task = %+v", tasks[0])
	}
}

func TestCreateImportTaskWithUserOperator(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("场站,设备ID,设备名称,设备类型,机构编码\nU1,D1,用户设备,一次设备,dept-1\n"))
	}))
	defer server.Close()
	svcCtx, store, _ := newImportLogicTestContext(t)
	ctx := authctx.WithUserID(authctx.WithAppID(context.Background(), "app_123"), "user_1")
	res, err := NewCreateImportTaskLogic(ctx, svcCtx).CreateImportTask(&iecscope.CreateImportTaskReq{
		Url:        server.URL + "/users/ledger.csv?ticket=secret",
		FileName:   "用户台账.csv",
		LedgerType: LedgerType_LEDGER_TYPE_DEVICE,
	})
	if err != nil {
		t.Fatalf("CreateImportTask: %v", err)
	}
	task := res.GetTask()
	if task.GetCreateUser() != "user_1" {
		t.Fatalf("createUser = %q, want user_1", task.GetCreateUser())
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		finished, findErr := store.FindOne(context.Background(), task.GetId())
		if findErr != nil {
			t.Fatalf("find task: %v", findErr)
		}
		if finished.Status == model.ImportTaskStatusSucceeded {
			if finished.CreateUser != "user_1" || finished.UpdateUser != "user_1" || finished.Created != 1 {
				t.Fatalf("finished task = %+v", finished)
			}
			if !finished.SourceFilePath.Valid || !strings.HasPrefix(finished.SourceFilePath.String, "iecscope/test/import/") {
				t.Fatalf("sourceFilePath = %q", finished.SourceFilePath.String)
			}
			return
		}
		if finished.Status == model.ImportTaskStatusFailed {
			t.Fatalf("task failed: %+v", finished)
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("task not finished before timeout")
}

func TestListImportTasksReturnsErrorFilePath(t *testing.T) {
	svcCtx, store, _ := newImportLogicTestContext(t)
	ctx := context.Background()
	errorPath := "iecscope/test/import/20261221/task-error.xlsx"
	sourcePath := "iecscope/test/import/20261221/source-source.csv"
	task := &model.IecImportTask{
		LedgerType:     model.ImportLedgerTypePoint,
		FileName:       "点表台账.csv",
		Status:         model.ImportTaskStatusSucceeded,
		Total:          2,
		Created:        1,
		Ignored:        1,
		ErrorFilePath:  model.NullableString(errorPath),
		SourceFilePath: model.NullableString(sourcePath),
	}
	if err := store.Create(ctx, task); err != nil {
		t.Fatalf("create task: %v", err)
	}
	res, err := NewListImportTasksLogic(ctx, svcCtx).ListImportTasks(&iecscope.ListImportTasksReq{PageSize: 10})
	if err != nil {
		t.Fatalf("ListImportTasks: %v", err)
	}
	if len(res.GetItems()) != 1 {
		t.Fatalf("items = %+v", res.GetItems())
	}
	item := res.GetItems()[0]
	if item.GetIgnored() != 1 || item.GetErrorFilePath() != errorPath || item.GetSourceFilePath() != sourcePath {
		t.Fatalf("item = %+v", item)
	}
}

func TestTaskDurationMs(t *testing.T) {
	created := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	tests := []struct {
		name     string
		started  sql.NullTime
		finished sql.NullTime
		want     int64
	}{
		{name: "pending has no duration", want: 0},
		{name: "finished uses started time", started: sql.NullTime{Time: created.Add(time.Second), Valid: true}, finished: sql.NullTime{Time: created.Add(2500 * time.Millisecond), Valid: true}, want: 1500},
		{name: "finished without started falls back to created", finished: sql.NullTime{Time: created.Add(2 * time.Second), Valid: true}, want: 2000},
		{name: "invalid order returns zero", started: sql.NullTime{Time: created.Add(3 * time.Second), Valid: true}, finished: sql.NullTime{Time: created.Add(2 * time.Second), Valid: true}, want: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := taskDurationMs(created, tt.started, tt.finished); got != tt.want {
				t.Fatalf("taskDurationMs() = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestDeriveImportFileNameFromURL(t *testing.T) {
	tests := []struct {
		name string
		url  string
		want string
	}{
		{name: "url path", url: "https://oss.example.com/bucket/20261221/设备台账.xlsx?signature=abc", want: "设备台账.xlsx"},
		{name: "gateway path query", url: "https://gateway.example.com/v1/file/download?path=app_123/ledger/20261221/uuid.csv&ticket=secret", want: "uuid.csv"},
		{name: "encoded url path", url: "https://oss.example.com/bucket/%E8%AE%BE%E5%A4%87%E5%8F%B0%E8%B4%A6.csv", want: "设备台账.csv"},
		{name: "literal percent sequence is not decoded twice", url: "https://oss.example.com/bucket/100%2520.csv", want: "100%20.csv"},
		{name: "literal percent sequence in gateway path", url: "https://gateway.example.com/v1/file/download?path=app_123/ledger/100%2520.csv&ticket=secret", want: "100%20.csv"},
		{name: "trailing slash", url: "https://oss.example.com/bucket/ledger.csv/", want: "ledger.csv"},
		{name: "no filename", url: "https://example.com/", want: ""},
		{name: "empty", url: "  ", want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := deriveImportFileName(tt.url); got != tt.want {
				t.Fatalf("deriveImportFileName(%q) = %q, want %q", tt.url, got, tt.want)
			}
		})
	}
}

func TestCreateImportTaskValidation(t *testing.T) {
	svcCtx, _, _ := newImportLogicTestContext(t)
	ctx := context.Background()
	cases := []struct {
		name string
		req  *iecscope.CreateImportTaskReq
		code extproto.Code
	}{
		{
			name: "missing url",
			req:  &iecscope.CreateImportTaskReq{LedgerType: LedgerType_LEDGER_TYPE_DEVICE},
			code: extproto.Code__1_00_PARAM_MISSING,
		},
		{
			name: "invalid ledger type",
			req:  &iecscope.CreateImportTaskReq{Url: "/v1/file/download?ticket=1"},
			code: extproto.Code__1_00_PARAM_INVALID,
		},
		{
			name: "missing file name and url has no filename",
			req:  &iecscope.CreateImportTaskReq{Url: "https://example.com/", LedgerType: LedgerType_LEDGER_TYPE_DEVICE},
			code: extproto.Code__1_00_PARAM_MISSING,
		},
		{
			name: "blank file name and url has no filename",
			req:  &iecscope.CreateImportTaskReq{Url: "https://example.com/", FileName: "  ", LedgerType: LedgerType_LEDGER_TYPE_DEVICE},
			code: extproto.Code__1_00_PARAM_MISSING,
		},
		{
			name: "invalid url scheme",
			req:  &iecscope.CreateImportTaskReq{Url: "file:///tmp/a.csv", FileName: "a.csv", LedgerType: LedgerType_LEDGER_TYPE_DEVICE},
			code: extproto.Code__1_00_PARAM_INVALID,
		},
		{
			name: "relative url",
			req:  &iecscope.CreateImportTaskReq{Url: "/v1/file/download?ticket=1", FileName: "a.csv", LedgerType: LedgerType_LEDGER_TYPE_DEVICE},
			code: extproto.Code__1_00_PARAM_INVALID,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := NewCreateImportTaskLogic(ctx, svcCtx).CreateImportTask(tc.req)
			if err == nil || !errx.IsErrorByPbCode(err, tc.code) {
				t.Fatalf("err = %v, want code %d", err, tc.code)
			}
		})
	}
}

func TestListImportTasksFilterAndPagination(t *testing.T) {
	svcCtx, store, _ := newImportLogicTestContext(t)
	ctx := authctx.WithUserID(context.Background(), "user_1")
	for _, task := range []*model.IecImportTask{
		{LedgerType: model.ImportLedgerTypeDevice, FileName: "a.csv", Status: model.ImportTaskStatusSucceeded, Total: 2},
		{LedgerType: model.ImportLedgerTypePoint, FileName: "b.csv", Status: model.ImportTaskStatusFailed, ErrorMessage: model.NullableString("解析失败")},
		{LedgerType: model.ImportLedgerTypePoint, FileName: "c.csv", Status: model.ImportTaskStatusPending},
	} {
		if err := store.Create(ctx, task); err != nil {
			t.Fatalf("create task: %v", err)
		}
	}
	res, err := NewListImportTasksLogic(ctx, svcCtx).ListImportTasks(&iecscope.ListImportTasksReq{
		PageSize:   2,
		PageNum:    1,
		LedgerType: LedgerType_LEDGER_TYPE_POINT,
	})
	if err != nil {
		t.Fatalf("ListImportTasks: %v", err)
	}
	if res.GetTotal() != 2 || len(res.GetItems()) != 2 || res.GetPageSize() != 2 || res.GetPageNum() != 1 {
		t.Fatalf("res = %+v", res)
	}
	for _, item := range res.GetItems() {
		if item.GetLedgerType() != LedgerType_LEDGER_TYPE_POINT {
			t.Fatalf("unexpected ledger type: %v", item.GetLedgerType())
		}
	}
	failed, err := NewListImportTasksLogic(ctx, svcCtx).ListImportTasks(&iecscope.ListImportTasksReq{
		Statuses: []string{model.ImportTaskStatusFailed},
	})
	if err != nil {
		t.Fatalf("ListImportTasks failed: %v", err)
	}
	if failed.GetTotal() != 1 || failed.GetItems()[0].GetFileName() != "b.csv" || !strings.Contains(failed.GetItems()[0].GetErrorMessage(), "解析失败") {
		t.Fatalf("failed list = %+v", failed)
	}
	multi, err := NewListImportTasksLogic(ctx, svcCtx).ListImportTasks(&iecscope.ListImportTasksReq{
		Statuses: []string{model.ImportTaskStatusFailed, model.ImportTaskStatusPending},
	})
	if err != nil {
		t.Fatalf("ListImportTasks statuses: %v", err)
	}
	if multi.GetTotal() != 2 {
		t.Fatalf("statuses total = %d, want 2", multi.GetTotal())
	}
	for _, item := range multi.GetItems() {
		status := item.GetStatus()
		if status != model.ImportTaskStatusFailed && status != model.ImportTaskStatusPending {
			t.Fatalf("unexpected status in multi filter: %v", status)
		}
	}
	// 默认分页 20，pageNum<=0 回落到 1。
	all, err := NewListImportTasksLogic(ctx, svcCtx).ListImportTasks(&iecscope.ListImportTasksReq{})
	if err != nil {
		t.Fatalf("ListImportTasks default: %v", err)
	}
	if all.GetPageSize() != 20 || all.GetPageNum() != 1 || all.GetTotal() != 3 {
		t.Fatalf("default paging = pageSize %d pageNum %d total %d", all.GetPageSize(), all.GetPageNum(), all.GetTotal())
	}
	if _, err := NewListImportTasksLogic(ctx, svcCtx).ListImportTasks(&iecscope.ListImportTasksReq{PageSize: 101}); err == nil {
		t.Fatal("pageSize > 100 error = nil")
	}
	if _, err := NewListImportTasksLogic(ctx, svcCtx).ListImportTasks(&iecscope.ListImportTasksReq{LedgerType: "invalid"}); err == nil {
		t.Fatal("unknown ledgerType error = nil")
	}
	if _, err := NewListImportTasksLogic(ctx, svcCtx).ListImportTasks(&iecscope.ListImportTasksReq{
		Statuses: []string{"unknown"},
	}); err == nil {
		t.Fatal("unknown statuses error = nil")
	}
}
