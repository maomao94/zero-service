package importer

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"
	"time"

	"zero-service/app/iecscope/internal/config"
	"zero-service/common/filex"
	"zero-service/common/gormx"
	"zero-service/model"
)

func TestManagerSweepCleansExpiredImportFiles(t *testing.T) {
	dsn := "file:" + t.TempDir() + "/cleanup.db?_loc=auto&parseTime=true"
	db := gormx.MustOpenWithConf(gormx.Config{DataSource: dsn})
	db.MustAutoMigrate(&model.IecDevice{}, &model.IecDevicePointMapping{}, &model.IecBusinessType{}, &model.IecImportTask{})
	t.Cleanup(func() {
		if sqlDB, err := db.DB.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	root := t.TempDir()
	store := model.NewIecImportTaskStore(db)
	manager, err := NewManager(config.ImportConfig{
		ErrorFileRootPath:    root,
		ErrorFilePathPrefix:  "iecscope/temp/import-errors",
		SourceFileRootPath:   root,
		SourceFilePathPrefix: "iecscope/import-sources",
		FileRetention:        time.Hour,
		SweepInterval:        20 * time.Millisecond,
		StaleAfter:           time.Hour,
	}, store, model.NewIecDeviceStore(db), model.NewDevicePointMappingStore(db), nil)
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	defer manager.Stop()
	ctx := context.Background()

	writeFile := func(relPath string) string {
		t.Helper()
		_, fullPath, resolveErr := filex.ResolveStoredPath(root, relPath)
		if resolveErr != nil {
			t.Fatalf("resolve path: %v", resolveErr)
		}
		if err := os.MkdirAll(filepath.Dir(fullPath), 0o755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		if err := os.WriteFile(fullPath, []byte("content"), 0o644); err != nil {
			t.Fatalf("write file: %v", err)
		}
		return fullPath
	}
	expiredError := "app_123/iecscope/temp/import-errors/20261221/old-error.xlsx"
	expiredSource := "iecscope/import-sources/20261221/old-source.csv"
	expiredErrorFull := writeFile(expiredError)
	expiredSourceFull := writeFile(expiredSource)
	expiredTask := &model.IecImportTask{
		LedgerType:     model.ImportLedgerTypePoint,
		FileName:       "old.csv",
		Status:         model.ImportTaskStatusSucceeded,
		ErrorFilePath:  model.NullableString(expiredError),
		SourceFilePath: model.NullableString(expiredSource),
		FinishedAt:     sql.NullTime{Time: time.Now().Add(-2 * time.Hour), Valid: true},
	}
	if err := store.Create(ctx, expiredTask); err != nil {
		t.Fatalf("create expired task: %v", err)
	}
	freshError := "app_123/iecscope/temp/import-errors/20261221/fresh-error.xlsx"
	freshErrorFull := writeFile(freshError)
	freshTask := &model.IecImportTask{
		LedgerType:    model.ImportLedgerTypePoint,
		FileName:      "fresh.csv",
		Status:        model.ImportTaskStatusSucceeded,
		ErrorFilePath: model.NullableString(freshError),
		FinishedAt:    sql.NullTime{Time: time.Now(), Valid: true},
	}
	if err := store.Create(ctx, freshTask); err != nil {
		t.Fatalf("create fresh task: %v", err)
	}

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		cleaned, findErr := store.FindOne(ctx, expiredTask.Id)
		if findErr != nil {
			t.Fatalf("find expired task: %v", findErr)
		}
		if !cleaned.ErrorFilePath.Valid && !cleaned.SourceFilePath.Valid {
			if _, statErr := os.Stat(expiredErrorFull); !os.IsNotExist(statErr) {
				t.Fatalf("expired error file still exists or stat err: %v", statErr)
			}
			if _, statErr := os.Stat(expiredSourceFull); !os.IsNotExist(statErr) {
				t.Fatalf("expired source file still exists or stat err: %v", statErr)
			}
			fresh, freshErr := store.FindOne(ctx, freshTask.Id)
			if freshErr != nil || !fresh.ErrorFilePath.Valid || fresh.ErrorFilePath.String != freshError {
				t.Fatalf("fresh task = %+v err=%v", fresh, freshErr)
			}
			if _, statErr := os.Stat(freshErrorFull); statErr != nil {
				t.Fatalf("fresh error file missing: %v", statErr)
			}
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("expired import files not cleaned in time")
}

func TestConcurrentManagersCleanupSharedImportSourceSafely(t *testing.T) {
	dsn := "file:" + t.TempDir() + "/cleanup-concurrent.db?_loc=auto&parseTime=true"
	db := gormx.MustOpenWithConf(gormx.Config{DataSource: dsn})
	db.MustAutoMigrate(&model.IecDevice{}, &model.IecDevicePointMapping{}, &model.IecBusinessType{}, &model.IecImportTask{})
	t.Cleanup(func() {
		if sqlDB, err := db.DB.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	root := t.TempDir()
	store := model.NewIecImportTaskStore(db)
	cfg := config.ImportConfig{
		ErrorFileRootPath:    root,
		ErrorFilePathPrefix:  "iecscope/temp/import-errors",
		SourceFileRootPath:   root,
		SourceFilePathPrefix: "iecscope/import-sources",
		FileRetention:        time.Hour,
		SweepInterval:        20 * time.Millisecond,
		StaleAfter:           time.Hour,
	}
	managers := make([]*Manager, 0, 2)
	for i := 0; i < 2; i++ {
		manager, err := NewManager(cfg, store, model.NewIecDeviceStore(db), model.NewDevicePointMappingStore(db), nil)
		if err != nil {
			t.Fatalf("NewManager %d: %v", i, err)
		}
		managers = append(managers, manager)
		t.Cleanup(manager.Stop)
	}
	ctx := context.Background()
	sharedSource := "iecscope/import-sources/20261221/shared-source.csv"
	_, sharedFull, err := filex.ResolveStoredPath(root, sharedSource)
	if err != nil {
		t.Fatalf("resolve shared source: %v", err)
	}
	if err := os.MkdirAll(filepath.Dir(sharedFull), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(sharedFull, []byte("shared"), 0o644); err != nil {
		t.Fatalf("write shared source: %v", err)
	}
	expiredTask := &model.IecImportTask{
		LedgerType:     model.ImportLedgerTypePoint,
		FileName:       "expired.csv",
		Status:         model.ImportTaskStatusSucceeded,
		SourceFilePath: model.NullableString(sharedSource),
		FinishedAt:     sql.NullTime{Time: time.Now().Add(-2 * time.Hour), Valid: true},
	}
	freshTask := &model.IecImportTask{
		LedgerType:     model.ImportLedgerTypePoint,
		FileName:       "fresh.csv",
		Status:         model.ImportTaskStatusSucceeded,
		SourceFilePath: model.NullableString(sharedSource),
		FinishedAt:     sql.NullTime{Time: time.Now(), Valid: true},
	}
	for _, task := range []*model.IecImportTask{expiredTask, freshTask} {
		if err := store.Create(ctx, task); err != nil {
			t.Fatalf("create task: %v", err)
		}
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		cleaned, findErr := store.FindOne(ctx, expiredTask.Id)
		if findErr == nil && !cleaned.SourceFilePath.Valid {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	cleaned, _ := store.FindOne(ctx, expiredTask.Id)
	if cleaned.SourceFilePath.Valid {
		t.Fatalf("expired task path not cleared: %+v", cleaned)
	}
	if _, statErr := os.Stat(sharedFull); statErr != nil {
		t.Fatalf("shared source should be kept while fresh task references it: %v", statErr)
	}
	// 让另一个引用也过期，两个实例并发扫描后文件应被删除且任务路径清空。
	if err := db.Model(&model.IecImportTask{}).Where("id = ?", freshTask.Id).
		UpdateColumn("finished_at", time.Now().Add(-2*time.Hour)).Error; err != nil {
		t.Fatalf("expire fresh task: %v", err)
	}
	deadline = time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		cleanedFresh, findErr := store.FindOne(ctx, freshTask.Id)
		if findErr == nil && !cleanedFresh.SourceFilePath.Valid {
			if _, statErr := os.Stat(sharedFull); os.IsNotExist(statErr) {
				return
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("shared source not cleaned after all references expired")
}
