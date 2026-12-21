package exporter

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"
	"time"

	"zero-service/app/iecscope/internal/config"
	"zero-service/common/filex"
	"zero-service/model"
)

func TestConcurrentManagersExpireExportFileSafely(t *testing.T) {
	db := newExporterTestDB(t)
	root := t.TempDir()
	cfg := config.ExportConfig{
		RootPath:      root,
		PathPrefix:    "iecscope/temp/exports",
		SweepInterval: 20 * time.Millisecond,
		StaleAfter:    time.Hour,
		FileRetention: time.Hour,
	}
	store := model.NewIecExportTaskStore(db)
	managers := make([]*Manager, 0, 2)
	for i := 0; i < 2; i++ {
		manager, err := NewManager(cfg, store, model.NewIecDeviceStore(db), model.NewDevicePointMappingStore(db))
		if err != nil {
			t.Fatalf("NewManager %d: %v", i, err)
		}
		managers = append(managers, manager)
		t.Cleanup(manager.Stop)
	}
	relPath := "iecscope/temp/exports/20261221/old.csv"
	_, fullPath, err := filex.ResolveStoredPath(root, relPath)
	if err != nil {
		t.Fatalf("resolve path: %v", err)
	}
	if err := os.MkdirAll(filepath.Dir(fullPath), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(fullPath, []byte("old"), 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}
	task := &model.IecExportTask{
		LedgerType: model.ImportLedgerTypeDevice,
		Format:     model.ExportFormatCSV,
		FileName:   "old.csv",
		Status:     model.ExportTaskStatusSucceeded,
		Total:      1,
		Exported:   1,
		FilePath:   model.NullableString(relPath),
		ExpiresAt:  sql.NullTime{Time: time.Now().Add(-time.Minute), Valid: true},
	}
	if err := store.Create(context.Background(), task); err != nil {
		t.Fatalf("create task: %v", err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		current, findErr := store.FindOne(context.Background(), task.Id)
		if findErr == nil && current.Status == model.ExportTaskStatusExpired {
			if _, statErr := os.Stat(fullPath); !os.IsNotExist(statErr) {
				t.Fatalf("export file still exists or stat err: %v", statErr)
			}
			if current.FilePath.Valid || current.FilePath.String != "" || current.FileSize != 0 {
				t.Fatalf("expired task = %+v", current)
			}
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("concurrent export cleanup did not finish in time")
}
