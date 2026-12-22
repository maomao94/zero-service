package model

import (
	"context"
	"testing"
	"time"

	"zero-service/common/gormx"
	"zero-service/common/iec104/util"
)

func newExportModelTestDB(t *testing.T) *gormx.DB {
	t.Helper()
	dsn := "file:" + t.TempDir() + "/export.db?_loc=auto&parseTime=true"
	db := gormx.MustOpenWithConf(gormx.Config{DataSource: dsn})
	db.MustAutoMigrate(&IecExportTask{})
	t.Cleanup(func() {
		if sqlDB, err := db.DB.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	return db
}

// StreamExport 应基于主键 id 游标分批读取并按 batchSize 回调。
func TestStreamExportUsesIDCursorBatches(t *testing.T) {
	db := newImportTestDB(t)
	ctx := context.Background()
	deviceStore := NewIecDeviceStore(db)

	devices := []DeviceImportRow{
		{Station: "S1", DeviceID: "D1", DeviceName: "设备1", DeptCode: "dept-1"},
		{Station: "S1", DeviceID: "D2", DeviceName: "设备2", DeptCode: "dept-1"},
		{Station: "S1", DeviceID: "D3", DeviceName: "设备3", DeptCode: "dept-1"},
		{Station: "S1", DeviceID: "D4", DeviceName: "设备4", DeptCode: "dept-1"},
		{Station: "S1", DeviceID: "D5", DeviceName: "设备5", DeptCode: "dept-1"},
	}
	if _, _, err := deviceStore.ImportDevices(ctx, devices, "seed", nil); err != nil {
		t.Fatalf("seed devices: %v", err)
	}
	var deleted IecDevice
	if err := db.Where("station = ? AND device_id = ?", "S1", "D5").First(&deleted).Error; err != nil {
		t.Fatalf("find device to delete: %v", err)
	}
	if err := db.Delete(&deleted).Error; err != nil {
		t.Fatalf("soft delete device: %v", err)
	}

	var deviceRows int
	var deviceBatches []int
	if err := deviceStore.StreamExport(ctx, ExportFilter{}, 2, func(rows []IecDevice) error {
		deviceRows += len(rows)
		deviceBatches = append(deviceBatches, len(rows))
		return nil
	}); err != nil {
		t.Fatalf("StreamExport devices: %v", err)
	}
	if deviceRows != 4 || len(deviceBatches) != 2 || deviceBatches[0] != 2 || deviceBatches[1] != 2 {
		t.Fatalf("device rows=%d batches=%v, want 4 rows in 2+2 batches", deviceRows, deviceBatches)
	}
	seedImportLinks(t, db, IecLink{Station: "S1", LinkKey: "link-1", LinkId: "h1", Host: "10.0.0.1", Port: 2404})
	pointStore := NewDevicePointMappingStore(db)
	seedPoints := make([]PointImportRow, 0, 3)
	for i := 1; i <= 3; i++ {
		seedPoints = append(seedPoints, PointImportRow{
			Station: "S1", LinkKey: "link-1", LinkID: "h1", Coa: 1, Ioa: i, DeviceID: "__unassigned__", BusinessType: "__unassigned__",
		})
	}
	if _, _, err := pointStore.ImportPointMappings(ctx, seedPoints, "seed", nil); err != nil {
		t.Fatalf("seed points: %v", err)
	}
	var pointRows int
	var pointBatches []int
	if err := pointStore.StreamExport(ctx, ExportFilter{}, 2, func(rows []IecDevicePointMapping) error {
		pointRows += len(rows)
		pointBatches = append(pointBatches, len(rows))
		return nil
	}); err != nil {
		t.Fatalf("StreamExport points: %v", err)
	}
	if pointRows != 3 || len(pointBatches) != 2 || pointBatches[0] != 2 || pointBatches[1] != 1 {
		t.Fatalf("point rows=%d batches=%v, want 3 rows in 2+1 batches", pointRows, pointBatches)
	}
}

// 导出查询中的关联子查询通过 GORM 模型构建，必须自动带上软删除过滤。
func TestExportQuerySubqueriesRespectSoftDelete(t *testing.T) {
	db := newImportTestDB(t)
	ctx := context.Background()
	deviceStore := NewIecDeviceStore(db)
	if _, _, err := deviceStore.ImportDevices(ctx, []DeviceImportRow{
		{Station: "S1", DeviceID: "D1", DeviceName: "变压器A", DeptCode: "dept-1"},
	}, "seed", nil); err != nil {
		t.Fatalf("seed device: %v", err)
	}
	linkA, linkB := "link-a", "link-b"
	linkIDA, linkIDB := util.LinkIDFromKey(linkA), util.LinkIDFromKey(linkB)
	seedImportLinks(t, db,
		IecLink{Station: "S1", LinkKey: linkA, LinkId: linkIDA, Host: "10.0.0.1", Port: 2404},
		IecLink{Station: "S1", LinkKey: linkB, LinkId: linkIDB, Host: "10.0.0.2", Port: 2404},
	)
	mappingStore := NewDevicePointMappingStore(db)
	if _, _, err := mappingStore.ImportPointMappings(ctx, []PointImportRow{
		{Station: "S1", LinkKey: linkA, LinkID: linkIDA, Coa: 1, Ioa: 1, DeviceID: "D1", BusinessType: "__unassigned__", PointName: "温度"},
		{Station: "S1", LinkKey: linkB, LinkID: linkIDB, Coa: 2, Ioa: 2, DeviceID: "D1", BusinessType: "__unassigned__", PointName: "开关"},
	}, "seed", nil); err != nil {
		t.Fatalf("seed mappings: %v", err)
	}

	// 按链路筛选设备：关联子查询应排除已软删除的点位映射。
	deletedMapping, err := mappingStore.FindOneByPointID(ctx, utilPointID(t, linkIDB, 2, 2))
	if err != nil {
		t.Fatalf("find mapping: %v", err)
	}
	if err := db.Delete(deletedMapping).Error; err != nil {
		t.Fatalf("delete mapping: %v", err)
	}
	if count, err := deviceStore.CountExport(ctx, ExportFilter{LinkIDs: []string{linkIDA}}); err != nil || count != 1 {
		t.Fatalf("active mapping device count = %d, %v, want 1", count, err)
	}
	if count, err := deviceStore.CountExport(ctx, ExportFilter{LinkIDs: []string{linkIDB}}); err != nil || count != 0 {
		t.Fatalf("deleted mapping device count = %d, %v, want 0", count, err)
	}

	// 点位按设备名称关键字筛选：设备子查询应排除已软删除设备。
	if count, err := mappingStore.CountExport(ctx, ExportFilter{Keyword: "变压器"}); err != nil || count != 1 {
		t.Fatalf("active device mapping count = %d, %v, want 1", count, err)
	}
	var device IecDevice
	if err := db.Where("station = ? AND device_id = ?", "S1", "D1").First(&device).Error; err != nil {
		t.Fatalf("find device: %v", err)
	}
	if err := db.Delete(&device).Error; err != nil {
		t.Fatalf("delete device: %v", err)
	}
	if count, err := mappingStore.CountExport(ctx, ExportFilter{Keyword: "变压器"}); err != nil || count != 0 {
		t.Fatalf("deleted device mapping count = %d, %v, want 0", count, err)
	}
}

func TestIecExportTaskStoreLifecycleAndFilters(t *testing.T) {
	db := newExportModelTestDB(t)
	store := NewIecExportTaskStore(db)
	ctx := context.Background()

	task := &IecExportTask{
		CreateUser: "u1",
		UpdateUser: "u1",
		LedgerType: ImportLedgerTypeDevice,
		Format:     ExportFormatCSV,
		FileName:   "d.csv",
	}
	if err := store.Create(ctx, task); err != nil {
		t.Fatalf("Create: %v", err)
	}
	if task.Id == "" || task.Status != ExportTaskStatusPending {
		t.Fatalf("created task = %+v", task)
	}
	claimed, err := store.Claim(ctx, task.Id)
	if err != nil || !claimed {
		t.Fatalf("Claim = %v, %v", claimed, err)
	}
	if claimedAgain, err := store.Claim(ctx, task.Id); err != nil || claimedAgain {
		t.Fatalf("second Claim = %v, %v", claimedAgain, err)
	}
	if err := store.UpdateProgress(ctx, task.Id, ExportProgress{Total: 2, Exported: 1}); err != nil {
		t.Fatalf("UpdateProgress: %v", err)
	}
	expiresAt := time.Now().Add(time.Hour)
	if err := store.Finish(ctx, task.Id, ExportTaskResult{
		Status:     ExportTaskStatusSucceeded,
		Total:      2,
		Exported:   2,
		FileSize:   100,
		FilePath:   "iecscope/tmp/exports/20261221/d.csv",
		ExpiresAt:  expiresAt,
		UpdateUser: "u2",
	}); err != nil {
		t.Fatalf("Finish: %v", err)
	}
	finished, err := store.FindOne(ctx, task.Id)
	if err != nil {
		t.Fatalf("FindOne: %v", err)
	}
	if finished.Status != ExportTaskStatusSucceeded || finished.Exported != 2 || finished.FileSize != 100 ||
		finished.UpdateUser != "u2" || !finished.ExpiresAt.Valid {
		t.Fatalf("finished = %+v", finished)
	}

	other := &IecExportTask{
		LedgerType: ImportLedgerTypePoint,
		Format:     ExportFormatXLSX,
		FileName:   "p.xlsx",
		Status:     ExportTaskStatusFailed,
	}
	if err := store.Create(ctx, other); err != nil {
		t.Fatalf("Create other: %v", err)
	}
	pointFailed, total, err := store.List(ctx, ExportTaskFilter{LedgerType: ImportLedgerTypePoint, Status: ExportTaskStatusFailed}, 1, 20)
	if err != nil || total != 1 || len(pointFailed) != 1 || pointFailed[0].Id != other.Id {
		t.Fatalf("List filter = %+v total=%d err=%v", pointFailed, total, err)
	}

	// 超过保留期任务可被查出、标记过期并清空文件路径。
	if err := db.Model(&IecExportTask{}).Where("id = ?", task.Id).
		UpdateColumn("expires_at", time.Now().Add(-time.Minute)).Error; err != nil {
		t.Fatalf("make expired: %v", err)
	}
	expired, err := store.ListExpired(ctx, time.Now(), 10)
	if err != nil || len(expired) != 1 || expired[0].Id != task.Id {
		t.Fatalf("ListExpired = %+v err=%v", expired, err)
	}
	if err := store.MarkExpired(ctx, task.Id); err != nil {
		t.Fatalf("MarkExpired: %v", err)
	}
	marked, err := store.FindOne(ctx, task.Id)
	if err != nil {
		t.Fatalf("FindOne marked: %v", err)
	}
	if marked.Status != ExportTaskStatusExpired || marked.FilePath.Valid || marked.FilePath.String != "" || marked.FileSize != 0 {
		t.Fatalf("marked = %+v", marked)
	}

	// 运行中且超时未更新任务扫描置失败。
	stale := &IecExportTask{
		LedgerType: ImportLedgerTypeDevice,
		Format:     ExportFormatCSV,
		FileName:   "stale.csv",
		Status:     ExportTaskStatusRunning,
	}
	if err := store.Create(ctx, stale); err != nil {
		t.Fatalf("Create stale: %v", err)
	}
	if err := db.Model(&IecExportTask{}).Where("id = ?", stale.Id).
		UpdateColumn("update_time", time.Now().Add(-2*time.Hour)).Error; err != nil {
		t.Fatalf("make stale: %v", err)
	}
	affected, err := store.FailStaleActive(ctx, time.Now().Add(-time.Hour))
	if err != nil || affected != 1 {
		t.Fatalf("FailStaleActive = %d, %v", affected, err)
	}
	recovered, _ := store.FindOne(ctx, stale.Id)
	if recovered.Status != ExportTaskStatusFailed || recovered.ErrorMessage.String == "" {
		t.Fatalf("stale recovered = %+v", recovered)
	}

	// 失败任务 Finish 不保留文件路径与过期时间。
	if err := store.Finish(ctx, other.Id, ExportTaskResult{
		Status:       ExportTaskStatusFailed,
		ErrorMessage: "failed",
		FilePath:     "iecscope/tmp/exports/x.xlsx",
		ExpiresAt:    time.Now().Add(time.Hour),
	}); err != nil {
		t.Fatalf("Finish failed: %v", err)
	}
	failed, _ := store.FindOne(ctx, other.Id)
	if failed.FilePath.Valid || failed.FilePath.String != "" || failed.FileSize != 0 || failed.ExpiresAt.Valid {
		t.Fatalf("failed task = %+v", failed)
	}
}
