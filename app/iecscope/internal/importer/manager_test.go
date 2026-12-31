package importer

import (
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"zero-service/app/ieccaller/ieccaller"
	"zero-service/app/iecscope/internal/config"
	"zero-service/common/carbonx"
	"zero-service/common/filex"
	"zero-service/common/gormx"
	"zero-service/common/iec104/util"
	"zero-service/model"
)

func newImporterTestDB(t *testing.T) *gormx.DB {
	t.Helper()
	dsn := "file:" + t.TempDir() + "/importer.db?_loc=auto&parseTime=true&_busy_timeout=5000&_journal_mode=WAL"
	db := gormx.MustOpenWithConf(gormx.Config{DataSource: dsn})
	db.MustAutoMigrate(&model.IecDevice{}, &model.IecDevicePointMapping{}, &model.IecBusinessType{}, &model.IecImportTask{}, &model.IecLink{})
	t.Cleanup(func() {
		if sqlDB, err := db.DB.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	return db
}

func writeImportSourceFile(t *testing.T, root, relPath, content string) sql.NullString {
	t.Helper()
	_, fullPath, err := filex.ResolveStoredPath(root, relPath)
	if err != nil {
		t.Fatalf("resolve import source %s: %v", relPath, err)
	}
	if err := os.MkdirAll(filepath.Dir(fullPath), 0o755); err != nil {
		t.Fatalf("mkdir import source %s: %v", relPath, err)
	}
	if err := os.WriteFile(fullPath, []byte(content), 0o644); err != nil {
		t.Fatalf("write import source %s: %v", relPath, err)
	}
	return model.NullableString(relPath)
}

func waitImportTask(t *testing.T, store *model.IecImportTaskStore, id string) *model.IecImportTask {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		task, err := store.FindOne(context.Background(), id)
		if err != nil {
			t.Fatalf("find task: %v", err)
		}
		if task.Status == model.ImportTaskStatusSucceeded || task.Status == model.ImportTaskStatusFailed {
			return task
		}
		time.Sleep(10 * time.Millisecond)
	}
	task, _ := store.FindOne(context.Background(), id)
	t.Fatalf("task %s not finished: %+v", id, task)
	return nil
}

func TestManagerSweepMarksStaleTasksFailed(t *testing.T) {
	db := newImporterTestDB(t)
	ctx := context.Background()
	taskStore := model.NewIecImportTaskStore(db)
	staleTask := &model.IecImportTask{
		Status:     model.ImportTaskStatusRunning,
		LedgerType: model.ImportLedgerTypeDevice,
		FileName:   "old.csv",
		FileUrl:    "http://127.0.0.1:1/old.csv",
	}
	if err := taskStore.Create(ctx, staleTask); err != nil {
		t.Fatalf("create stale task: %v", err)
	}
	if err := db.Model(&model.IecImportTask{}).Where("id = ?", staleTask.Id).UpdateColumn("update_time", time.Now().Add(-2*time.Hour)).Error; err != nil {
		t.Fatalf("make task stale: %v", err)
	}

	manager, err := NewManager(config.ImportConfig{
		StaleAfter:    time.Hour,
		SweepInterval: 20 * time.Millisecond,
	}, t.TempDir(), taskStore, db, nil)
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	defer manager.Stop()

	deadline := time.Now().Add(5 * time.Second)
	for {
		recovered, err := taskStore.FindOne(ctx, staleTask.Id)
		if err == nil && recovered.Status == model.ImportTaskStatusFailed {
			if !strings.Contains(recovered.ErrorMessage.String, "长时间未完成") {
				t.Fatalf("stale task = %+v", recovered)
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("stale task not failed by sweep, task=%+v err=%v", recovered, err)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestManagerImportsDeviceAndPointLedgers(t *testing.T) {
	db := newImporterTestDB(t)
	ctx := context.Background()
	taskStore := model.NewIecImportTaskStore(db)
	mappingStore := model.NewDevicePointMappingStore(db)
	if err := db.Create(&model.IecBusinessType{Code: "telemetry", Name: "遥测", Enabled: 1}).Error; err != nil {
		t.Fatalf("create business type: %v", err)
	}
	links := []model.IecLink{
		{Station: "S1", LinkKey: "link-1", LinkId: util.LinkIDFromKey("link-1"), Host: "10.0.0.1", Port: 2404},
		{Station: "S1", LinkKey: "link-2", LinkId: util.LinkIDFromKey("link-2"), Host: "10.0.0.2", Port: 2404},
		{Station: "S1", LinkKey: "link-3", LinkId: util.LinkIDFromKey("link-3"), Host: "10.0.0.3", Port: 2404},
	}
	if err := db.Create(&links).Error; err != nil {
		t.Fatalf("create links: %v", err)
	}

	var mu sync.Mutex
	files := map[string]string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		content, ok := files[r.URL.Path]
		mu.Unlock()
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(content))
	}))
	defer server.Close()

	root := t.TempDir()
	putFile := func(httpPath, content string) sql.NullString {
		mu.Lock()
		files[httpPath] = content
		mu.Unlock()
		return model.NullableString(strings.TrimPrefix(httpPath, "/"))
	}
	cfg := config.ImportConfig{
		PathPrefix:      "iecscope/test/import",
		MaxFileBytes:    1 << 20,
		DownloadTimeout: 5 * time.Second,
		MaxRows:         1000,
		StaleAfter:      time.Hour,
	}
	manager, err := NewManager(cfg, root, taskStore, db, nil)
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	defer manager.Stop()

	deviceSource := putFile("/device.csv", "场站,设备ID,设备名称,设备类型,机构编码\nS1,D1,设备1,一次设备,dept-1\nS1,D2,设备2,一次设备,dept-2\n")
	deviceTask := &model.IecImportTask{
		CreateUser:     "app_import",
		UpdateUser:     "app_import",
		LedgerType:     model.ImportLedgerTypeDevice,
		FileName:       "设备台账.csv",
		FileUrl:        server.URL + "/device.csv?ticket=secret",
		SourceFilePath: deviceSource,
	}
	if err := taskStore.Create(ctx, deviceTask); err != nil {
		t.Fatalf("create device task: %v", err)
	}
	manager.Enqueue(deviceTask.Id)
	finished := waitImportTask(t, taskStore, deviceTask.Id)
	if finished.Status != model.ImportTaskStatusSucceeded {
		t.Fatalf("device task = %+v", finished)
	}
	if finished.Total != 2 || finished.Created != 2 || finished.Updated != 0 || finished.Skipped != 0 {
		t.Fatalf("device counts = %+v", finished)
	}
	if finished.FileUrl != server.URL+"/device.csv?ticket=secret" || finished.ErrorMessage.String != "" || !finished.StartedAt.Valid || !finished.FinishedAt.Valid {
		t.Fatalf("device task metadata = %+v", finished)
	}
	var devices []model.IecDevice
	if err := db.Order("device_id ASC").Find(&devices).Error; err != nil || len(devices) != 2 {
		t.Fatalf("devices = %v, err=%v", devices, err)
	}
	if devices[0].DeviceName != "设备1" || devices[0].CreateUser != "app_import" {
		t.Fatalf("device D1 = %+v", devices[0])
	}

	// 更新已有设备 + 新增设备 + 重复覆盖跳过。
	updateSource := putFile("/device-update.csv", "场站,设备ID,设备名称,设备类型,机构编码\nS1,D1,设备1-旧,一次设备,dept-1\nS1,D1,设备1-最终,一次设备,dept-9\nS1,D3,设备3,一次设备,dept-3\n")
	updateTask := &model.IecImportTask{
		CreateUser:     "app_import",
		UpdateUser:     "app_import",
		LedgerType:     model.ImportLedgerTypeDevice,
		FileName:       "设备台账更新.csv",
		FileUrl:        server.URL + "/device-update.csv",
		SourceFilePath: updateSource,
	}
	if err := taskStore.Create(ctx, updateTask); err != nil {
		t.Fatalf("create update task: %v", err)
	}
	manager.Enqueue(updateTask.Id)
	finished = waitImportTask(t, taskStore, updateTask.Id)
	if finished.Status != model.ImportTaskStatusSucceeded || finished.Total != 3 || finished.Created != 1 || finished.Updated != 1 || finished.Skipped != 1 {
		t.Fatalf("update task = %+v", finished)
	}
	var d1 model.IecDevice
	if err := db.Where("station = ? AND device_id = ?", "S1", "D1").First(&d1).Error; err != nil || d1.DeviceName != "设备1-最终" || d1.DeptCode != "dept-9" {
		t.Fatalf("updated D1 = %+v, err=%v", d1, err)
	}

	// 点表台账：引用已存在设备，验证 enable_push=0 与点位类型落库。
	pointHeader := "场站,链路业务键,COA,IOA,设备ID,点位名称,业务类型编码,点位类型,允许推送,备注,扩展1,扩展2,扩展3,扩展4,扩展5,机构编码\n"
	pointRows := "S1,link-1,1,101,D1,点位1,telemetry,7,0,备注,alarm,,,,,dept-1\n" +
		"S1,link-1,2,102,,点位2,,1,1,,,,,,,dept-1\n"
	pointSource := putFile("/point.csv", pointHeader+pointRows)
	pointTask := &model.IecImportTask{
		CreateUser:     "app_import",
		UpdateUser:     "app_import",
		LedgerType:     model.ImportLedgerTypePoint,
		FileName:       "点表台账.csv",
		FileUrl:        server.URL + "/point.csv",
		SourceFilePath: pointSource,
	}
	if err := taskStore.Create(ctx, pointTask); err != nil {
		t.Fatalf("create point task: %v", err)
	}
	manager.Enqueue(pointTask.Id)
	finished = waitImportTask(t, taskStore, pointTask.Id)
	if finished.Status != model.ImportTaskStatusSucceeded || finished.Total != 2 || finished.Created != 2 || finished.Updated != 0 {
		t.Fatalf("point task = %+v", finished)
	}
	firstPointID := util.PointID(util.LinkIDFromKey("link-1"), 1, 101)
	firstPoint, err := mappingStore.FindOneByPointID(ctx, firstPointID)
	if err != nil {
		t.Fatalf("find imported point: %v", err)
	}
	if firstPoint.PointType != 7 || firstPoint.EnablePush != 0 || firstPoint.PointName.String != "点位1" || firstPoint.Ext1.String != "alarm" {
		t.Fatalf("first point = %+v", firstPoint)
	}
	if firstPoint.CreateUser != "app_import" || firstPoint.UpdateUser != "app_import" {
		t.Fatalf("first point users = %q/%q", firstPoint.CreateUser, firstPoint.UpdateUser)
	}

	// 点位引用不存在设备：忽略该行并生成问题明细，不影响有效行写入。
	missingDeviceSource := putFile("/point-missing-device.csv", pointHeader+
		"S1,link-2,1,201,D404,点位X,telemetry,7,,,,,,,,dept-1\n"+
		"S1,link-2,1,202,D1,点位有效,telemetry,1,,,,,,,,dept-1\n")
	ignoredDeviceTask := &model.IecImportTask{
		CreateUser:     "app_import",
		LedgerType:     model.ImportLedgerTypePoint,
		FileName:       "缺失设备点表.csv",
		FileUrl:        server.URL + "/point-missing-device.csv?ticket=secret-fail",
		SourceFilePath: missingDeviceSource,
	}
	if err := taskStore.Create(ctx, ignoredDeviceTask); err != nil {
		t.Fatalf("create ignored device task: %v", err)
	}
	manager.Enqueue(ignoredDeviceTask.Id)
	finished = waitImportTask(t, taskStore, ignoredDeviceTask.Id)
	if finished.Status != model.ImportTaskStatusSucceeded || finished.Total != 2 || finished.Created != 1 || finished.Ignored != 1 || !finished.ErrorFilePath.Valid {
		t.Fatalf("missing device task = %+v", finished)
	}
	if !strings.HasPrefix(finished.ErrorFilePath.String, "iecscope/test/import/") || !strings.HasSuffix(finished.ErrorFilePath.String, "-error.xlsx") {
		t.Fatalf("error file path = %q", finished.ErrorFilePath.String)
	}
	if finished.FileUrl != server.URL+"/point-missing-device.csv?ticket=secret-fail" || strings.Contains(finished.ErrorMessage.String, "secret-fail") {
		t.Fatalf("task should retain audit url but not leak secret in error: %+v", finished)
	}
	missingPointID := util.PointID(util.LinkIDFromKey("link-2"), 1, 201)
	if _, err := mappingStore.FindOneByPointID(ctx, missingPointID); err == nil {
		t.Fatal("mapping for missing device was inserted, want ignored")
	}
	validPointID := util.PointID(util.LinkIDFromKey("link-2"), 1, 202)
	if _, err := mappingStore.FindOneByPointID(ctx, validPointID); err != nil {
		t.Fatalf("valid mapping not inserted: %v", err)
	}
	errorRows := readImportErrorFile(t, root, finished.ErrorFilePath.String)
	if len(errorRows) != 2 || errorRows[1].Cells[0] != "2" || !strings.Contains(strings.Join(errorRows[1].Cells, "|"), "设备 D404") {
		t.Fatalf("missing device error file rows = %+v", errorRows)
	}
	// 业务类型必须来自已配置且启用的业务类型字典；非法行忽略且导出问题文件。
	invalidTypeSource := putFile("/point-invalid-business-type.csv", pointHeader+
		"S1,link-3,1,301,,非法业务类型点位,not-configured,1,,,,,,,,dept-1\n")
	invalidTypeTask := &model.IecImportTask{
		CreateUser:     "app_import",
		LedgerType:     model.ImportLedgerTypePoint,
		FileName:       "非法业务类型点表.csv",
		FileUrl:        server.URL + "/point-invalid-business-type.csv",
		SourceFilePath: invalidTypeSource,
	}
	if err := taskStore.Create(ctx, invalidTypeTask); err != nil {
		t.Fatalf("create invalid business type task: %v", err)
	}
	manager.Enqueue(invalidTypeTask.Id)
	finished = waitImportTask(t, taskStore, invalidTypeTask.Id)
	if finished.Status != model.ImportTaskStatusSucceeded || finished.Total != 1 || finished.Ignored != 1 || finished.Created != 0 || !finished.ErrorFilePath.Valid {
		t.Fatalf("invalid business type task = %+v", finished)
	}
	invalidTypePointID := util.PointID(util.LinkIDFromKey("link-3"), 1, 301)
	if _, err := mappingStore.FindOneByPointID(ctx, invalidTypePointID); err == nil {
		t.Fatal("mapping for invalid business type was inserted, want ignored")
	}
	errorRows = readImportErrorFile(t, root, finished.ErrorFilePath.String)
	if len(errorRows) != 2 || errorRows[1].Cells[0] != "2" || !strings.Contains(strings.Join(errorRows[1].Cells, "|"), "not-configured") {
		t.Fatalf("invalid business type error file rows = %+v", errorRows)
	}

	// 设备表格式非法行跳过，合法行正常写入。
	mixedSource := putFile("/device-mixed.csv", "场站,设备ID,设备名称,设备类型,机构编码\nS1,D 4,坏设备,一次设备,dept-1\nS1,D5,好设备,一次设备,dept-1\n")
	mixedTask := &model.IecImportTask{
		CreateUser:     "app_import",
		LedgerType:     model.ImportLedgerTypeDevice,
		FileName:       "混合设备台账.csv",
		FileUrl:        server.URL + "/device-mixed.csv",
		SourceFilePath: mixedSource,
	}
	if err := taskStore.Create(ctx, mixedTask); err != nil {
		t.Fatalf("create mixed device task: %v", err)
	}
	manager.Enqueue(mixedTask.Id)
	finished = waitImportTask(t, taskStore, mixedTask.Id)
	if finished.Status != model.ImportTaskStatusSucceeded || finished.Total != 2 || finished.Created != 1 || finished.Ignored != 1 || !finished.ErrorFilePath.Valid {
		t.Fatalf("mixed device task = %+v", finished)
	}
	var d5 model.IecDevice
	if err := db.Where("station = ? AND device_id = ?", "S1", "D5").First(&d5).Error; err != nil {
		t.Fatalf("valid device D5 not inserted: %v", err)
	}
	errorRows = readImportErrorFile(t, root, finished.ErrorFilePath.String)
	if len(errorRows) != 2 || errorRows[1].Cells[0] != "2" || !strings.Contains(strings.Join(errorRows[1].Cells, "|"), "设备ID") {
		t.Fatalf("mixed device error file rows = %+v", errorRows)
	}

	// 已有设备和点位缺机构时不能被覆盖，整列缺失也必须产出可下载的错误明细。
	for _, tc := range []struct {
		name   string
		ledger string
		data   string
		marker string
	}{
		{"device-dept.csv", model.ImportLedgerTypeDevice, "场站,设备ID,设备名称,设备类型,机构编码\nS1,D1,无机构设备,一次设备,  \n", "无机构设备"},
		{"point-dept.csv", model.ImportLedgerTypePoint, "场站,链路业务键,COA,IOA,点位类型,点位名称\nS1,link-1,1,101,7,无机构点位\n", "无机构点位"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			task := &model.IecImportTask{CreateUser: "app_import", LedgerType: tc.ledger, FileName: tc.name, FileUrl: server.URL + "/" + tc.name, SourceFilePath: putFile("/"+tc.name, tc.data)}
			if err := taskStore.Create(ctx, task); err != nil {
				t.Fatal(err)
			}
			if err := manager.Enqueue(task.Id); err != nil {
				t.Fatal(err)
			}
			result := waitImportTask(t, taskStore, task.Id)
			if result.Status != model.ImportTaskStatusSucceeded || result.Ignored != 1 || result.Updated != 0 || result.Created != 0 || !result.ErrorFilePath.Valid {
				t.Fatalf("invalid dept task: %+v", result)
			}
			rows := readImportErrorFile(t, root, result.ErrorFilePath.String)
			if len(rows) != 2 || rows[1].Cells[0] != "2" || !strings.Contains(strings.Join(rows[1].Cells, "|"), tc.marker) || !strings.Contains(strings.Join(rows[1].Cells, "|"), "机构编码不能为空") {
				t.Fatalf("unexpected error file: %+v", rows)
			}
		})
	}

}

type fakeCacheClearer struct {
	mu      sync.Mutex
	keys    []string
	devices []*ieccaller.DeviceInfo
}

func (f *fakeCacheClearer) ClearPointMappingCache(_ context.Context, req *ieccaller.ClearPointMappingCacheReq) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.keys = append(f.keys, req.GetKeys()...)
	f.devices = append(f.devices, req.GetDeviceInfos()...)
	return nil
}

func (f *fakeCacheClearer) snapshot() ([]string, []*ieccaller.DeviceInfo) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.keys...), append([]*ieccaller.DeviceInfo(nil), f.devices...)
}

func waitForCacheClear(t *testing.T, f *fakeCacheClearer, ready func(keys []string, devices []*ieccaller.DeviceInfo) bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		keys, devices := f.snapshot()
		if ready(keys, devices) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("cache clear not finished in time: keys=%v devices=%+v", keys, devices)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestManagerArchivesSourceToMountedVolume(t *testing.T) {
	db := newImporterTestDB(t)
	ctx := context.Background()
	taskStore := model.NewIecImportTaskStore(db)
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		switch r.URL.Path {
		case "/ledger/device.csv":
			_, _ = w.Write([]byte("场站,设备ID,设备名称,设备类型,机构编码\nS1,D1,设备1,一次设备,dept-1\n"))
		case "/ledger/external.csv":
			_, _ = w.Write([]byte("场站,设备ID,设备名称,设备类型,机构编码\nEXT,D1,外部设备,一次设备,dept-ext\n"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	root := t.TempDir()
	manager, err := NewManager(config.ImportConfig{
		PathPrefix:      "iecscope/test/import",
		MaxFileBytes:    1 << 20,
		DownloadTimeout: 5 * time.Second,
		MaxRows:         1000,
	}, root, taskStore, db, nil)
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	defer manager.Stop()

	// 任意 http/https 绝对地址统一流式下载到共享卷后再解析。
	firstTask := &model.IecImportTask{
		CreateUser: "app_import",
		LedgerType: model.ImportLedgerTypeDevice,
		FileName:   "device.csv",
		FileUrl:    server.URL + "/ledger/device.csv?ticket=secret",
	}
	if err := taskStore.Create(ctx, firstTask); err != nil {
		t.Fatalf("create first task: %v", err)
	}
	if err := manager.Enqueue(firstTask.Id); err != nil {
		t.Fatalf("enqueue first task failed: %v", err)
	}
	finished := waitImportTask(t, taskStore, firstTask.Id)
	if finished.Status != model.ImportTaskStatusSucceeded || finished.Created != 1 {
		t.Fatalf("first source task = %+v", finished)
	}
	if requests.Load() != 1 {
		t.Fatalf("first download requests = %d, want 1", requests.Load())
	}
	if !finished.SourceFilePath.Valid || !strings.HasPrefix(finished.SourceFilePath.String, "iecscope/test/import/") || !strings.HasSuffix(finished.SourceFilePath.String, "-source.csv") {
		t.Fatalf("sourceFilePath = %q", finished.SourceFilePath.String)
	}
	_, archivedFull, err := filex.ResolveStoredPath(root, finished.SourceFilePath.String)
	if err != nil {
		t.Fatalf("resolve archived source: %v", err)
	}
	archived, err := os.ReadFile(archivedFull)
	if err != nil || !strings.Contains(string(archived), "S1,D1,设备1,一次设备,dept-1") {
		t.Fatalf("archived content = (%q,%v)", string(archived), err)
	}

	secondTask := &model.IecImportTask{
		CreateUser: "user_1",
		LedgerType: model.ImportLedgerTypeDevice,
		FileName:   "external.csv",
		FileUrl:    server.URL + "/ledger/external.csv?signature=secret",
	}
	if err := taskStore.Create(ctx, secondTask); err != nil {
		t.Fatalf("create second task: %v", err)
	}
	manager.Enqueue(secondTask.Id)
	finished = waitImportTask(t, taskStore, secondTask.Id)
	if finished.Status != model.ImportTaskStatusSucceeded || finished.Created != 1 {
		t.Fatalf("second source task = %+v", finished)
	}
	if requests.Load() != 2 {
		t.Fatalf("total download requests = %d, want 2", requests.Load())
	}

	missingTask := &model.IecImportTask{
		CreateUser: "app_import",
		LedgerType: model.ImportLedgerTypeDevice,
		FileName:   "missing.csv",
		FileUrl:    server.URL + "/ledger/missing.csv",
	}
	if err := taskStore.Create(ctx, missingTask); err != nil {
		t.Fatalf("create missing task: %v", err)
	}
	manager.Enqueue(missingTask.Id)
	finished = waitImportTask(t, taskStore, missingTask.Id)
	if finished.Status != model.ImportTaskStatusFailed || !strings.Contains(finished.ErrorMessage.String, "下载台账文件失败") {
		t.Fatalf("missing source task = %+v", finished)
	}
	if finished.SourceFilePath.Valid {
		t.Fatalf("failed download should not keep source path: %+v", finished)
	}
}

func TestManagerClearsPointMappingCacheForDeviceAndPointImports(t *testing.T) {
	db := newImporterTestDB(t)
	ctx := context.Background()
	taskStore := model.NewIecImportTaskStore(db)
	if err := db.Create(&model.IecLink{
		Station: "S1", LinkKey: "link-1", LinkId: util.LinkIDFromKey("link-1"), Host: "10.0.0.1", Port: 2404,
	}).Error; err != nil {
		t.Fatalf("create link: %v", err)
	}
	clearer := &fakeCacheClearer{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/device.csv":
			_, _ = w.Write([]byte("场站,设备ID,设备名称,设备类型,机构编码\nS1,D1,设备1,一次设备,dept-1\nS1,D2,设备2,一次设备,dept-2\n"))
		case "/point.csv":
			_, _ = w.Write([]byte("场站,链路业务键,COA,IOA,点位类型,机构编码\nS1,link-1,1,101,1,dept-1\n"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	root := t.TempDir()
	deviceSource := writeImportSourceFile(t, root, "device.csv", "场站,设备ID,设备名称,设备类型,机构编码\nS1,D1,设备1,一次设备,dept-1\nS1,D2,设备2,一次设备,dept-2\n")
	pointSource := writeImportSourceFile(t, root, "point.csv", "场站,链路业务键,COA,IOA,点位类型,机构编码\nS1,link-1,1,101,1,dept-1\n")
	manager, err := NewManager(config.ImportConfig{
		PathPrefix:      "iecscope/test/import",
		MaxFileBytes:    1 << 20,
		DownloadTimeout: 5 * time.Second,
		MaxRows:         1000,
	}, root, taskStore, db, clearer)
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	defer manager.Stop()

	deviceTask := &model.IecImportTask{
		CreateUser:     "app_import",
		LedgerType:     model.ImportLedgerTypeDevice,
		FileName:       "device.csv",
		FileUrl:        server.URL + "/device.csv",
		SourceFilePath: deviceSource,
	}
	if err := taskStore.Create(ctx, deviceTask); err != nil {
		t.Fatalf("create device task: %v", err)
	}
	if err := manager.Enqueue(deviceTask.Id); err != nil {
		t.Fatalf("enqueue device task failed: %v", err)
	}
	if finished := waitImportTask(t, taskStore, deviceTask.Id); finished.Status != model.ImportTaskStatusSucceeded {
		t.Fatalf("device task = %+v", finished)
	}
	waitForCacheClear(t, clearer, func(keys []string, devices []*ieccaller.DeviceInfo) bool {
		return len(keys) == 0 && len(devices) == 2
	})
	keys, devices := clearer.snapshot()
	if len(keys) != 0 || len(devices) != 2 {
		t.Fatalf("device cache clear = keys %v devices %+v", keys, devices)
	}
	deviceSet := make(map[string]struct{}, len(devices))
	for _, info := range devices {
		deviceSet[info.GetStation()+"/"+info.GetDeviceId()] = struct{}{}
	}
	for _, want := range []string{"S1/D1", "S1/D2"} {
		if _, ok := deviceSet[want]; !ok {
			t.Fatalf("device cache clear missing %s: %+v", want, devices)
		}
	}

	pointTask := &model.IecImportTask{
		CreateUser:     "app_import",
		LedgerType:     model.ImportLedgerTypePoint,
		FileName:       "point.csv",
		FileUrl:        server.URL + "/point.csv",
		SourceFilePath: pointSource,
	}
	if err := taskStore.Create(ctx, pointTask); err != nil {
		t.Fatalf("create point task: %v", err)
	}
	if err := manager.Enqueue(pointTask.Id); err != nil {
		t.Fatalf("enqueue point task failed: %v", err)
	}
	if finished := waitImportTask(t, taskStore, pointTask.Id); finished.Status != model.ImportTaskStatusSucceeded {
		t.Fatalf("point task = %+v", finished)
	}
	wantPointID := util.PointID(util.LinkIDFromKey("link-1"), 1, 101)
	waitForCacheClear(t, clearer, func(keys []string, devices []*ieccaller.DeviceInfo) bool {
		for _, key := range keys {
			if key == wantPointID {
				return len(devices) == 2
			}
		}
		return false
	})
	keys, devices = clearer.snapshot()
	foundPoint := false
	for _, key := range keys {
		if key == wantPointID {
			foundPoint = true
			break
		}
	}
	if !foundPoint || len(devices) != 2 {
		t.Fatalf("point cache clear = keys %v devices %+v", keys, devices)
	}
}

type blockingCacheClearer struct {
	started chan struct{}
	release chan struct{}
	done    chan struct{}
	once    sync.Once
}

func (b *blockingCacheClearer) ClearPointMappingCache(_ context.Context, _ *ieccaller.ClearPointMappingCacheReq) error {
	b.once.Do(func() { close(b.started) })
	<-b.release
	close(b.done)
	return nil
}

func TestManagerClearsCacheAsyncWithoutBlockingTaskFinish(t *testing.T) {
	db := newImporterTestDB(t)
	ctx := context.Background()
	taskStore := model.NewIecImportTaskStore(db)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("场站,设备ID,设备名称,设备类型,机构编码\nS1,D1,设备1,一次设备,dept-1\n"))
	}))
	defer server.Close()
	clearer := &blockingCacheClearer{
		started: make(chan struct{}),
		release: make(chan struct{}),
		done:    make(chan struct{}),
	}
	root := t.TempDir()
	sourcePath := writeImportSourceFile(t, root, "device.csv", "场站,设备ID,设备名称,设备类型,机构编码\nS1,D1,设备1,一次设备,dept-1\n")
	manager, err := NewManager(config.ImportConfig{
		PathPrefix:      "iecscope/test/import",
		MaxFileBytes:    1 << 20,
		DownloadTimeout: 5 * time.Second,
		MaxRows:         1000,
	}, root, taskStore, db, clearer)
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	defer manager.Stop()

	task := &model.IecImportTask{
		CreateUser:     "app_import",
		LedgerType:     model.ImportLedgerTypeDevice,
		FileName:       "device.csv",
		FileUrl:        server.URL + "/device.csv",
		SourceFilePath: sourcePath,
	}
	if err := taskStore.Create(ctx, task); err != nil {
		t.Fatalf("create task: %v", err)
	}
	if err := manager.Enqueue(task.Id); err != nil {
		t.Fatalf("enqueue task failed: %v", err)
	}
	if finished := waitImportTask(t, taskStore, task.Id); finished.Status != model.ImportTaskStatusSucceeded {
		t.Fatalf("task should finish while cache clear is blocked: %+v", finished)
	}
	select {
	case <-clearer.started:
	case <-time.After(5 * time.Second):
		t.Fatal("async cache clear did not start")
	}
	select {
	case <-clearer.done:
		t.Fatal("cache clear should still be blocked before release")
	default:
	}
	close(clearer.release)
	select {
	case <-clearer.done:
	case <-time.After(5 * time.Second):
		t.Fatal("async cache clear did not finish after release")
	}
}

func TestManagerKeepsCommittedRowsWhenErrorFileSaveFails(t *testing.T) {
	db := newImporterTestDB(t)
	ctx := context.Background()
	taskStore := model.NewIecImportTaskStore(db)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("场站,设备ID,设备名称,设备类型,机构编码\nS1,D1,设备1,一次设备,dept-1\nS1,D 2,坏设备,一次设备,dept-1\n"))
	}))
	defer server.Close()
	root := t.TempDir()
	manager, err := NewManager(config.ImportConfig{
		PathPrefix:      "iecscope/test/import",
		MaxFileBytes:    1 << 20,
		DownloadTimeout: 5 * time.Second,
		MaxRows:         1000,
	}, root, taskStore, db, nil)
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	defer manager.Stop()

	task := &model.IecImportTask{
		CreateUser: "app_import",
		LedgerType: model.ImportLedgerTypeDevice,
		FileName:   "device.csv",
		FileUrl:    server.URL + "/device.csv",
	}
	if err := taskStore.Create(ctx, task); err != nil {
		t.Fatalf("create task: %v", err)
	}
	blockedErrorPath := filepath.Join(root, filepath.FromSlash("iecscope/test/import"), carbonx.NowDateCompact(), task.Id+"-error.xlsx")
	if err := os.MkdirAll(blockedErrorPath, 0o755); err != nil {
		t.Fatalf("mkdir blocking error path: %v", err)
	}
	manager.Enqueue(task.Id)
	finished := waitImportTask(t, taskStore, task.Id)
	if finished.Status != model.ImportTaskStatusFailed || !strings.Contains(finished.ErrorMessage.String, "保存问题明细文件失败") {
		t.Fatalf("finished task = %+v", finished)
	}
	if finished.Total != 2 || finished.Created != 1 || finished.Ignored != 1 {
		t.Fatalf("finished task stats = %+v, want committed batch stats retained", finished)
	}
	var count int64
	if err := db.Model(&model.IecDevice{}).Count(&count).Error; err != nil {
		t.Fatalf("count devices: %v", err)
	}
	if count != 1 {
		t.Fatalf("device count = %d, want 1 from committed batch", count)
	}
}

func readImportErrorFile(t *testing.T, root, relPath string) []ledgerSheetRow {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(relPath)))
	if err != nil {
		t.Fatalf("read error file %s: %v", relPath, err)
	}
	rows, err := parseLedgerSheet(data, relPath, 100)
	if err != nil {
		t.Fatalf("parse error file %s: %v", relPath, err)
	}
	return rows
}
