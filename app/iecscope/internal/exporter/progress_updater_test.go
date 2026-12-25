package exporter

import (
	"context"
	"sync"
	"testing"
	"time"

	"zero-service/model"

	"gorm.io/gorm"
)

func TestProgressUpdaterCloseFlushesAndIsIdempotent(t *testing.T) {
	db := newExporterTestDB(t)
	ctx := context.Background()
	store := model.NewIecExportTaskStore(db)
	task := &model.IecExportTask{
		Status:     model.ExportTaskStatusRunning,
		LedgerType: model.ImportLedgerTypeDevice,
		Format:     model.ExportFormatCSV,
		FileName:   "items.csv",
	}
	if err := store.Create(ctx, task); err != nil {
		t.Fatalf("create task: %v", err)
	}

	updater := newProgressUpdater(store, task.Id)
	updater.Report(model.ExportProgress{Total: 10, Exported: 4})
	updater.Close()
	updater.Close()
	updater.Report(model.ExportProgress{Total: 99, Exported: 99})

	updated, err := store.FindOne(ctx, task.Id)
	if err != nil {
		t.Fatalf("find task: %v", err)
	}
	if updated.Total != 10 || updated.Exported != 4 {
		t.Fatalf("progress = %+v, want flushed progress", updated)
	}
}

func TestProgressUpdaterConcurrentCloseWaitsForFlush(t *testing.T) {
	db := newExporterTestDB(t)
	ctx := context.Background()
	store := model.NewIecExportTaskStore(db)
	task := &model.IecExportTask{
		Status:     model.ExportTaskStatusRunning,
		LedgerType: model.ImportLedgerTypeDevice,
		Format:     model.ExportFormatCSV,
		FileName:   "items.csv",
	}
	if err := store.Create(ctx, task); err != nil {
		t.Fatalf("create task: %v", err)
	}

	updateStarted := make(chan struct{}, 1)
	releaseUpdate := make(chan struct{})
	var releaseOnce sync.Once
	unblock := func() { releaseOnce.Do(func() { close(releaseUpdate) }) }
	defer unblock()
	if err := db.Callback().Update().Before("gorm:update").Register("test:block_export_progress_update", func(*gorm.DB) {
		select {
		case updateStarted <- struct{}{}:
		default:
		}
		<-releaseUpdate
	}); err != nil {
		t.Fatalf("register update callback: %v", err)
	}

	updater := newProgressUpdater(store, task.Id)
	updater.Report(model.ExportProgress{Total: 10, Exported: 4})
	firstDone := make(chan struct{})
	go func() {
		updater.Close()
		close(firstDone)
	}()
	select {
	case <-updateStarted:
	case <-time.After(3 * time.Second):
		t.Fatal("progress update did not start")
	}

	secondDone := make(chan struct{})
	go func() {
		updater.Close()
		close(secondDone)
	}()
	select {
	case <-secondDone:
		t.Fatal("second Close returned before background flush completed")
	case <-time.After(50 * time.Millisecond):
	}
	unblock()
	for name, done := range map[string]chan struct{}{"first": firstDone, "second": secondDone} {
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			t.Fatalf("%s Close did not return after update released", name)
		}
	}

	updated, err := store.FindOne(ctx, task.Id)
	if err != nil {
		t.Fatalf("find task: %v", err)
	}
	if updated.Total != 10 || updated.Exported != 4 {
		t.Fatalf("progress = %+v, want flushed progress", updated)
	}
}
