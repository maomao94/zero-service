package exporter

import (
	"context"
	"testing"

	"zero-service/model"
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
