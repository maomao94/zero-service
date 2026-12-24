package logic

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/config"
	"zero-service/app/iecscope/internal/exporter"
	"zero-service/app/iecscope/internal/importer"
	"zero-service/app/iecscope/internal/svc"
	"zero-service/common/antsx"
	"zero-service/common/errx"
	"zero-service/common/gormx"
	"zero-service/common/mqttx/broadcast"
	"zero-service/model"
	"zero-service/third_party/extproto"

	"google.golang.org/protobuf/encoding/protojson"
)

type fakeStopBroadcaster struct {
	onReply func(ctx context.Context, method string, payload []byte) ([]byte, error)
	calls   []string
}

func (f *fakeStopBroadcaster) Broadcast(context.Context, string, []byte) error { return nil }

func (f *fakeStopBroadcaster) BroadcastReply(ctx context.Context, method string, payload []byte, _ time.Duration) ([]byte, error) {
	f.calls = append(f.calls, method)
	if f.onReply != nil {
		return f.onReply(ctx, method, payload)
	}
	return nil, antsx.ErrReplyExpired
}

func (f *fakeStopBroadcaster) AddBroadcastHandler() error             { return nil }
func (f *fakeStopBroadcaster) AddExecutor(string, broadcast.Executor) {}
func (f *fakeStopBroadcaster) ConsumeBroadcast(context.Context, []byte, string, string) error {
	return nil
}

func newStopTestDB(t *testing.T) *gormx.DB {
	t.Helper()
	dsn := "file:" + t.TempDir() + "/stoptask.db?_loc=auto&parseTime=true"
	db := gormx.MustOpenWithConf(gormx.Config{DataSource: dsn})
	db.MustAutoMigrate(&model.IecDevice{}, &model.IecDevicePointMapping{}, &model.IecBusinessType{}, &model.IecImportTask{}, &model.IecExportTask{}, &model.IecLink{})
	t.Cleanup(func() {
		if sqlDB, err := db.DB.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	return db
}

func TestStopImportTaskLocalCancelsAndCleansTemp(t *testing.T) {
	db := newStopTestDB(t)
	taskStore := model.NewIecImportTaskStore(db)
	started := make(chan struct{}, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		flusher, _ := w.(http.Flusher)
		_, _ = w.Write([]byte("场站,设备ID,设备名称,设备类型,机构编码\n"))
		if flusher != nil {
			flusher.Flush()
		}
		started <- struct{}{}
		<-r.Context().Done()
	}))
	defer server.Close()
	root := t.TempDir()
	manager, err := importer.NewManager(config.ImportConfig{
		PathPrefix:      "iecscope/test/import",
		MaxFileBytes:    1 << 20,
		DownloadTimeout: 10 * time.Second,
		MaxRows:         1000,
	}, root, taskStore, model.NewIecDeviceStore(db), model.NewDevicePointMappingStore(db), nil)
	if err != nil {
		t.Fatalf("importer.NewManager: %v", err)
	}
	t.Cleanup(manager.Stop)
	task := &model.IecImportTask{
		CreateUser: "user_1",
		LedgerType: model.ImportLedgerTypeDevice,
		FileName:   "slow.csv",
		FileUrl:    server.URL + "/slow.csv",
	}
	if err := taskStore.Create(context.Background(), task); err != nil {
		t.Fatalf("create import task: %v", err)
	}
	if err := manager.Enqueue(task.Id); err != nil {
		t.Fatalf("enqueue import task failed: %v", err)
	}
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("import download did not start")
	}
	svcCtx := &svc.ServiceContext{ImportTaskStore: taskStore, ImportManager: manager}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	res, err := NewStopImportTaskLogic(ctx, svcCtx).StopImportTask(&iecscope.StopImportTaskReq{Id: task.Id})
	if err != nil {
		t.Fatalf("StopImportTask: %v", err)
	}
	if res.GetTask().GetStatus() != model.ImportTaskStatusStopped || res.GetTask().GetErrorMessage() != "用户手动停止任务" {
		t.Fatalf("stop import res = %+v", res.GetTask())
	}
	files, err := listFiles(root)
	if err != nil {
		t.Fatalf("list files: %v", err)
	}
	if len(files) != 0 {
		t.Fatalf("stopped import left files: %v", files)
	}
}

func TestStopExportTaskBroadcastsToOwnerInstance(t *testing.T) {
	db := newStopTestDB(t)
	store := model.NewIecExportTaskStore(db)
	deviceStore := model.NewIecDeviceStore(db)
	mappingStore := model.NewDevicePointMappingStore(db)
	now := time.Now()
	devices := make([]model.IecDevice, 0, 3000)
	for i := 0; i < 3000; i++ {
		device := model.IecDevice{
			Station:    "S1",
			DeviceId:   fmt.Sprintf("D%05d", i),
			DeviceName: fmt.Sprintf("设备%d", i),
			DeviceType: "一次设备",
			DeptCode:   "dept-1",
		}
		device.CreateTime, device.UpdateTime = now, now
		devices = append(devices, device)
	}
	if err := db.CreateInBatches(&devices, 500).Error; err != nil {
		t.Fatalf("create devices: %v", err)
	}
	root := t.TempDir()
	cfg := config.ExportConfig{
		PathPrefix:    "iecscope/test/exports",
		BatchSize:     1,
		MaxRows:       100000,
		StaleAfter:    time.Hour,
		FileRetention: time.Hour,
	}
	ownerManager, err := exporter.NewManager(cfg, root, store, deviceStore, mappingStore)
	if err != nil {
		t.Fatalf("owner exporter.NewManager: %v", err)
	}
	t.Cleanup(ownerManager.Stop)
	remoteManager, err := exporter.NewManager(cfg, root, store, deviceStore, mappingStore)
	if err != nil {
		t.Fatalf("remote exporter.NewManager: %v", err)
	}
	t.Cleanup(remoteManager.Stop)

	task := &model.IecExportTask{
		CreateUser: "user_1",
		UpdateUser: "user_1",
		LedgerType: model.ImportLedgerTypeDevice,
		Format:     model.ExportFormatCSV,
		FileName:   "slow.csv",
		Status:     model.ExportTaskStatusPending,
	}
	if err := store.Create(context.Background(), task); err != nil {
		t.Fatalf("create export task: %v", err)
	}
	if err := ownerManager.Enqueue(task.Id); err != nil {
		t.Fatalf("enqueue export task failed: %v", err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		current, findErr := store.FindOne(context.Background(), task.Id)
		if findErr != nil {
			t.Fatalf("find export task: %v", findErr)
		}
		if current.Status == model.ExportTaskStatusRunning && current.Exported > 0 {
			break
		}
		if current.Status == model.ExportTaskStatusSucceeded || current.Status == model.ExportTaskStatusFailed {
			t.Fatalf("export finished before stop: %+v", current)
		}
		if time.Now().After(deadline) {
			t.Fatalf("export did not start in time: %+v", current)
		}
		time.Sleep(5 * time.Millisecond)
	}
	bc := &fakeStopBroadcaster{
		onReply: func(ctx context.Context, method string, payload []byte) ([]byte, error) {
			if method != iecscope.IecScope_StopExportTask_FullMethodName {
				t.Fatalf("broadcast method = %q", method)
			}
			in := &iecscope.StopExportTaskReq{}
			if err := protojson.Unmarshal(payload, in); err != nil {
				return nil, err
			}
			handled, stopErr := ownerManager.StopTask(ctx, in.GetId())
			if stopErr != nil || !handled {
				t.Fatalf("owner StopTask = (%v,%v)", handled, stopErr)
			}
			return protojson.Marshal(&iecscope.StopExportTaskRes{})
		},
	}
	svcCtx := &svc.ServiceContext{
		ExportTaskStore:         store,
		ExportManager:           remoteManager,
		Broadcaster:             bc,
		IecDeviceStore:          deviceStore,
		DevicePointMappingStore: mappingStore,
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	res, err := NewStopExportTaskLogic(ctx, svcCtx).StopExportTask(&iecscope.StopExportTaskReq{Id: task.Id})
	if err != nil {
		t.Fatalf("StopExportTask: %v", err)
	}
	if len(bc.calls) != 1 {
		t.Fatalf("broadcast calls = %v", bc.calls)
	}
	if res.GetTask().GetStatus() != model.ExportTaskStatusStopped || res.GetTask().GetErrorMessage() != "用户手动停止任务" {
		t.Fatalf("stop export res = %+v", res.GetTask())
	}
	files, err := listFiles(root)
	if err != nil {
		t.Fatalf("list files: %v", err)
	}
	if len(files) != 0 {
		t.Fatalf("stopped export left files: %v", files)
	}
}

func TestStopExportTaskBroadcastExpiredReturnsError(t *testing.T) {
	db := newStopTestDB(t)
	store := model.NewIecExportTaskStore(db)
	deviceStore := model.NewIecDeviceStore(db)
	mappingStore := model.NewDevicePointMappingStore(db)
	manager, err := exporter.NewManager(config.ExportConfig{
		PathPrefix:    "iecscope/test/exports",
		BatchSize:     1,
		MaxRows:       100,
		StaleAfter:    time.Hour,
		FileRetention: time.Hour,
	}, t.TempDir(), store, deviceStore, mappingStore)
	if err != nil {
		t.Fatalf("exporter.NewManager: %v", err)
	}
	t.Cleanup(manager.Stop)
	task := &model.IecExportTask{
		CreateUser: "user_1",
		UpdateUser: "user_1",
		LedgerType: model.ImportLedgerTypeDevice,
		Format:     model.ExportFormatCSV,
		FileName:   "done.csv",
		Status:     model.ExportTaskStatusRunning,
	}
	if err := store.Create(context.Background(), task); err != nil {
		t.Fatalf("create export task: %v", err)
	}
	bc := &fakeStopBroadcaster{
		onReply: func(_ context.Context, _ string, _ []byte) ([]byte, error) {
			if finishErr := store.Finish(context.Background(), task.Id, model.ExportTaskResult{
				Status:     model.ExportTaskStatusSucceeded,
				UpdateUser: "user_1",
				Total:      1,
				Exported:   1,
				FileSize:   10,
				FilePath:   "iecscope/test/exports/done.csv",
				ExpiresAt:  time.Now().Add(time.Hour),
			}); finishErr != nil {
				t.Fatalf("finish export task: %v", finishErr)
			}
			return nil, antsx.ErrReplyExpired
		},
	}
	svcCtx := &svc.ServiceContext{
		ExportTaskStore:         store,
		ExportManager:           manager,
		Broadcaster:             bc,
		IecDeviceStore:          deviceStore,
		DevicePointMappingStore: mappingStore,
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if _, err := NewStopExportTaskLogic(ctx, svcCtx).StopExportTask(&iecscope.StopExportTaskReq{Id: task.Id}); !errx.IsErrorByPbCode(err, extproto.Code__1_00_BIZ_STATE) {
		t.Fatalf("broadcast expired stop err = %v, want biz state error", err)
	}
}

func TestStopTaskValidation(t *testing.T) {
	svcCtx, importStore, _ := newImportLogicTestContext(t)
	_, exportStore := newExportLogicTestContext(t)
	ctx := context.Background()
	if _, err := NewStopImportTaskLogic(ctx, svcCtx).StopImportTask(&iecscope.StopImportTaskReq{}); !errx.IsErrorByPbCode(err, extproto.Code__1_00_PARAM_MISSING) {
		t.Fatalf("missing id err = %v", err)
	}
	if _, err := NewStopImportTaskLogic(ctx, svcCtx).StopImportTask(&iecscope.StopImportTaskReq{Id: "not-exist"}); !errx.IsErrorByPbCode(err, extproto.Code__1_00_RECORD_NOT_EXIST) {
		t.Fatalf("not exist import err = %v", err)
	}
	if _, err := NewStopExportTaskLogic(ctx, &svc.ServiceContext{ExportTaskStore: exportStore}).StopExportTask(&iecscope.StopExportTaskReq{Id: "not-exist"}); !errx.IsErrorByPbCode(err, extproto.Code__1_00_INTERNAL) {
		t.Fatalf("uninitialized export manager err = %v", err)
	}
	succeeded := &model.IecImportTask{
		LedgerType: model.ImportLedgerTypeDevice,
		FileName:   "done.csv",
		Status:     model.ImportTaskStatusSucceeded,
	}
	if err := importStore.Create(ctx, succeeded); err != nil {
		t.Fatalf("create succeeded task: %v", err)
	}
	if _, err := NewStopImportTaskLogic(ctx, svcCtx).StopImportTask(&iecscope.StopImportTaskReq{Id: succeeded.Id}); !errx.IsErrorByPbCode(err, extproto.Code__1_00_BIZ_STATE) {
		t.Fatalf("succeeded import stop err = %v", err)
	}
}

func listFiles(root string) ([]string, error) {
	var files []string
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if !d.IsDir() {
			files = append(files, path)
		}
		return nil
	})
	return files, err
}
