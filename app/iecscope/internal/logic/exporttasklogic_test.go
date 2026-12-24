package logic

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/config"
	"zero-service/app/iecscope/internal/exporter"
	"zero-service/app/iecscope/internal/svc"
	"zero-service/common/authctx"
	"zero-service/common/errx"
	"zero-service/common/filex"
	"zero-service/common/gormx"
	"zero-service/model"
	"zero-service/third_party/extproto"
)

func newExportLogicTestContext(t *testing.T) (*svc.ServiceContext, *model.IecExportTaskStore) {
	t.Helper()
	root := t.TempDir()
	dsn := "file:" + t.TempDir() + "/exportlogic.db?_loc=auto&parseTime=true"
	db := gormx.MustOpenWithConf(gormx.Config{DataSource: dsn})
	db.MustAutoMigrate(&model.IecDevice{}, &model.IecDevicePointMapping{}, &model.IecBusinessType{}, &model.IecExportTask{}, &model.IecLink{})
	t.Cleanup(func() {
		if sqlDB, err := db.DB.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	store := model.NewIecExportTaskStore(db)
	deviceStore := model.NewIecDeviceStore(db)
	mappingStore := model.NewDevicePointMappingStore(db)
	manager, err := exporter.NewManager(config.ExportConfig{
		PathPrefix:    "iecscope/tmp/exports",
		BatchSize:     2,
		MaxRows:       1000,
		FileRetention: time.Hour,
	}, root, store, deviceStore, mappingStore)
	if err != nil {
		t.Fatalf("exporter.NewManager: %v", err)
	}
	t.Cleanup(manager.Stop)
	return &svc.ServiceContext{
		Config:                  config.Config{RootPath: root, Export: config.ExportConfig{PathPrefix: "iecscope/tmp/exports"}},
		ExportTaskStore:         store,
		ExportManager:           manager,
		IecDeviceStore:          deviceStore,
		DevicePointMappingStore: mappingStore,
	}, store
}

func TestCreateExportTaskRunsAsyncWithoutAppID(t *testing.T) {
	svcCtx, store := newExportLogicTestContext(t)
	device := &model.IecDevice{Station: "S1", DeviceId: "D1", DeviceName: "设备1", DeptCode: "dept-1"}
	if _, err := svcCtx.IecDeviceStore.Create(context.Background(), device); err != nil {
		t.Fatalf("create device: %v", err)
	}
	ctx := authctx.WithUserID(context.Background(), "user-1")
	res, err := NewCreateExportTaskLogic(ctx, svcCtx).CreateExportTask(&iecscope.CreateExportTaskReq{
		LedgerType: LedgerType_LEDGER_TYPE_DEVICE,
		Format:     LedgerExportFormat_LEDGER_EXPORT_FORMAT_CSV,
	})
	if err != nil {
		t.Fatalf("CreateExportTask: %v", err)
	}
	task := res.GetTask()
	if task.GetId() == "" || task.GetLedgerType() != LedgerType_LEDGER_TYPE_DEVICE ||
		task.GetFormat() != LedgerExportFormat_LEDGER_EXPORT_FORMAT_CSV ||
		!strings.Contains(task.GetFileName(), "设备表台账") || !strings.HasSuffix(task.GetFileName(), ".csv") {
		t.Fatalf("created task = %+v", task)
	}
	if task.GetCreateUser() != "user-1" {
		t.Fatalf("createUser = %q, want user-1", task.GetCreateUser())
	}

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		finished, findErr := store.FindOne(context.Background(), task.GetId())
		if findErr != nil {
			t.Fatalf("find task: %v", findErr)
		}
		if finished.Status == model.ExportTaskStatusSucceeded {
			if finished.CreateUser != "user-1" || finished.UpdateUser != "user-1" ||
				finished.Total != 1 || finished.Exported != 1 || finished.FileSize <= 0 {
				t.Fatalf("finished task = %+v", finished)
			}
			if !strings.HasPrefix(finished.FilePath.String, "iecscope/tmp/exports/") {
				t.Fatalf("filePath = %q", finished.FilePath.String)
			}
			_, fullPath, resolveErr := filex.ResolveStoredPath(svcCtx.Config.RootPath, finished.FilePath.String)
			if resolveErr != nil {
				t.Fatalf("resolve export path: %v", resolveErr)
			}
			if _, statErr := os.Stat(fullPath); statErr != nil {
				t.Fatalf("export file missing: %v", statErr)
			}
			return
		}
		if finished.Status == model.ExportTaskStatusFailed {
			t.Fatalf("task failed: %+v", finished)
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("export task not finished before timeout")
}

func TestCreateExportTaskRejectsWhenPoolFull(t *testing.T) {
	svcCtx, store := newExportLogicTestContext(t)
	for _, id := range []string{"hold-1", "hold-2", "hold-3", "hold-4", "hold-5"} {
		if err := svcCtx.ExportManager.Start(id, func(ctx context.Context) {
			<-ctx.Done()
		}); err != nil {
			t.Fatalf("occupy export pool %s: %v", id, err)
		}
	}
	_, err := NewCreateExportTaskLogic(context.Background(), svcCtx).CreateExportTask(&iecscope.CreateExportTaskReq{
		LedgerType: LedgerType_LEDGER_TYPE_DEVICE,
		Format:     LedgerExportFormat_LEDGER_EXPORT_FORMAT_CSV,
	})
	if !errx.IsErrorByPbCode(err, extproto.Code__1_00_BIZ) || !strings.Contains(err.Error(), "并发数已达上限（5 个）") {
		t.Fatalf("pool full err = %v", err)
	}
	tasks, total, listErr := store.List(context.Background(), model.ExportTaskFilter{}, 1, 10)
	if listErr != nil || total != 1 || len(tasks) != 1 {
		t.Fatalf("failed task list = (%+v,%d,%v)", tasks, total, listErr)
	}
	if tasks[0].Status != model.ExportTaskStatusFailed || !strings.Contains(tasks[0].ErrorMessage.String, "并发数已达上限（5 个）") {
		t.Fatalf("pool full task = %+v", tasks[0])
	}
}

func TestExportFormatFromPbDefaultsToCSV(t *testing.T) {
	cases := []struct {
		value LedgerExportFormat
		want  string
	}{
		{LedgerExportFormat_LEDGER_EXPORT_FORMAT_UNSPECIFIED, model.ExportFormatCSV},
		{LedgerExportFormat_LEDGER_EXPORT_FORMAT_CSV, model.ExportFormatCSV},
		{LedgerExportFormat_LEDGER_EXPORT_FORMAT_XLSX, model.ExportFormatXLSX},
	}
	for _, tc := range cases {
		got, ok := exportFormatFromPb(tc.value)
		if !ok || got != tc.want {
			t.Fatalf("exportFormatFromPb(%v) = (%q, %v), want (%q, true)", tc.value, got, ok, tc.want)
		}
	}
	if got, ok := exportFormatFromPb(LedgerExportFormat("invalid")); ok || got != "" {
		t.Fatalf("exportFormatFromPb(invalid) = (%q, %v), want (\"\", false)", got, ok)
	}
}

func TestCreateExportTaskValidation(t *testing.T) {
	svcCtx, _ := newExportLogicTestContext(t)
	ctx := context.Background()
	cases := []struct {
		name string
		req  *iecscope.CreateExportTaskReq
		code extproto.Code
	}{
		{
			name: "missing ledger type",
			req:  &iecscope.CreateExportTaskReq{},
			code: extproto.Code__1_00_PARAM_INVALID,
		},
		{
			name: "invalid ledger type",
			req:  &iecscope.CreateExportTaskReq{LedgerType: "invalid"},
			code: extproto.Code__1_00_PARAM_INVALID,
		},
		{
			name: "invalid format",
			req:  &iecscope.CreateExportTaskReq{LedgerType: LedgerType_LEDGER_TYPE_DEVICE, Format: "invalid"},
			code: extproto.Code__1_00_PARAM_INVALID,
		},
		{
			name: "point export missing station",
			req: &iecscope.CreateExportTaskReq{
				LedgerType: LedgerType_LEDGER_TYPE_POINT,
			},
			code: extproto.Code__1_00_PARAM_INVALID,
		},
		{
			name: "invalid filter point type",
			req: &iecscope.CreateExportTaskReq{
				LedgerType: LedgerType_LEDGER_TYPE_POINT,
				Filter: &iecscope.ExportFilter{
					StationId:  "S1",
					PointTypes: []PointType{PointType(99)},
				},
			},
			code: extproto.Code__1_00_PARAM_INVALID,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := NewCreateExportTaskLogic(ctx, svcCtx).CreateExportTask(tc.req)
			if err == nil || !errx.IsErrorByPbCode(err, tc.code) {
				t.Fatalf("err = %v, want code %d", err, tc.code)
			}
		})
	}
}

func TestCreateExportTaskAppliesFilter(t *testing.T) {
	svcCtx, store := newExportLogicTestContext(t)
	for _, device := range []*model.IecDevice{
		{Station: "S1", DeviceId: "D1", DeviceName: "变压器A", DeptCode: "dept-1"},
		{Station: "S1", DeviceId: "D2", DeviceName: "开关B", DeptCode: "dept-1"},
	} {
		if _, err := svcCtx.IecDeviceStore.Create(context.Background(), device); err != nil {
			t.Fatalf("create device: %v", err)
		}
	}
	ctx := authctx.WithUserID(context.Background(), "user-1")
	res, err := NewCreateExportTaskLogic(ctx, svcCtx).CreateExportTask(&iecscope.CreateExportTaskReq{
		LedgerType: LedgerType_LEDGER_TYPE_DEVICE,
		Format:     LedgerExportFormat_LEDGER_EXPORT_FORMAT_CSV,
		Filter: &iecscope.ExportFilter{
			StationId: "S1",
			Keyword:   "变压器",
		},
	})
	if err != nil {
		t.Fatalf("CreateExportTask: %v", err)
	}
	taskID := res.GetTask().GetId()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		finished, findErr := store.FindOne(context.Background(), taskID)
		if findErr != nil {
			t.Fatalf("find task: %v", findErr)
		}
		if finished.Status == model.ExportTaskStatusSucceeded {
			if finished.Total != 1 || finished.Exported != 1 {
				t.Fatalf("filtered finished task = %+v", finished)
			}
			return
		}
		if finished.Status == model.ExportTaskStatusFailed {
			t.Fatalf("task failed: %+v", finished)
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("filtered export task not finished before timeout")
}

func TestListExportTasksFilterAndPagination(t *testing.T) {
	svcCtx, store := newExportLogicTestContext(t)
	ctx := context.Background()
	for _, task := range []*model.IecExportTask{
		{LedgerType: model.ImportLedgerTypeDevice, Format: model.ExportFormatXLSX, FileName: "d.xlsx", Status: model.ExportTaskStatusSucceeded, Total: 2, Exported: 2, FilePath: model.NullableString("iecscope/tmp/exports/20261221/d.xlsx")},
		{LedgerType: model.ImportLedgerTypePoint, Format: model.ExportFormatCSV, FileName: "p.csv", Status: model.ExportTaskStatusSucceeded, Total: 3, Exported: 3},
		{LedgerType: model.ImportLedgerTypePoint, Format: model.ExportFormatCSV, FileName: "failed.csv", Status: model.ExportTaskStatusFailed, ErrorMessage: model.NullableString("boom")},
		{LedgerType: model.ImportLedgerTypeDevice, Format: model.ExportFormatXLSX, FileName: "expired.xlsx", Status: model.ExportTaskStatusExpired, Total: 1, Exported: 1},
	} {
		if err := store.Create(ctx, task); err != nil {
			t.Fatalf("create task: %v", err)
		}
	}
	pointSucceeded, err := NewListExportTasksLogic(ctx, svcCtx).ListExportTasks(&iecscope.ListExportTasksReq{
		PageSize:   10,
		PageNum:    1,
		LedgerType: LedgerType_LEDGER_TYPE_POINT,
		Statuses:   []string{model.ExportTaskStatusSucceeded},
	})
	if err != nil {
		t.Fatalf("ListExportTasks point succeeded: %v", err)
	}
	if len(pointSucceeded.GetItems()) != 1 || pointSucceeded.GetItems()[0].GetFileName() != "p.csv" {
		t.Fatalf("point succeeded items = %+v", pointSucceeded.GetItems())
	}
	expired, err := NewListExportTasksLogic(ctx, svcCtx).ListExportTasks(&iecscope.ListExportTasksReq{
		Statuses: []string{model.ExportTaskStatusExpired},
	})
	if err != nil {
		t.Fatalf("ListExportTasks expired: %v", err)
	}
	if len(expired.GetItems()) != 1 || expired.GetItems()[0].GetStatus() != model.ExportTaskStatusExpired {
		t.Fatalf("expired items = %+v", expired.GetItems())
	}
	multi, err := NewListExportTasksLogic(ctx, svcCtx).ListExportTasks(&iecscope.ListExportTasksReq{
		Statuses: []string{model.ExportTaskStatusSucceeded, model.ExportTaskStatusExpired},
	})
	if err != nil {
		t.Fatalf("ListExportTasks statuses: %v", err)
	}
	if multi.GetTotal() != 3 {
		t.Fatalf("statuses total = %d, want 3", multi.GetTotal())
	}
	for _, item := range multi.GetItems() {
		status := item.GetStatus()
		if status != model.ExportTaskStatusSucceeded && status != model.ExportTaskStatusExpired {
			t.Fatalf("unexpected status in multi filter: %v", status)
		}
	}
	all, err := NewListExportTasksLogic(ctx, svcCtx).ListExportTasks(&iecscope.ListExportTasksReq{})
	if err != nil {
		t.Fatalf("ListExportTasks all: %v", err)
	}
	if all.GetTotal() != 4 || all.GetPageSize() != 20 {
		t.Fatalf("all page = total %d size %d", all.GetTotal(), all.GetPageSize())
	}
	// 成功任务返回相对路径供前端申请下载；失败/过期任务无路径。
	foundSucceededPath := false
	for _, item := range all.GetItems() {
		if item.GetFileName() == "d.xlsx" {
			foundSucceededPath = item.GetFilePath() == "iecscope/tmp/exports/20261221/d.xlsx"
		}
		if item.GetStatus() == model.ExportTaskStatusFailed && item.GetFilePath() != "" {
			t.Fatalf("failed task returned filePath: %+v", item)
		}
		if item.GetStatus() == model.ExportTaskStatusExpired && item.GetFilePath() != "" {
			t.Fatalf("expired task returned filePath: %+v", item)
		}
	}
	if !foundSucceededPath {
		t.Fatalf("succeeded task filePath missing in %+v", all.GetItems())
	}
	if _, err := NewListExportTasksLogic(ctx, svcCtx).ListExportTasks(&iecscope.ListExportTasksReq{PageSize: 101}); err == nil {
		t.Fatal("pageSize 101 should fail")
	}
	if _, err := NewListExportTasksLogic(ctx, svcCtx).ListExportTasks(&iecscope.ListExportTasksReq{LedgerType: "invalid"}); err == nil {
		t.Fatal("invalid ledgerType should fail")
	}
	if _, err := NewListExportTasksLogic(ctx, svcCtx).ListExportTasks(&iecscope.ListExportTasksReq{
		Statuses: []string{"unknown"},
	}); err == nil {
		t.Fatal("invalid statuses should fail")
	}
}
