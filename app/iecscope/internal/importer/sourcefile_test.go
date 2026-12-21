package importer

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"zero-service/app/iecscope/internal/config"
	"zero-service/common/filex"
	"zero-service/common/gormx"
	"zero-service/model"
)

func TestManagerArchivesExternalImportSourceToSharedVolume(t *testing.T) {
	dsn := "file:" + t.TempDir() + "/sourcefile.db?_loc=auto&parseTime=true"
	db := gormx.MustOpenWithConf(gormx.Config{DataSource: dsn})
	db.MustAutoMigrate(&model.IecDevice{}, &model.IecDevicePointMapping{}, &model.IecBusinessType{}, &model.IecImportTask{})
	t.Cleanup(func() {
		if sqlDB, err := db.DB.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})

	csvContent := []byte("场站,设备ID,设备名称,机构编码\nEXT_STATION,EXT_D1,外部设备,dept-ext\n")
	external := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/bucket/ext-device.csv" || r.URL.Query().Get("signature") != "oss-secret" {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		_, _ = w.Write(csvContent)
	}))
	defer external.Close()
	gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))
	defer gateway.Close()

	sourceRoot := t.TempDir()
	errorRoot := t.TempDir()
	store := model.NewIecImportTaskStore(db)
	manager, err := NewManager(config.ImportConfig{
		DownloadBaseUrl:      gateway.URL,
		AllowedDownloadHosts: []string{strings.TrimPrefix(external.URL, "http://")},
		MaxFileBytes:         1 << 20,
		DownloadTimeout:      5 * time.Second,
		MaxRows:              1000,
		ErrorFileRootPath:    errorRoot,
		SourceFileRootPath:   sourceRoot,
		SourceFilePathPrefix: "iecscope/import-sources",
	}, store, model.NewIecDeviceStore(db), model.NewDevicePointMappingStore(db), nil)
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	defer manager.Stop()

	task := &model.IecImportTask{
		CreateUser: "user-1",
		UpdateUser: "user-1",
		AppID:      "app_123",
		LedgerType: model.ImportLedgerTypeDevice,
		FileName:   "外部设备台账.csv",
		FileUrl:    external.URL + "/bucket/ext-device.csv?signature=oss-secret",
	}
	if err := store.Create(context.Background(), task); err != nil {
		t.Fatalf("create task: %v", err)
	}
	if !manager.Enqueue(task.Id) {
		t.Fatal("enqueue task failed")
	}
	deadline := time.Now().Add(5 * time.Second)
	var finished *model.IecImportTask
	for time.Now().Before(deadline) {
		current, findErr := store.FindOne(context.Background(), task.Id)
		if findErr != nil {
			t.Fatalf("find task: %v", findErr)
		}
		if current.Status == model.ImportTaskStatusSucceeded || current.Status == model.ImportTaskStatusFailed {
			finished = current
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if finished == nil {
		t.Fatal("import task not finished in time")
	}
	if finished.Status != model.ImportTaskStatusSucceeded || finished.Created != 1 {
		t.Fatalf("finished task = %+v", finished)
	}
	if !finished.SourceFilePath.Valid || !strings.HasPrefix(finished.SourceFilePath.String, "iecscope/import-sources/") || !strings.HasSuffix(finished.SourceFilePath.String, ".csv") {
		t.Fatalf("sourceFilePath = %q", finished.SourceFilePath.String)
	}
	if finished.FileUrl != external.URL+"/bucket/ext-device.csv?signature=oss-secret" {
		t.Fatalf("source url should be retained for audit: %q", finished.FileUrl)
	}
	_, fullPath, resolveErr := filex.ResolveStoredPath(sourceRoot, finished.SourceFilePath.String)
	if resolveErr != nil {
		t.Fatalf("resolve source path: %v", resolveErr)
	}
	saved, readErr := os.ReadFile(fullPath)
	if readErr != nil {
		t.Fatalf("read archived source: %v", readErr)
	}
	if string(saved) != string(csvContent) {
		t.Fatalf("archived content = %q, want %q", string(saved), string(csvContent))
	}
}
