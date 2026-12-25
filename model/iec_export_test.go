package model

import (
	"context"
	"fmt"
	"strings"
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

// StreamExport 应按业务排序规则分批读取：设备按场站、设备编号；点表按场站、链路、COA、IOA、业务类型。
func TestStreamExportUsesBusinessOrderCursorBatches(t *testing.T) {
	db := newImportTestDB(t)
	ctx := context.Background()
	deviceStore := NewIecDeviceStore(db)
	now := time.Now()
	devices := []IecDevice{
		{LegacyStringBaseModel: gormx.LegacyStringBaseModel{LegacyTimeMixin: gormx.LegacyTimeMixin{CreateTime: now, UpdateTime: now}}, Station: "S2", DeviceId: "D1", DeviceName: "设备1", DeviceType: "一次设备", DeptCode: "dept-1"},
		{LegacyStringBaseModel: gormx.LegacyStringBaseModel{LegacyTimeMixin: gormx.LegacyTimeMixin{CreateTime: now, UpdateTime: now}}, Station: "S1", DeviceId: "D9", DeviceName: "设备9", DeviceType: "一次设备", DeptCode: "dept-1"},
		{LegacyStringBaseModel: gormx.LegacyStringBaseModel{LegacyTimeMixin: gormx.LegacyTimeMixin{CreateTime: now, UpdateTime: now}}, Station: "S1", DeviceId: "D2", DeviceName: "设备2", DeviceType: "一次设备", DeptCode: "dept-1"},
		{LegacyStringBaseModel: gormx.LegacyStringBaseModel{LegacyTimeMixin: gormx.LegacyTimeMixin{CreateTime: now, UpdateTime: now}}, Station: "S2", DeviceId: "D0", DeviceName: "设备0", DeviceType: "一次设备", DeptCode: "dept-1"},
		{LegacyStringBaseModel: gormx.LegacyStringBaseModel{LegacyTimeMixin: gormx.LegacyTimeMixin{CreateTime: now, UpdateTime: now}}, Station: "S1", DeviceId: "D5", DeviceName: "已删除设备", DeviceType: "一次设备", DeptCode: "dept-1"},
	}
	if err := db.Create(&devices).Error; err != nil {
		t.Fatalf("seed devices: %v", err)
	}
	var deleted IecDevice
	if err := db.Where("station = ? AND device_id = ?", "S1", "D5").First(&deleted).Error; err != nil {
		t.Fatalf("find device to delete: %v", err)
	}
	if err := db.Delete(&deleted).Error; err != nil {
		t.Fatalf("soft delete device: %v", err)
	}

	var deviceKeys []string
	var deviceBatches []int
	if err := deviceStore.StreamExport(ctx, ExportFilter{}, 2, func(rows []IecDevice) error {
		deviceBatches = append(deviceBatches, len(rows))
		for _, row := range rows {
			deviceKeys = append(deviceKeys, row.Station+"/"+row.DeviceId)
		}
		return nil
	}); err != nil {
		t.Fatalf("StreamExport devices: %v", err)
	}
	wantDeviceKeys := []string{"S1/D2", "S1/D9", "S2/D0", "S2/D1"}
	if got, want := strings.Join(deviceKeys, ","), strings.Join(wantDeviceKeys, ","); got != want {
		t.Fatalf("device export order = %s, want %s", got, want)
	}
	if len(deviceBatches) != 2 || deviceBatches[0] != 2 || deviceBatches[1] != 2 {
		t.Fatalf("device batches = %v, want [2 2]", deviceBatches)
	}

	linkA := "link-a"
	linkB := "link-b"
	linkC := "link-c"
	seedImportLinks(t, db,
		IecLink{Station: "S1", LinkKey: linkA, LinkId: util.LinkIDFromKey(linkA), Host: "10.0.0.1", Port: 2404},
		IecLink{Station: "S1", LinkKey: linkB, LinkId: util.LinkIDFromKey(linkB), Host: "10.0.0.2", Port: 2404},
		IecLink{Station: "S2", LinkKey: linkC, LinkId: util.LinkIDFromKey(linkC), Host: "10.0.0.3", Port: 2404},
	)
	pointStore := NewDevicePointMappingStore(db)
	seedPoints := []IecDevicePointMapping{
		{LegacyStringBaseModel: gormx.LegacyStringBaseModel{LegacyTimeMixin: gormx.LegacyTimeMixin{CreateTime: now, UpdateTime: now}}, Station: "S2", LinkKey: linkC, LinkId: util.LinkIDFromKey(linkC), Coa: 1, Ioa: 1, DeviceId: "__unassigned__", BusinessType: "__unassigned__"},
		{LegacyStringBaseModel: gormx.LegacyStringBaseModel{LegacyTimeMixin: gormx.LegacyTimeMixin{CreateTime: now, UpdateTime: now}}, Station: "S1", LinkKey: linkB, LinkId: util.LinkIDFromKey(linkB), Coa: 1, Ioa: 1, DeviceId: "__unassigned__", BusinessType: "__unassigned__"},
		{LegacyStringBaseModel: gormx.LegacyStringBaseModel{LegacyTimeMixin: gormx.LegacyTimeMixin{CreateTime: now, UpdateTime: now}}, Station: "S1", LinkKey: linkA, LinkId: util.LinkIDFromKey(linkA), Coa: 2, Ioa: 1, DeviceId: "__unassigned__", BusinessType: "__unassigned__"},
		{LegacyStringBaseModel: gormx.LegacyStringBaseModel{LegacyTimeMixin: gormx.LegacyTimeMixin{CreateTime: now, UpdateTime: now}}, Station: "S1", LinkKey: linkA, LinkId: util.LinkIDFromKey(linkA), Coa: 1, Ioa: 10, DeviceId: "__unassigned__", BusinessType: "__unassigned__"},
		{LegacyStringBaseModel: gormx.LegacyStringBaseModel{LegacyTimeMixin: gormx.LegacyTimeMixin{CreateTime: now, UpdateTime: now}}, Station: "S1", LinkKey: linkA, LinkId: util.LinkIDFromKey(linkA), Coa: 1, Ioa: 2, DeviceId: "D2", BusinessType: "__unassigned__"},
	}
	if err := db.Create(&seedPoints).Error; err != nil {
		t.Fatalf("seed points: %v", err)
	}

	var pointKeys []string
	var pointDeviceNames []string
	var pointBatches []int
	if err := pointStore.StreamExport(ctx, ExportFilter{}, 2, func(rows []IecDevicePointMapping) error {
		pointBatches = append(pointBatches, len(rows))
		for _, row := range rows {
			pointKeys = append(pointKeys, fmt.Sprintf("%s/%s/%d/%d/%s", row.Station, row.LinkKey, row.Coa, row.Ioa, row.BusinessType))
			name := ""
			if row.Device != nil {
				name = row.Device.DeviceName
			}
			pointDeviceNames = append(pointDeviceNames, name)
		}
		return nil
	}); err != nil {
		t.Fatalf("StreamExport points: %v", err)
	}
	wantPointNames := []string{
		"设备2", "", "", "", "",
	}
	if got, want := strings.Join(pointDeviceNames, ","), strings.Join(wantPointNames, ","); got != want {
		t.Fatalf("point export device names = %q, want %q", got, want)
	}
	wantPointKeys := []string{
		"S1/link-a/1/2/__unassigned__",
		"S1/link-a/1/10/__unassigned__",
		"S1/link-a/2/1/__unassigned__",
		"S1/link-b/1/1/__unassigned__",
		"S2/link-c/1/1/__unassigned__",
	}
	if got, want := strings.Join(pointKeys, ","), strings.Join(wantPointKeys, ","); got != want {
		t.Fatalf("point export order = %s, want %s", got, want)
	}
	if len(pointBatches) != 3 || pointBatches[0] != 2 || pointBatches[1] != 2 || pointBatches[2] != 1 {
		t.Fatalf("point batches = %v, want [2 2 1]", pointBatches)
	}
}

// 导出查询中的关联子查询通过 GORM 模型构建，必须自动带上软删除过滤。
func TestExportQuerySubqueriesRespectSoftDelete(t *testing.T) {
	db := newImportTestDB(t)
	ctx := context.Background()
	deviceStore := NewIecDeviceStore(db)
	now := time.Now()
	if err := db.Create(&IecDevice{
		LegacyStringBaseModel: gormx.LegacyStringBaseModel{LegacyTimeMixin: gormx.LegacyTimeMixin{CreateTime: now, UpdateTime: now}},
		Station:               "S1",
		DeviceId:              "D1",
		DeviceName:            "变压器A",
		DeviceType:            "一次设备",
		DeptCode:              "dept-1",
	}).Error; err != nil {
		t.Fatalf("seed device: %v", err)
	}
	linkA, linkB := "link-a", "link-b"
	linkIDA, linkIDB := util.LinkIDFromKey(linkA), util.LinkIDFromKey(linkB)
	seedImportLinks(t, db,
		IecLink{Station: "S1", LinkKey: linkA, LinkId: linkIDA, Host: "10.0.0.1", Port: 2404},
		IecLink{Station: "S1", LinkKey: linkB, LinkId: linkIDB, Host: "10.0.0.2", Port: 2404},
	)
	mappingStore := NewDevicePointMappingStore(db)
	seedMappings := []IecDevicePointMapping{
		{LegacyStringBaseModel: gormx.LegacyStringBaseModel{LegacyTimeMixin: gormx.LegacyTimeMixin{CreateTime: now, UpdateTime: now}}, Station: "S1", LinkKey: linkA, LinkId: linkIDA, Coa: 1, Ioa: 1, DeviceId: "D1", BusinessType: "__unassigned__", PointName: NullableString("温度")},
		{LegacyStringBaseModel: gormx.LegacyStringBaseModel{LegacyTimeMixin: gormx.LegacyTimeMixin{CreateTime: now, UpdateTime: now}}, Station: "S1", LinkKey: linkB, LinkId: linkIDB, Coa: 2, Ioa: 2, DeviceId: "D1", BusinessType: "__unassigned__", PointName: NullableString("开关")},
	}
	if err := db.Create(&seedMappings).Error; err != nil {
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
