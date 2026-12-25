package importer

import (
	"context"
	"testing"

	"zero-service/common/importx"
	"zero-service/model"
)

func TestProgressUpdaterCloseFlushesAndIsIdempotent(t *testing.T) {
	db := newImporterTestDB(t)
	ctx := context.Background()
	store := model.NewIecImportTaskStore(db)
	task := &model.IecImportTask{
		Status:     model.ImportTaskStatusRunning,
		LedgerType: model.ImportLedgerTypeDevice,
		FileName:   "items.csv",
	}
	if err := store.Create(ctx, task); err != nil {
		t.Fatalf("create task: %v", err)
	}

	updater := newProgressUpdater(store, task.Id)
	updater.Report(importx.Progress{Total: 10, Created: 7, Updated: 3})
	updater.Close()
	updater.Close()
	updater.Report(importx.Progress{Total: 99, Created: 99})

	updated, err := store.FindOne(ctx, task.Id)
	if err != nil {
		t.Fatalf("find task: %v", err)
	}
	if updated.Total != 10 || updated.Created != 7 || updated.Updated != 3 || updated.Skipped != 0 || updated.Ignored != 0 {
		t.Fatalf("progress = %+v, want flushed progress", updated)
	}
}
