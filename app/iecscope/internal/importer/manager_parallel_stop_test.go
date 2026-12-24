package importer

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"zero-service/app/iecscope/internal/config"
	"zero-service/model"
)

func TestManagerRunsImportTasksInParallel(t *testing.T) {
	db := newImporterTestDB(t)
	ctx := context.Background()
	taskStore := model.NewIecImportTaskStore(db)
	started := make(chan string, 2)
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started <- r.URL.Path
		<-release
		_, _ = w.Write([]byte("场站,设备ID,设备名称,设备类型,机构编码\nS1,D 1,坏设备,一次设备,dept-1\n"))
	}))
	defer server.Close()
	manager, err := NewManager(config.ImportConfig{
		PathPrefix:      "iecscope/test/import",
		MaxFileBytes:    1 << 20,
		DownloadTimeout: 5 * time.Second,
		MaxRows:         1000,
	}, t.TempDir(), taskStore, model.NewIecDeviceStore(db), model.NewDevicePointMappingStore(db), nil)
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	defer manager.Stop()

	tasks := make([]*model.IecImportTask, 0, 2)
	for _, path := range []string{"/a.csv", "/b.csv"} {
		task := &model.IecImportTask{
			CreateUser: "app_import",
			LedgerType: model.ImportLedgerTypeDevice,
			FileName:   strings.TrimPrefix(path, "/"),
			FileUrl:    server.URL + path,
		}
		if err := taskStore.Create(ctx, task); err != nil {
			t.Fatalf("create task %s: %v", path, err)
		}
		tasks = append(tasks, task)
	}
	for _, task := range tasks {
		if err := manager.Enqueue(task.Id); err != nil {
			t.Fatalf("enqueue task %s failed: %v", task.Id, err)
		}
	}
	seen := make(map[string]struct{}, 2)
	deadline := time.After(3 * time.Second)
	for len(seen) < 2 {
		select {
		case path := <-started:
			seen[path] = struct{}{}
		case <-deadline:
			t.Fatalf("both import tasks did not start in parallel, started=%v", seen)
		}
	}
	close(release)
	for _, task := range tasks {
		if finished := waitImportTask(t, taskStore, task.Id); finished.Status != model.ImportTaskStatusSucceeded {
			t.Fatalf("task %s = %+v", task.Id, finished)
		}
	}
}

func TestManagerStopImportTaskCancelsDownloadAndCleansTemp(t *testing.T) {
	db := newImporterTestDB(t)
	ctx := context.Background()
	taskStore := model.NewIecImportTaskStore(db)
	requestStarted := make(chan struct{}, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		flusher, _ := w.(http.Flusher)
		_, _ = w.Write([]byte("场站,设备ID,设备名称,设备类型,机构编码\n"))
		if flusher != nil {
			flusher.Flush()
		}
		requestStarted <- struct{}{}
		<-r.Context().Done()
	}))
	defer server.Close()
	root := t.TempDir()
	manager, err := NewManager(config.ImportConfig{
		PathPrefix:      "iecscope/test/import",
		MaxFileBytes:    1 << 20,
		DownloadTimeout: 10 * time.Second,
		MaxRows:         1000,
	}, root, taskStore, model.NewIecDeviceStore(db), model.NewDevicePointMappingStore(db), nil)
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	defer manager.Stop()

	task := &model.IecImportTask{
		CreateUser: "app_import",
		LedgerType: model.ImportLedgerTypeDevice,
		FileName:   "slow.csv",
		FileUrl:    server.URL + "/slow.csv",
	}
	if err := taskStore.Create(ctx, task); err != nil {
		t.Fatalf("create task: %v", err)
	}
	if err := manager.Enqueue(task.Id); err != nil {
		t.Fatalf("enqueue task failed: %v", err)
	}
	select {
	case <-requestStarted:
	case <-time.After(3 * time.Second):
		t.Fatal("import download did not start")
	}
	stopCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	handled, err := manager.StopTask(stopCtx, task.Id)
	if err != nil || !handled {
		t.Fatalf("StopTask = (%v,%v), want (true,nil)", handled, err)
	}
	finished, err := taskStore.FindOne(ctx, task.Id)
	if err != nil {
		t.Fatalf("find stopped task: %v", err)
	}
	if finished.Status != model.ImportTaskStatusStopped || finished.ErrorMessage.String != "用户手动停止任务" || !finished.FinishedAt.Valid {
		t.Fatalf("stopped task = %+v", finished)
	}
	if finished.SourceFilePath.Valid {
		t.Fatalf("stopped task source path = %+v, want empty", finished.SourceFilePath)
	}
	var files []string
	if err := filepath.WalkDir(root, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if !d.IsDir() {
			files = append(files, path)
		}
		return nil
	}); err != nil {
		t.Fatalf("walk root: %v", err)
	}
	if len(files) != 0 {
		t.Fatalf("stopped import left files behind: %v", files)
	}
}

func TestManagerShutdownMarksImportTaskInterrupted(t *testing.T) {
	db := newImporterTestDB(t)
	ctx := context.Background()
	taskStore := model.NewIecImportTaskStore(db)
	requestStarted := make(chan struct{}, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		flusher, _ := w.(http.Flusher)
		_, _ = w.Write([]byte("场站,设备ID,设备名称,设备类型,机构编码\n"))
		if flusher != nil {
			flusher.Flush()
		}
		requestStarted <- struct{}{}
		<-r.Context().Done()
	}))
	defer server.Close()
	manager, err := NewManager(config.ImportConfig{
		PathPrefix:      "iecscope/test/import",
		MaxFileBytes:    1 << 20,
		DownloadTimeout: 10 * time.Second,
		MaxRows:         1000,
	}, t.TempDir(), taskStore, model.NewIecDeviceStore(db), model.NewDevicePointMappingStore(db), nil)
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	task := &model.IecImportTask{
		CreateUser: "app_import",
		LedgerType: model.ImportLedgerTypeDevice,
		FileName:   "slow.csv",
		FileUrl:    server.URL + "/slow.csv",
	}
	if err := taskStore.Create(ctx, task); err != nil {
		t.Fatalf("create task: %v", err)
	}
	if err := manager.Enqueue(task.Id); err != nil {
		t.Fatalf("enqueue task failed: %v", err)
	}
	select {
	case <-requestStarted:
	case <-time.After(3 * time.Second):
		t.Fatal("import download did not start")
	}
	manager.Stop()
	finished, err := taskStore.FindOne(ctx, task.Id)
	if err != nil {
		t.Fatalf("find shut down task: %v", err)
	}
	if finished.Status != model.ImportTaskStatusStopped || finished.ErrorMessage.String != "服务停服，任务已中断" || !finished.FinishedAt.Valid {
		t.Fatalf("shutdown task = %+v", finished)
	}
}
