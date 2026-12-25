package exporter

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"zero-service/app/iecscope/internal/config"
	"zero-service/model"
)

func TestManagerStopExportTaskCleansTempFile(t *testing.T) {
	db := newExporterTestDB(t)
	now := time.Now()
	devices := make([]model.IecDevice, 0, 5000)
	for i := 0; i < 5000; i++ {
		device := model.IecDevice{
			Station:    "S1",
			DeviceId:   fmt.Sprintf("D%05d", i),
			DeviceName: fmt.Sprintf("设备%d", i),
			DeviceType: "一次设备",
			DeptCode:   "dept-1",
		}
		device.CreateTime, device.UpdateTime = now, now
		devices = append(devices, device)
	}
	if err := db.CreateInBatches(&devices, 500).Error; err != nil {
		t.Fatalf("create devices: %v", err)
	}
	root := t.TempDir()
	manager, store := newTestManagerWithRoot(t, db, config.ExportConfig{
		BatchSize: 1,
		MaxRows:   100000,
	}, root)
	ctx := context.Background()
	task := &model.IecExportTask{
		CreateUser: "user_123",
		UpdateUser: "user_123",
		LedgerType: model.ImportLedgerTypeDevice,
		Format:     model.ExportFormatCSV,
		FileName:   "slow.csv",
		Status:     model.ExportTaskStatusPending,
	}
	if err := store.Create(ctx, task); err != nil {
		t.Fatalf("create task: %v", err)
	}
	if err := manager.Enqueue(task.Id); err != nil {
		t.Fatalf("enqueue task failed: %v", err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		current, err := store.FindOne(ctx, task.Id)
		if err != nil {
			t.Fatalf("find task: %v", err)
		}
		if current.Status == model.ExportTaskStatusRunning && current.Exported > 0 {
			break
		}
		if current.Status == model.ExportTaskStatusSucceeded || current.Status == model.ExportTaskStatusFailed {
			t.Fatalf("export finished before stop: %+v", current)
		}
		if time.Now().After(deadline) {
			t.Fatalf("export did not start in time: %+v", current)
		}
		time.Sleep(5 * time.Millisecond)
	}
	stopCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	handled, err := manager.StopTask(stopCtx, task.Id)
	if err != nil || !handled {
		t.Fatalf("StopTask = (%v,%v), want (true,nil)", handled, err)
	}
	finished, err := store.FindOne(ctx, task.Id)
	if err != nil {
		t.Fatalf("find stopped task: %v", err)
	}
	if finished.Status != model.ExportTaskStatusStopped || finished.ErrorMessage.String != "用户手动停止任务" || !finished.FinishedAt.Valid {
		t.Fatalf("stopped export task = %+v", finished)
	}
	if finished.FilePath.Valid || finished.FileSize != 0 || finished.ExpiresAt.Valid {
		t.Fatalf("stopped export task kept file info: %+v", finished)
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
		t.Fatalf("stopped export left files behind: %v", files)
	}
}

func TestManagerShutdownMarksExportTaskInterrupted(t *testing.T) {
	db := newExporterTestDB(t)
	now := time.Now()
	devices := make([]model.IecDevice, 0, 1000)
	for i := 0; i < 1000; i++ {
		device := model.IecDevice{
			Station:    "S1",
			DeviceId:   fmt.Sprintf("D%05d", i),
			DeviceName: fmt.Sprintf("设备%d", i),
			DeviceType: "一次设备",
			DeptCode:   "dept-1",
		}
		device.CreateTime, device.UpdateTime = now, now
		devices = append(devices, device)
	}
	if err := db.CreateInBatches(&devices, 500).Error; err != nil {
		t.Fatalf("create devices: %v", err)
	}
	root := t.TempDir()
	manager, store := newTestManagerWithRoot(t, db, config.ExportConfig{
		BatchSize: 1,
		MaxRows:   100000,
	}, root)
	ctx := context.Background()
	task := &model.IecExportTask{
		CreateUser: "user_123",
		UpdateUser: "user_123",
		LedgerType: model.ImportLedgerTypeDevice,
		Format:     model.ExportFormatCSV,
		FileName:   "slow.csv",
		Status:     model.ExportTaskStatusPending,
	}
	if err := store.Create(ctx, task); err != nil {
		t.Fatalf("create task: %v", err)
	}
	if err := manager.Enqueue(task.Id); err != nil {
		t.Fatalf("enqueue task failed: %v", err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		current, err := store.FindOne(ctx, task.Id)
		if err != nil {
			t.Fatalf("find task: %v", err)
		}
		if current.Status == model.ExportTaskStatusRunning && current.Exported > 0 {
			break
		}
		if current.Status == model.ExportTaskStatusSucceeded || current.Status == model.ExportTaskStatusFailed {
			t.Fatalf("export finished before shutdown: %+v", current)
		}
		if time.Now().After(deadline) {
			t.Fatalf("export did not start in time: %+v", current)
		}
		time.Sleep(5 * time.Millisecond)
	}
	manager.Stop()
	finished, err := store.FindOne(ctx, task.Id)
	if err != nil {
		t.Fatalf("find shut down export task: %v", err)
	}
	if finished.Status != model.ExportTaskStatusStopped || finished.ErrorMessage.String != "服务停服，任务已中断" || !finished.FinishedAt.Valid {
		t.Fatalf("shutdown export task = %+v", finished)
	}
}
