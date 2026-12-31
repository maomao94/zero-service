package exporter

import (
	"bytes"
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"zero-service/app/iecscope/internal/config"
	"zero-service/app/iecscope/internal/importer"
	"zero-service/common/filex"
	"zero-service/common/gormx"
	"zero-service/common/iec104/util"
	"zero-service/common/tool"
	"zero-service/model"
)

func TestBuildExportFileNameIncludesStation(t *testing.T) {
	now := time.Date(2026, 12, 21, 13, 15, 0, 0, time.FixedZone("CST", 8*3600))
	got := BuildExportFileName(model.ImportLedgerTypePoint, model.ExportFormatXLSX, "S1", "task-abcd1234", now)
	if !strings.HasPrefix(got, "点表台账-S1-") || !strings.HasSuffix(got, "-abcd1234.xlsx") {
		t.Fatalf("filename = %q", got)
	}
	withoutStation := BuildExportFileName(model.ImportLedgerTypeDevice, model.ExportFormatCSV, "", "task-abcd1234", now)
	if !strings.HasPrefix(withoutStation, "设备表台账-") || !strings.HasSuffix(withoutStation, "-abcd1234.csv") {
		t.Fatalf("filename without station = %q", withoutStation)
	}
	cleaned := BuildExportFileName(model.ImportLedgerTypePoint, model.ExportFormatCSV, "../S/1", "task-abcd1234", now)
	if strings.ContainsAny(cleaned, "/\\") {
		t.Fatalf("cleaned filename = %q", cleaned)
	}
}

func newExporterTestDB(t *testing.T) *gormx.DB {
	t.Helper()
	dsn := "file:" + t.TempDir() + "/exporter.db?_loc=auto&parseTime=true"
	db := gormx.MustOpenWithConf(gormx.Config{DataSource: dsn})
	db.MustAutoMigrate(&model.IecDevice{}, &model.IecDevicePointMapping{}, &model.IecBusinessType{}, &model.IecExportTask{}, &model.IecLink{})
	t.Cleanup(func() {
		if sqlDB, err := db.DB.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	return db
}

func newTestManager(t *testing.T, db *gormx.DB, cfg config.ExportConfig) (*Manager, *model.IecExportTaskStore) {
	t.Helper()
	return newTestManagerWithRoot(t, db, cfg, t.TempDir())
}

func newTestManagerWithRoot(t *testing.T, db *gormx.DB, cfg config.ExportConfig, root string) (*Manager, *model.IecExportTaskStore) {
	t.Helper()
	if cfg.PathPrefix == "" {
		cfg.PathPrefix = "iecscope/tmp/exports"
	}
	if cfg.BatchSize == 0 {
		cfg.BatchSize = 2
	}
	if cfg.MaxRows == 0 {
		cfg.MaxRows = 1000
	}
	if cfg.StaleAfter == 0 {
		cfg.StaleAfter = time.Hour
	}
	if cfg.SweepInterval == 0 {
		cfg.SweepInterval = time.Hour
	}
	if cfg.FileRetention == 0 {
		cfg.FileRetention = time.Hour
	}
	store := model.NewIecExportTaskStore(db)
	manager, err := NewManager(cfg, root, store, model.NewIecDeviceStore(db), model.NewDevicePointMappingStore(db))
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	t.Cleanup(manager.Stop)
	return manager, store
}

func createAndRunExportTask(t *testing.T, manager *Manager, store *model.IecExportTaskStore, ledgerType, format string) *model.IecExportTask {
	t.Helper()
	return createAndRunExportTaskWithFilter(t, manager, store, ledgerType, format, model.ExportFilter{})
}

func createAndRunExportTaskWithFilter(t *testing.T, manager *Manager, store *model.IecExportTaskStore, ledgerType, format string, filter model.ExportFilter) *model.IecExportTask {
	t.Helper()
	filterJSON, err := filter.Encode()
	if err != nil {
		t.Fatalf("encode filter: %v", err)
	}
	taskID, err := tool.SimpleUUID()
	if err != nil {
		t.Fatalf("SimpleUUID: %v", err)
	}
	task := &model.IecExportTask{
		CreateUser: "user_123",
		UpdateUser: "user_123",
		LedgerType: ledgerType,
		Format:     format,
		FileName:   BuildExportFileName(ledgerType, format, filter.Station, taskID, time.Now()),
		FilterJSON: filterJSON,
		Status:     model.ExportTaskStatusPending,
	}
	task.Id = taskID
	if err := store.Create(context.Background(), task); err != nil {
		t.Fatalf("create task: %v", err)
	}
	if err := manager.Enqueue(task.Id); err != nil {
		t.Fatalf("enqueue task failed: %v", err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		current, err := store.FindOne(context.Background(), task.Id)
		if err != nil {
			t.Fatalf("find task: %v", err)
		}
		if current.Status == model.ExportTaskStatusSucceeded || current.Status == model.ExportTaskStatusFailed ||
			current.Status == model.ExportTaskStatusExpired {
			return current
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("export task %s not finished", task.Id)
	return nil
}

func TestManagerExportsDeviceAndPointLedgers(t *testing.T) {
	db := newExporterTestDB(t)
	now := time.Now()
	devices := []model.IecDevice{
		{LegacyStringBaseModel: gormx.LegacyStringBaseModel{LegacyTimeMixin: gormx.LegacyTimeMixin{CreateTime: now, UpdateTime: now}}, Station: "S1", DeviceId: "D1", DeviceName: "设备1", DeviceType: "一次设备", DeptCode: "dept-1"},
		{LegacyStringBaseModel: gormx.LegacyStringBaseModel{LegacyTimeMixin: gormx.LegacyTimeMixin{CreateTime: now, UpdateTime: now}}, Station: "S1", DeviceId: "D2", DeviceName: "设备2", DeviceType: "一次设备", DeptCode: "dept-2"},
		{LegacyStringBaseModel: gormx.LegacyStringBaseModel{LegacyTimeMixin: gormx.LegacyTimeMixin{CreateTime: now, UpdateTime: now}}, Station: "S2", DeviceId: "D1", DeviceName: "跨站设备", DeviceType: "一次设备", DeptCode: "dept-3"},
	}
	if err := db.Create(&devices).Error; err != nil {
		t.Fatalf("create devices: %v", err)
	}
	deletedDevice := &model.IecDevice{Station: "S2", DeviceId: "DELETED", DeviceName: "已删除", DeviceType: "一次设备", DeptCode: "dept-x"}
	if err := db.Create(deletedDevice).Error; err != nil {
		t.Fatalf("create deleted device: %v", err)
	}
	if err := db.Delete(deletedDevice).Error; err != nil {
		t.Fatalf("soft delete device: %v", err)
	}

	manager, store := newTestManager(t, db, config.ExportConfig{})
	csvTask := createAndRunExportTask(t, manager, store, model.ImportLedgerTypeDevice, model.ExportFormatCSV)
	if csvTask.Status != model.ExportTaskStatusSucceeded || csvTask.Exported != 3 || csvTask.Total != 3 {
		t.Fatalf("csv task = %+v", csvTask)
	}
	if !strings.HasPrefix(csvTask.FilePath.String, "iecscope/tmp/exports/") {
		t.Fatalf("csv filePath = %q", csvTask.FilePath.String)
	}
	_, fullPath, err := filex.ResolveStoredPath(manager.rootPath, csvTask.FilePath.String)
	if err != nil {
		t.Fatalf("resolve csv path: %v", err)
	}
	data, err := os.ReadFile(fullPath)
	if err != nil {
		t.Fatalf("read csv: %v", err)
	}
	if !bytes.HasPrefix(data, []byte{0xEF, 0xBB, 0xBF}) {
		t.Fatalf("csv missing utf-8 bom")
	}
	csvRows, skipped, err := importer.ParseDeviceLedger(csvTask.FileName, data, 100)
	if err != nil || skipped != 0 || len(csvRows) != 3 || csvRows[0].DeviceType != "一次设备" {
		t.Fatalf("parse csv rows=%d skipped=%d err=%v rows=%+v", len(csvRows), skipped, err, csvRows)
	}

	xlsxTask := createAndRunExportTask(t, manager, store, model.ImportLedgerTypeDevice, model.ExportFormatXLSX)
	if xlsxTask.Status != model.ExportTaskStatusSucceeded || xlsxTask.FileSize <= 0 {
		t.Fatalf("xlsx task = %+v", xlsxTask)
	}
	_, xlsxPath, err := filex.ResolveStoredPath(manager.rootPath, xlsxTask.FilePath.String)
	if err != nil {
		t.Fatalf("resolve xlsx path: %v", err)
	}
	xlsxData, err := os.ReadFile(xlsxPath)
	if err != nil {
		t.Fatalf("read xlsx: %v", err)
	}
	xlsxRows, skipped, err := importer.ParseDeviceLedger(xlsxTask.FileName, xlsxData, 100)
	if err != nil || skipped != 0 || len(xlsxRows) != 3 {
		t.Fatalf("parse xlsx rows=%d skipped=%d err=%v", len(xlsxRows), skipped, err)
	}

	// 点表台账：覆盖扩展字段、点位类型、允许推送 0、未分配设备/业务类型。
	linkKey := "link-1"
	linkID := util.LinkIDFromKey(linkKey)
	mappingA := &model.IecDevicePointMapping{
		Station:      "S1",
		LinkKey:      linkKey,
		LinkId:       linkID,
		Coa:          1,
		Ioa:          101,
		PointId:      util.PointID(linkID, 1, 101),
		DeviceId:     "D1",
		BusinessType: "telemetry",
		PointType:    7,
		PointName:    model.NullableString("温度"),
		EnablePush:   1,
		Description:  sql.NullString{String: "备注", Valid: true},
		Ext1:         sql.NullString{String: "alarm", Valid: true},
		DeptCode:     "dept-1",
	}
	mappingB := &model.IecDevicePointMapping{
		Station:    "S1",
		LinkKey:    linkKey,
		LinkId:     linkID,
		Coa:        1,
		Ioa:        102,
		PointId:    util.PointID(linkID, 1, 102),
		PointType:  1,
		DeptCode:   "dept-2",
		EnablePush: 1,
	}
	if err := db.Create(mappingA).Error; err != nil {
		t.Fatalf("create mappingA: %v", err)
	}
	if err := db.Create(mappingB).Error; err != nil {
		t.Fatalf("create mappingB: %v", err)
	}
	if err := db.Model(&model.IecDevicePointMapping{}).Where("id = ?", mappingA.Id).UpdateColumn("enable_push", 0).Error; err != nil {
		t.Fatalf("update enable_push: %v", err)
	}
	pointTask := createAndRunExportTask(t, manager, store, model.ImportLedgerTypePoint, model.ExportFormatXLSX)
	if pointTask.Status != model.ExportTaskStatusSucceeded || pointTask.Exported != 2 {
		t.Fatalf("point task = %+v", pointTask)
	}
	_, pointPath, err := filex.ResolveStoredPath(manager.rootPath, pointTask.FilePath.String)
	if err != nil {
		t.Fatalf("resolve point path: %v", err)
	}
	pointData, err := os.ReadFile(pointPath)
	if err != nil {
		t.Fatalf("read point xlsx: %v", err)
	}
	pointRows, skipped, err := importer.ParsePointLedger(pointTask.FileName, pointData, 100)
	if err != nil || skipped != 0 || len(pointRows) != 2 {
		t.Fatalf("parse point xlsx rows=%d skipped=%d err=%v", len(pointRows), skipped, err)
	}
	byIoa := map[int]importer.PointImportRow{}
	for _, row := range pointRows {
		byIoa[row.Ioa] = row
	}
	a := byIoa[101]
	if a.DeviceID != "D1" || a.BusinessType != "telemetry" || a.PointType != 7 || a.PointName != "温度" ||
		a.Description != "备注" || a.Ext1 != "alarm" || a.DeptCode != "dept-1" || a.EnablePush == nil || *a.EnablePush != 0 {
		t.Fatalf("exported point A = %+v", a)
	}
	if len(a.RawValues) != 16 || a.RawValues[4] != "温度" || a.RawValues[5] != "D1" {
		t.Fatalf("exported point A raw values = %+v", a.RawValues)
	}
	b := byIoa[102]
	if b.DeptCode != "dept-2" || b.DeviceID != util.Unassigned || b.BusinessType != util.Unassigned || b.PointType != 1 || b.EnablePush == nil || *b.EnablePush != 1 {
		t.Fatalf("exported point B = %+v", b)
	}
	if len(b.RawValues) != 16 || b.RawValues[4] != "" || b.RawValues[5] != util.Unassigned {
		t.Fatalf("exported point B raw values = %+v", b.RawValues)
	}
}

func TestPointExportDeviceNameAndType(t *testing.T) {
	cases := []struct {
		name     string
		mapping  model.IecDevicePointMapping
		wantName string
		wantType string
	}{
		{
			name:     "assigned device returns name and type",
			mapping:  model.IecDevicePointMapping{DeviceId: "D1", Device: &model.IecDevice{DeviceName: " 1号主变 ", DeviceType: " 一次设备 "}},
			wantName: "1号主变",
			wantType: "一次设备",
		},
		{
			name:     "unassigned device ignores preload",
			mapping:  model.IecDevicePointMapping{DeviceId: util.Unassigned, Device: &model.IecDevice{DeviceName: "不应展示", DeviceType: "不应展示"}},
			wantName: "",
			wantType: "",
		},
		{
			name:     "assigned device missing returns empty",
			mapping:  model.IecDevicePointMapping{DeviceId: "D404"},
			wantName: "",
			wantType: "",
		},
	}
	for _, tc := range cases {
		if got := deviceNameForExport(tc.mapping); got != tc.wantName {
			t.Fatalf("%s: deviceNameForExport = %q, want %q", tc.name, got, tc.wantName)
		}
		if got := deviceTypeForExport(tc.mapping); got != tc.wantType {
			t.Fatalf("%s: deviceTypeForExport = %q, want %q", tc.name, got, tc.wantType)
		}
	}
	headers := pointExportHeaders()
	if len(headers) != 18 || headers[4] != "点位名称" || headers[5] != "设备ID" || headers[6] != "设备名称" || headers[7] != "设备类型" || headers[8] != "业务类型编码" {
		t.Fatalf("point export headers = %v", headers)
	}
	// 导入模板列不包含只用于导出展示的设备名称、设备类型。
	importHeaders := importer.PointLedgerHeaders()
	if len(importHeaders) != 16 {
		t.Fatalf("point import template headers = %v", importHeaders)
	}
	for _, h := range importHeaders {
		if h == "设备名称" || h == "设备类型" {
			t.Fatalf("point import template should not contain export-only column %q: %v", h, importHeaders)
		}
	}
	mapping := model.IecDevicePointMapping{DeviceId: "D1", Device: &model.IecDevice{DeviceName: "1号主变", DeviceType: "一次设备"}}
	row := pointExportRow(mapping)
	if len(row) != 18 || row[5] != "D1" || row[6] != "1号主变" || row[7] != "一次设备" {
		t.Fatalf("point export row = %v", row)
	}
}

func TestManagerExportsFilteredDeviceAndPointLedgers(t *testing.T) {
	db := newExporterTestDB(t)
	now := time.Now()
	devices := []model.IecDevice{
		{LegacyStringBaseModel: gormx.LegacyStringBaseModel{LegacyTimeMixin: gormx.LegacyTimeMixin{CreateTime: now, UpdateTime: now}}, Station: "S1", DeviceId: "D1", DeviceName: "变压器A", DeviceType: "一次设备", DeptCode: "dept-1"},
		{LegacyStringBaseModel: gormx.LegacyStringBaseModel{LegacyTimeMixin: gormx.LegacyTimeMixin{CreateTime: now, UpdateTime: now}}, Station: "S1", DeviceId: "D2", DeviceName: "开关B", DeviceType: "一次设备", DeptCode: "dept-1"},
		{LegacyStringBaseModel: gormx.LegacyStringBaseModel{LegacyTimeMixin: gormx.LegacyTimeMixin{CreateTime: now, UpdateTime: now}}, Station: "S2", DeviceId: "D3", DeviceName: "设备C", DeviceType: "一次设备", DeptCode: "dept-2"},
	}
	if err := db.Create(&devices).Error; err != nil {
		t.Fatalf("create devices: %v", err)
	}
	linkA, linkB, linkC := "link-a", "link-b", "link-c"
	linkIDA, linkIDB, linkIDC := util.LinkIDFromKey(linkA), util.LinkIDFromKey(linkB), util.LinkIDFromKey(linkC)
	mappings := []*model.IecDevicePointMapping{
		{Station: "S1", LinkKey: linkA, LinkId: linkIDA, Coa: 1, Ioa: 1, PointId: util.PointID(linkIDA, 1, 1), DeviceId: "D1", BusinessType: "telemetry", PointType: 7, PointName: model.NullableString("温度"), EnablePush: 1, DeptCode: "dept-1"},
		{Station: "S1", LinkKey: linkB, LinkId: linkIDB, Coa: 1, Ioa: 2, PointId: util.PointID(linkIDB, 1, 2), DeviceId: "D2", BusinessType: "telesignal", PointType: 1, PointName: model.NullableString("开关"), EnablePush: 1, DeptCode: "dept-1"},
		{Station: "S2", LinkKey: linkC, LinkId: linkIDC, Coa: 1, Ioa: 3, PointId: util.PointID(linkIDC, 1, 3), DeviceId: "D3", BusinessType: "telemetry", PointType: 7, PointName: model.NullableString("温度2"), EnablePush: 1, DeptCode: "dept-2"},
	}
	for _, mapping := range mappings {
		if err := db.Create(mapping).Error; err != nil {
			t.Fatalf("create mapping: %v", err)
		}
	}

	manager, store := newTestManager(t, db, config.ExportConfig{})
	readCSV := func(task *model.IecExportTask) []byte {
		t.Helper()
		if task.Status != model.ExportTaskStatusSucceeded {
			t.Fatalf("filtered task = %+v", task)
		}
		_, fullPath, err := filex.ResolveStoredPath(manager.rootPath, task.FilePath.String)
		if err != nil {
			t.Fatalf("resolve path: %v", err)
		}
		data, err := os.ReadFile(fullPath)
		if err != nil {
			t.Fatalf("read file: %v", err)
		}
		return data
	}

	// 设备按站点 + 关键字筛选。
	deviceTask := createAndRunExportTaskWithFilter(t, manager, store, model.ImportLedgerTypeDevice, model.ExportFormatCSV, model.ExportFilter{
		Station: "S1",
		Keyword: "变压器",
	})
	if deviceTask.Exported != 1 || deviceTask.Total != 1 {
		t.Fatalf("filtered device task = %+v", deviceTask)
	}
	deviceRows, _, err := importer.ParseDeviceLedger(deviceTask.FileName, readCSV(deviceTask), 100)
	if err != nil || len(deviceRows) != 1 || deviceRows[0].DeviceID != "D1" {
		t.Fatalf("filtered device rows=%+v err=%v", deviceRows, err)
	}

	// 设备按链路关联筛选。
	deviceByLinkTask := createAndRunExportTaskWithFilter(t, manager, store, model.ImportLedgerTypeDevice, model.ExportFormatCSV, model.ExportFilter{
		Station: "S1",
		LinkIDs: []string{linkIDA},
	})
	deviceByLinkRows, _, err := importer.ParseDeviceLedger(deviceByLinkTask.FileName, readCSV(deviceByLinkTask), 100)
	if err != nil || len(deviceByLinkRows) != 1 || deviceByLinkRows[0].DeviceID != "D1" {
		t.Fatalf("device by link rows=%+v err=%v", deviceByLinkRows, err)
	}

	// 点表按站点 + 业务类型 + 点位类型筛选。
	pointTask := createAndRunExportTaskWithFilter(t, manager, store, model.ImportLedgerTypePoint, model.ExportFormatXLSX, model.ExportFilter{
		Station:      "S1",
		BusinessType: "telemetry",
		PointTypes:   []int{7},
	})
	if pointTask.Exported != 1 || pointTask.Total != 1 {
		t.Fatalf("filtered point task = %+v", pointTask)
	}
	_, pointFullPath, err := filex.ResolveStoredPath(manager.rootPath, pointTask.FilePath.String)
	if err != nil {
		t.Fatalf("resolve point path: %v", err)
	}
	pointData, err := os.ReadFile(pointFullPath)
	if err != nil {
		t.Fatalf("read point file: %v", err)
	}
	pointRows, _, err := importer.ParsePointLedger(pointTask.FileName, pointData, 100)
	if err != nil || len(pointRows) != 1 || pointRows[0].LinkKey != linkA || pointRows[0].PointName != "温度" {
		t.Fatalf("filtered point rows=%+v err=%v", pointRows, err)
	}

	// 点表按点位 ID 精确筛选。
	pointByIDTask := createAndRunExportTaskWithFilter(t, manager, store, model.ImportLedgerTypePoint, model.ExportFormatCSV, model.ExportFilter{
		PointIDs: []string{util.PointID(linkIDB, 1, 2)},
	})
	pointByIDRows, _, err := importer.ParsePointLedger(pointByIDTask.FileName, readCSV(pointByIDTask), 100)
	if err != nil || len(pointByIDRows) != 1 || pointByIDRows[0].LinkKey != linkB {
		t.Fatalf("point by id rows=%+v err=%v", pointByIDRows, err)
	}

	// 点表按关键字模糊匹配点位名称。
	pointByKeywordTask := createAndRunExportTaskWithFilter(t, manager, store, model.ImportLedgerTypePoint, model.ExportFormatCSV, model.ExportFilter{
		Keyword: "开关",
	})
	pointByKeywordRows, _, err := importer.ParsePointLedger(pointByKeywordTask.FileName, readCSV(pointByKeywordTask), 100)
	if err != nil || len(pointByKeywordRows) != 1 || pointByKeywordRows[0].LinkKey != linkB {
		t.Fatalf("point by keyword rows=%+v err=%v", pointByKeywordRows, err)
	}
}

func TestManagerExportRowLimitAndFormatFallback(t *testing.T) {
	db := newExporterTestDB(t)
	now := time.Now()
	for _, deviceID := range []string{"D1", "D2"} {
		device := &model.IecDevice{Station: "S1", DeviceId: deviceID, DeviceName: deviceID, DeviceType: "一次设备", DeptCode: "dept"}
		device.CreateTime, device.UpdateTime = now, now
		if err := db.Create(device).Error; err != nil {
			t.Fatalf("create device: %v", err)
		}
	}
	manager, store := newTestManager(t, db, config.ExportConfig{MaxRows: 1})
	task := createAndRunExportTask(t, manager, store, model.ImportLedgerTypeDevice, model.ExportFormatCSV)
	if task.Status != model.ExportTaskStatusFailed || !strings.Contains(task.ErrorMessage.String, "导出行数超过上限") {
		t.Fatalf("task = %+v", task)
	}
	if task.FilePath.Valid || task.FilePath.String != "" {
		t.Fatalf("failed task filePath = %q", task.FilePath.String)
	}

	// 未指定格式按 CSV 处理。
	manager2, store2 := newTestManager(t, db, config.ExportConfig{MaxRows: 100})
	task2 := createAndRunExportTask(t, manager2, store2, model.ImportLedgerTypeDevice, "")
	if task2.Status != model.ExportTaskStatusSucceeded || !strings.HasSuffix(task2.FileName, ".csv") {
		t.Fatalf("default format task = %+v", task2)
	}
}

func TestManagerSweepExpiresFilesAndFailsStaleTasks(t *testing.T) {
	db := newExporterTestDB(t)
	root := t.TempDir()
	manager, store := newTestManagerWithRoot(t, db, config.ExportConfig{
		SweepInterval: 20 * time.Millisecond,
		StaleAfter:    time.Hour,
		FileRetention: time.Hour,
	}, root)
	ctx := context.Background()

	// 过期成功的导出文件应被删除并标记 expired。
	relPath := "iecscope/tmp/exports/20261221/old.csv"
	_, fullPath, err := filex.ResolveStoredPath(root, relPath)
	if err != nil {
		t.Fatalf("resolve path: %v", err)
	}
	if err := os.MkdirAll(filepath.Dir(fullPath), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(fullPath, []byte("a,b\n1,2\n"), 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}
	expiredTask := &model.IecExportTask{
		LedgerType: model.ImportLedgerTypeDevice,
		Format:     model.ExportFormatCSV,
		FileName:   "old.csv",
		Status:     model.ExportTaskStatusSucceeded,
		Total:      1,
		Exported:   1,
		FilePath:   model.NullableString(relPath),
		ExpiresAt:  sql.NullTime{Time: time.Now().Add(-time.Minute), Valid: true},
	}
	if err := store.Create(ctx, expiredTask); err != nil {
		t.Fatalf("create expired task: %v", err)
	}

	// 最后一次更新时间超过 StaleAfter 的运行中任务应被置为失败。
	staleTask := &model.IecExportTask{
		LedgerType: model.ImportLedgerTypeDevice,
		Format:     model.ExportFormatCSV,
		FileName:   "stale.csv",
		Status:     model.ExportTaskStatusRunning,
	}
	if err := store.Create(ctx, staleTask); err != nil {
		t.Fatalf("create stale task: %v", err)
	}
	if err := db.Model(&model.IecExportTask{}).Where("id = ?", staleTask.Id).UpdateColumn("update_time", time.Now().Add(-2*time.Hour)).Error; err != nil {
		t.Fatalf("make stale: %v", err)
	}

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		recoveredExpired, _ := store.FindOne(ctx, expiredTask.Id)
		recoveredStale, _ := store.FindOne(ctx, staleTask.Id)
		if recoveredExpired != nil && recoveredExpired.Status == model.ExportTaskStatusExpired &&
			recoveredStale != nil && recoveredStale.Status == model.ExportTaskStatusFailed {
			if _, statErr := os.Stat(fullPath); !os.IsNotExist(statErr) {
				t.Fatalf("expired file still exists or stat err: %v", statErr)
			}
			if recoveredExpired.FilePath.Valid || recoveredExpired.FilePath.String != "" || recoveredExpired.FileSize != 0 {
				t.Fatalf("expired task = %+v", recoveredExpired)
			}
			if !strings.Contains(recoveredStale.ErrorMessage.String, "长时间未完成") {
				t.Fatalf("stale task = %+v", recoveredStale)
			}
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("sweep did not finish in time, manager=%v", manager)
}
