package model

import (
	"context"
	"testing"
	"time"

	"zero-service/common/gormx"
	"zero-service/common/iec104/util"
	"zero-service/common/importx"
)

func newImportTestDB(t *testing.T) *gormx.DB {
	t.Helper()
	dsn := "file:" + t.TempDir() + "/import.db?_loc=auto&parseTime=true"
	db := gormx.MustOpenWithConf(gormx.Config{DataSource: dsn})
	db.MustAutoMigrate(&IecDevice{}, &IecDevicePointMapping{}, &IecImportTask{}, &IecLink{})
	t.Cleanup(func() {
		if sqlDB, err := db.DB.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	return db
}

func seedImportLinks(t *testing.T, db *gormx.DB, links ...IecLink) {
	t.Helper()
	for i := range links {
		if err := db.WithContext(context.Background()).Create(&links[i]).Error; err != nil {
			t.Fatalf("seed link %s: %v", links[i].LinkKey, err)
		}
	}
}

func utilPointID(t *testing.T, linkID string, coa, ioa int) string {
	t.Helper()
	id := util.PointID(linkID, uint32(coa), int64(ioa))
	if id == "" {
		t.Fatalf("derive point id failed linkID=%s coa=%d ioa=%d", linkID, coa, ioa)
	}
	return id
}

func TestIecImportTaskStoreLifecycle(t *testing.T) {
	db := newImportTestDB(t)
	ctx := context.Background()
	store := NewIecImportTaskStore(db)
	pending := &IecImportTask{
		CreateUser:     "app_1",
		UpdateUser:     "app_1",
		LedgerType:     ImportLedgerTypePoint,
		FileName:       "点表台账.csv",
		FileUrl:        "http://example.com/ledger.csv",
		SourceFilePath: NullableString("app_1/ledger/20261221/ledger.csv"),
	}
	if err := store.Create(ctx, pending); err != nil {
		t.Fatalf("create pending task: %v", err)
	}
	claimed, err := store.Claim(ctx, pending.Id)
	if err != nil || !claimed {
		t.Fatalf("Claim = (%v,%v)", claimed, err)
	}
	claimedAgain, err := store.Claim(ctx, pending.Id)
	if err != nil || claimedAgain {
		t.Fatalf("second Claim = (%v,%v)", claimedAgain, err)
	}
	if err := store.UpdateProgress(ctx, pending.Id, importx.Progress{Total: 7, Created: 3, Updated: 1, Skipped: 1, Ignored: 2}); err != nil {
		t.Fatalf("UpdateProgress: %v", err)
	}
	running, err := store.FindOne(ctx, pending.Id)
	if err != nil {
		t.Fatalf("find running: %v", err)
	}
	if running.Total != 7 || running.Created != 3 || running.Updated != 1 || running.Skipped != 1 || running.Ignored != 2 {
		t.Fatalf("running progress = %+v", running)
	}
	if err := store.Finish(ctx, pending.Id, ImportTaskResult{
		Status:        ImportTaskStatusSucceeded,
		UpdateUser:    "app_1",
		Total:         3,
		Created:       2,
		Updated:       1,
		Ignored:       1,
		ErrorFilePath: "iecscope/tmp/imports/20261221/task-error.xlsx",
	}); err != nil {
		t.Fatalf("Finish: %v", err)
	}
	// 已结束任务不再接受进度刷新，避免异步进度覆盖终态统计。
	if err := store.UpdateProgress(ctx, pending.Id, importx.Progress{Total: 99}); err != nil {
		t.Fatalf("UpdateProgress after finish: %v", err)
	}
	finished, err := store.FindOne(ctx, pending.Id)
	if err != nil {
		t.Fatalf("find finished: %v", err)
	}
	if finished.Status != ImportTaskStatusSucceeded || finished.FileUrl != "http://example.com/ledger.csv" ||
		finished.SourceFilePath.String != "app_1/ledger/20261221/ledger.csv" || !finished.SourceFilePath.Valid || finished.Total != 3 || finished.Ignored != 1 ||
		finished.ErrorFilePath.String != "iecscope/tmp/imports/20261221/task-error.xlsx" || !finished.ErrorFilePath.Valid || !finished.FinishedAt.Valid {
		t.Fatalf("finished task = %+v", finished)
	}
	tasks, total, err := store.List(ctx, ImportTaskFilter{LedgerType: ImportLedgerTypePoint}, 1, 10)
	if err != nil || total != 1 || len(tasks) != 1 || tasks[0].Id != pending.Id {
		t.Fatalf("List = (%d,%d,%v)", len(tasks), total, err)
	}

	stale := &IecImportTask{LedgerType: ImportLedgerTypeDevice, FileUrl: "http://example.com/d.csv", Status: ImportTaskStatusRunning}
	if err := store.Create(ctx, stale); err != nil {
		t.Fatalf("create stale task: %v", err)
	}
	if err := db.Model(&IecImportTask{}).Where("id = ?", stale.Id).UpdateColumn("update_time", time.Now().Add(-2*time.Hour)).Error; err != nil {
		t.Fatalf("make task stale: %v", err)
	}
	fresh := &IecImportTask{LedgerType: ImportLedgerTypeDevice, FileUrl: "http://example.com/fresh.csv", Status: ImportTaskStatusRunning}
	if err := store.Create(ctx, fresh); err != nil {
		t.Fatalf("create fresh task: %v", err)
	}
	if rows, err := store.FailStaleActive(ctx, time.Now().Add(-time.Hour)); err != nil || rows != 1 {
		t.Fatalf("FailStaleActive = (%d,%v), want (1,nil)", rows, err)
	}
	staleTask, err := store.FindOne(ctx, stale.Id)
	if err != nil || staleTask.Status != ImportTaskStatusFailed || staleTask.FileUrl != "http://example.com/d.csv" {
		t.Fatalf("stale task = %+v, err=%v", staleTask, err)
	}
	freshTask, err := store.FindOne(ctx, fresh.Id)
	if err != nil || freshTask.Status != ImportTaskStatusRunning {
		t.Fatalf("fresh task = %+v, err=%v", freshTask, err)
	}

	failed := &IecImportTask{
		LedgerType: ImportLedgerTypeDevice,
		FileName:   "失败任务.csv",
		FileUrl:    "http://example.com/failed.csv?ticket=audit-ticket",
		Status:     ImportTaskStatusRunning,
	}
	if err := store.Create(ctx, failed); err != nil {
		t.Fatalf("create failed task: %v", err)
	}
	if err := store.Finish(ctx, failed.Id, ImportTaskResult{
		Status:       ImportTaskStatusFailed,
		ErrorMessage: "导入失败",
	}); err != nil {
		t.Fatalf("Finish failed task: %v", err)
	}
	failedTask, err := store.FindOne(ctx, failed.Id)
	if err != nil || failedTask.Status != ImportTaskStatusFailed || failedTask.FileUrl != failed.FileUrl {
		t.Fatalf("failed task = %+v, err=%v", failedTask, err)
	}
}
