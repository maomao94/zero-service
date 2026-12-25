package model

import (
	"context"
	"database/sql"
	"testing"
	"time"
)

func TestStoppedImportTaskCleanupEligibility(t *testing.T) {
	db := newImportTestDB(t)
	ctx := context.Background()
	store := NewIecImportTaskStore(db)
	task := &IecImportTask{
		LedgerType:     ImportLedgerTypeDevice,
		FileName:       "stopped.csv",
		Status:         ImportTaskStatusStopped,
		SourceFilePath: NullableString("iecscope/tmp/imports/20261224/stopped-source.csv"),
		FinishedAt:     sql.NullTime{Time: time.Now().Add(-2 * time.Hour), Valid: true},
	}
	if err := store.Create(ctx, task); err != nil {
		t.Fatalf("create stopped task: %v", err)
	}
	// 停止任务不参与超时活跃任务扫描。
	if err := db.Model(&IecImportTask{}).Where("id = ?", task.Id).UpdateColumn("update_time", time.Now().Add(-48*time.Hour)).Error; err != nil {
		t.Fatalf("age stopped task: %v", err)
	}
	if rows, err := store.FailStaleActive(ctx, time.Now().Add(-24*time.Hour)); err != nil || rows != 0 {
		t.Fatalf("FailStaleActive = (%d,%v), want (0,nil)", rows, err)
	}
	stopped, err := store.FindOne(ctx, task.Id)
	if err != nil || stopped.Status != ImportTaskStatusStopped {
		t.Fatalf("stopped task = %+v, err=%v", stopped, err)
	}
	// 停止任务与成功/失败任务一致，超过文件保留期后由清理扫描回收归档源文件。
	expired, err := store.ListFileRetentionExpired(ctx, time.Now().Add(-time.Hour), 10)
	if err != nil || len(expired) != 1 || expired[0].Id != task.Id {
		t.Fatalf("ListFileRetentionExpired = (%+v,%v), want stopped task", expired, err)
	}
}

func TestStoppedExportTaskFinishClearsFileInfoAndSkipsExpireScan(t *testing.T) {
	db := newExportModelTestDB(t)
	ctx := context.Background()
	store := NewIecExportTaskStore(db)
	task := &IecExportTask{
		LedgerType: ImportLedgerTypeDevice,
		Format:     ExportFormatCSV,
		FileName:   "stopped.csv",
	}
	if err := store.Create(ctx, task); err != nil {
		t.Fatalf("create task: %v", err)
	}
	if claimed, err := store.Claim(ctx, task.Id); err != nil || !claimed {
		t.Fatalf("Claim = (%v,%v)", claimed, err)
	}
	if err := store.Finish(ctx, task.Id, ExportTaskResult{
		Status:       ExportTaskStatusStopped,
		ErrorMessage: "任务已停止",
		Total:        10,
		Exported:     3,
		FileSize:     123,
		FilePath:     "iecscope/tmp/exports/20261224/stopped.csv",
		ExpiresAt:    time.Now().Add(-time.Hour),
	}); err != nil {
		t.Fatalf("Finish stopped: %v", err)
	}
	finished, err := store.FindOne(ctx, task.Id)
	if err != nil {
		t.Fatalf("FindOne: %v", err)
	}
	if finished.Status != ExportTaskStatusStopped || finished.FilePath.Valid || finished.FileSize != 0 || finished.ExpiresAt.Valid {
		t.Fatalf("stopped export task = %+v", finished)
	}
	if expired, err := store.ListExpired(ctx, time.Now(), 10); err != nil || len(expired) != 0 {
		t.Fatalf("ListExpired = (%+v,%v), want empty", expired, err)
	}
}
