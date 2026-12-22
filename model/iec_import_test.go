package model

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"zero-service/common/gormx"
	"zero-service/common/iec104/util"

	"gorm.io/gorm"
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

func TestImportDevicesCreatesUpdatesAndRestores(t *testing.T) {
	db := newImportTestDB(t)
	ctx := context.Background()
	store := NewIecDeviceStore(db)

	created, updated, err := store.ImportDevices(ctx, []DeviceImportRow{
		{Station: "S1", DeviceID: "D1", DeviceName: "设备1", DeptCode: "dept-1"},
		{Station: "S1", DeviceID: "D2", DeviceName: "设备2", DeptCode: "dept-2"},
	}, "app_test", nil)
	if err != nil {
		t.Fatalf("ImportDevices initial: %v", err)
	}
	if created != 2 || updated != 0 {
		t.Fatalf("initial counts = (%d,%d), want (2,0)", created, updated)
	}
	device, err := store.FindOneByID(ctx, mustDeviceID(t, db, "S1", "D1"))
	if err != nil {
		t.Fatalf("find device: %v", err)
	}
	if device.DeviceName != "设备1" || device.DeptCode != "dept-1" || device.CreateUser != "app_test" || device.UpdateUser != "app_test" {
		t.Fatalf("device = %+v", device)
	}

	// 软删除后再次导入应恢复，并按唯一键计入更新。
	if err := db.WithContext(ctx).Delete(&IecDevice{LegacyStringBaseModel: gormx.LegacyStringBaseModel{LegacyStringIDMixin: gormx.LegacyStringIDMixin{Id: device.Id}}}).Error; err != nil {
		t.Fatalf("soft delete device: %v", err)
	}
	created, updated, err = store.ImportDevices(ctx, []DeviceImportRow{
		{Station: "S1", DeviceID: "D1", DeviceName: "设备1-新", DeptCode: "dept-9"},
		{Station: "S2", DeviceID: "D1", DeviceName: "跨站同名", DeptCode: ""},
	}, "user_1", nil)
	if err != nil {
		t.Fatalf("ImportDevices upsert: %v", err)
	}
	if created != 1 || updated != 1 {
		t.Fatalf("upsert counts = (%d,%d), want (1,1)", created, updated)
	}
	restored, err := store.FindOneByID(ctx, device.Id)
	if err != nil {
		t.Fatalf("find restored device: %v", err)
	}
	if restored.DeviceName != "设备1-新" || restored.DeptCode != "dept-9" || restored.UpdateUser != "user_1" {
		t.Fatalf("restored device = %+v", restored)
	}
	if restored.CreateUser != "app_test" {
		t.Fatalf("CreateUser = %q, want preserve app_test", restored.CreateUser)
	}
	if restored.Deleted() {
		t.Fatal("restored device still marked deleted")
	}

	// 机构编码选填：更新时为空应写入空串而非 NULL，且能正常回读。
	created, updated, err = store.ImportDevices(ctx, []DeviceImportRow{
		{Station: "S1", DeviceID: "D1", DeviceName: "设备1-无机构", DeptCode: ""},
	}, "user_2", nil)
	if err != nil {
		t.Fatalf("ImportDevices clear dept: %v", err)
	}
	if created != 0 || updated != 1 {
		t.Fatalf("clear dept counts = (%d,%d), want (0,1)", created, updated)
	}
	cleared, err := store.FindOneByID(ctx, device.Id)
	if err != nil {
		t.Fatalf("find cleared device: %v", err)
	}
	if cleared.DeviceName != "设备1-无机构" || cleared.DeptCode != "" || cleared.UpdateUser != "user_2" {
		t.Fatalf("cleared device = %+v", cleared)
	}
}

func TestImportDevicesRollsBackAndWrapsSourceError(t *testing.T) {
	db := newImportTestDB(t)
	ctx := context.Background()
	store := NewIecDeviceStore(db)

	_, err := store.ImportDevicesStream(ctx, "app_test", func(emit func(DeviceImportRow) error, reject func(ImportIssue) error) error {
		for i := 0; i < 2; i++ {
			if emitErr := emit(DeviceImportRow{
				Station: "S1", DeviceID: "D" + string(rune('1'+i)), DeviceName: "设备", DeptCode: "dept-1",
			}); emitErr != nil {
				return emitErr
			}
		}
		return errors.New("第 4 行：设备名称不能为空")
	}, ImportCallbacks{})
	if err == nil {
		t.Fatal("ImportDevicesStream error = nil, want validation error")
	}
	var validationErr *ImportValidationError
	if !errors.As(err, &validationErr) || !strings.Contains(validationErr.Message, "第 4 行") {
		t.Fatalf("err = %v, want ImportValidationError", err)
	}
	var count int64
	if err := db.Model(&IecDevice{}).Where("station = ?", "S1").Count(&count).Error; err != nil {
		t.Fatalf("count devices: %v", err)
	}
	if count != 0 {
		t.Fatalf("device count = %d, want 0 after rollback", count)
	}
}

func TestImportDevicesBatchCommitKeepsPriorBatchesAndStats(t *testing.T) {
	db := newImportTestDB(t)
	ctx := context.Background()
	store := NewIecDeviceStore(db)

	createCalls := 0
	if err := db.Callback().Create().Before("gorm:create").Register("test:fail_second_device_batch", func(tx *gorm.DB) {
		if tx.Statement.Table != "iec_device" {
			return
		}
		createCalls++
		if createCalls == 2 {
			tx.AddError(errors.New("模拟第二批写入失败"))
		}
	}); err != nil {
		t.Fatalf("register create callback: %v", err)
	}

	var progressList []ImportProgress
	stats, err := store.ImportDevicesStream(ctx, "app_test", func(emit func(DeviceImportRow) error, reject func(ImportIssue) error) error {
		for i := 0; i < 500; i++ {
			if emitErr := emit(DeviceImportRow{Station: "S1", DeviceID: fmt.Sprintf("D%04d", i), DeviceName: "设备", DeptCode: "dept-1"}); emitErr != nil {
				return emitErr
			}
		}
		// 第二批 499 条有效 + 1 条忽略行，该批写入失败时这些统计都不应计入。
		for i := 500; i < 999; i++ {
			if emitErr := emit(DeviceImportRow{Station: "S1", DeviceID: fmt.Sprintf("D%04d", i), DeviceName: "设备", DeptCode: "dept-1"}); emitErr != nil {
				return emitErr
			}
		}
		return reject(ImportIssue{RowNumber: 1002, Reason: "模拟非法行"})
	}, ImportCallbacks{
		OnIssue: func(ImportIssue) error { return nil },
		OnProgress: func(progress ImportProgress) {
			progressList = append(progressList, progress)
		},
	})
	if err == nil || !strings.Contains(err.Error(), "模拟第二批写入失败") {
		t.Fatalf("err = %v, want second batch error", err)
	}
	if stats.Created != 500 || stats.Updated != 0 || stats.Ignored != 0 || stats.Skipped != 0 || stats.Total != 500 {
		t.Fatalf("stats = %+v, want only first committed batch stats", stats)
	}
	if len(progressList) != 1 || progressList[0] != (ImportProgress{Total: 500, Created: 500}) {
		t.Fatalf("progress = %+v, want one committed batch progress", progressList)
	}
	var count int64
	if err := db.Model(&IecDevice{}).Where("station = ?", "S1").Count(&count).Error; err != nil {
		t.Fatalf("count devices: %v", err)
	}
	if count != 500 {
		t.Fatalf("device count = %d, want 500 from committed first batch", count)
	}
}

func TestImportDevicesPreservesCommittedStatsOnSourceError(t *testing.T) {
	db := newImportTestDB(t)
	ctx := context.Background()
	store := NewIecDeviceStore(db)

	stats, err := store.ImportDevicesStream(ctx, "app_test", func(emit func(DeviceImportRow) error, reject func(ImportIssue) error) error {
		for i := 0; i < 500; i++ {
			if emitErr := emit(DeviceImportRow{Station: "S1", DeviceID: fmt.Sprintf("D%04d", i), DeviceName: "设备", DeptCode: "dept-1"}); emitErr != nil {
				return emitErr
			}
		}
		return errors.New("第 502 行：设备名称不能为空")
	}, ImportCallbacks{})
	if err == nil {
		t.Fatal("ImportDevicesStream error = nil, want validation error")
	}
	var validationErr *ImportValidationError
	if !errors.As(err, &validationErr) {
		t.Fatalf("err = %v, want ImportValidationError", err)
	}
	if stats.Created != 500 || stats.Total != 500 {
		t.Fatalf("stats = %+v, want committed first batch stats", stats)
	}
	var count int64
	if err := db.Model(&IecDevice{}).Where("station = ?", "S1").Count(&count).Error; err != nil {
		t.Fatalf("count devices: %v", err)
	}
	if count != 500 {
		t.Fatalf("device count = %d, want 500 from committed first batch", count)
	}
}

func TestImportDevicesReportsProgressPerBatch(t *testing.T) {
	db := newImportTestDB(t)
	ctx := context.Background()
	store := NewIecDeviceStore(db)

	rows := make([]DeviceImportRow, 0, 501)
	for i := 0; i < 500; i++ {
		rows = append(rows, DeviceImportRow{
			Station:    "S1",
			DeviceID:   fmt.Sprintf("D%03d", i),
			DeviceName: fmt.Sprintf("设备%d", i),
			DeptCode:   "dept-1",
		})
	}
	// 第 501 行重复第一批的首行：跨批仍按最后一行更新数据，并计入 skipped。
	rows = append(rows, DeviceImportRow{Station: "S1", DeviceID: "D000", DeviceName: "最终名称", DeptCode: "dept-1"})

	var progressList []ImportProgress
	stats, err := store.ImportDevicesStream(ctx, "app_test", sliceImportSource(rows), ImportCallbacks{
		OnProgress: func(progress ImportProgress) {
			progressList = append(progressList, progress)
		},
	})
	if err != nil {
		t.Fatalf("ImportDevicesStream: %v", err)
	}
	if stats.Created != 500 || stats.Updated != 0 || stats.Skipped != 1 || stats.Ignored != 0 || stats.Total != 501 {
		t.Fatalf("stats = %+v, want created=500 skipped=1 total=501", stats)
	}
	want := []ImportProgress{
		{Total: 500, Created: 500},
		{Total: 501, Created: 500, Skipped: 1},
	}
	if len(progressList) != len(want) {
		t.Fatalf("progress = %+v, want %+v", progressList, want)
	}
	for i := range want {
		if progressList[i] != want[i] {
			t.Fatalf("progress[%d] = %+v, want %+v", i, progressList[i], want[i])
		}
	}
	var first IecDevice
	if err := db.Where("station = ? AND device_id = ?", "S1", "D000").First(&first).Error; err != nil || first.DeviceName != "最终名称" {
		t.Fatalf("D000 = %+v, err=%v", first, err)
	}
}

// 设备预查必须按场站分组走 (station, device_id) 索引，查询次数不能随批次内业务键数量线性膨胀。
func TestImportDevicesLookupQueryCountStable(t *testing.T) {
	db := newImportTestDB(t)
	ctx := context.Background()
	queryCount := 0
	db.Callback().Query().After("gorm:query").Register("test:count_device_import_select", func(*gorm.DB) {
		queryCount++
	})

	rows := make([]DeviceImportRow, 0, 501)
	for i := 0; i < 501; i++ {
		rows = append(rows, DeviceImportRow{
			Station:    "S1",
			DeviceID:   fmt.Sprintf("D%04d", i),
			DeviceName: fmt.Sprintf("设备%d", i),
			DeptCode:   "dept-1",
		})
	}
	stats, err := NewIecDeviceStore(db).ImportDevicesStream(ctx, "app_test", sliceImportSource(rows), ImportCallbacks{})
	if err != nil {
		t.Fatalf("ImportDevicesStream: %v", err)
	}
	if stats.Created != 501 || stats.Updated != 0 {
		t.Fatalf("stats = %+v, want created=501", stats)
	}
	// 501 行分为 500 + 1 两批，每批同一场站只需 1 次预查；旧的 OR 拼接实现需要 6 次。
	if queryCount > 2 {
		t.Fatalf("pre-query count = %d, want <= 2 (one per batch)", queryCount)
	}
}

// 点位预查按 (link_id, coa) 分组走唯一索引，避免同批 500 个点位触发 5 次 OR 大查询。
func TestImportPointMappingsLookupQueryCountStable(t *testing.T) {
	db := newImportTestDB(t)
	ctx := context.Background()
	seedImportLinks(t, db, IecLink{Station: "S1", LinkKey: "link-1", LinkId: "h1", Host: "10.0.0.1", Port: 2404})
	queryCount := 0
	db.Callback().Query().After("gorm:query").Register("test:count_point_import_select", func(*gorm.DB) {
		queryCount++
	})

	rows := make([]PointImportRow, 0, 501)
	for i := 1; i <= 501; i++ {
		rows = append(rows, PointImportRow{
			Station:      "S1",
			LinkKey:      "link-1",
			LinkID:       "h1",
			Coa:          1,
			Ioa:          i,
			DeviceID:     "__unassigned__",
			BusinessType: "__unassigned__",
		})
	}
	stats, err := NewDevicePointMappingStore(db).ImportPointMappingsStream(ctx, "app_test", sliceImportSource(rows), ImportCallbacks{})
	if err != nil {
		t.Fatalf("ImportPointMappingsStream: %v", err)
	}
	if stats.Created != 501 || stats.Updated != 0 {
		t.Fatalf("stats = %+v, want created=501", stats)
	}
	if queryCount > 4 {
		t.Fatalf("pre-query count = %d, want <= 4 (constant per batch)", queryCount)
	}
}

// 单批跨多个场站、链路与 COA 时，分组预查仍需精确命中已有记录并保留软删除恢复语义。
func TestImportDevicesAndPointsLookupAcrossGroups(t *testing.T) {
	db := newImportTestDB(t)
	ctx := context.Background()
	deviceStore := NewIecDeviceStore(db)
	if _, _, err := deviceStore.ImportDevices(ctx, []DeviceImportRow{
		{Station: "S1", DeviceID: "D1", DeviceName: "旧设备1", DeptCode: "dept-1"},
		{Station: "S1", DeviceID: "D2", DeviceName: "旧设备2", DeptCode: "dept-1"},
		{Station: "S2", DeviceID: "D1", DeviceName: "旧设备3", DeptCode: "dept-2"},
	}, "seed", nil); err != nil {
		t.Fatalf("seed devices: %v", err)
	}
	stats, err := deviceStore.ImportDevicesStream(ctx, "app_test", sliceImportSource([]DeviceImportRow{
		{Station: "S1", DeviceID: "D1", DeviceName: "更新设备1", DeptCode: "dept-1"},
		{Station: "S2", DeviceID: "D1", DeviceName: "更新设备3", DeptCode: "dept-2"},
		{Station: "S2", DeviceID: "D2", DeviceName: "新增设备2", DeptCode: "dept-2"},
		{Station: "S3", DeviceID: "D2", DeviceName: "新增设备4", DeptCode: "dept-3"},
	}), ImportCallbacks{})
	if err != nil {
		t.Fatalf("device import: %v", err)
	}
	if stats.Created != 2 || stats.Updated != 2 {
		t.Fatalf("device stats = %+v, want created=2 updated=2", stats)
	}

	mappingStore := NewDevicePointMappingStore(db)
	linkA, linkB := util.LinkIDFromKey("link-a"), util.LinkIDFromKey("link-b")
	seedImportLinks(t, db,
		IecLink{Station: "S1", LinkKey: "link-a", LinkId: linkA, Host: "10.0.0.1", Port: 2404},
		IecLink{Station: "S1", LinkKey: "link-b", LinkId: linkB, Host: "10.0.0.2", Port: 2404},
	)
	seedPoints := []PointImportRow{
		{Station: "S1", LinkKey: "link-a", LinkID: linkA, Coa: 1, Ioa: 1, DeviceID: "__unassigned__", BusinessType: "__unassigned__", PointName: "旧点位A1"},
		{Station: "S1", LinkKey: "link-a", LinkID: linkA, Coa: 2, Ioa: 1, DeviceID: "__unassigned__", BusinessType: "__unassigned__", PointName: "旧点位A2"},
		{Station: "S1", LinkKey: "link-b", LinkID: linkB, Coa: 1, Ioa: 1, DeviceID: "__unassigned__", BusinessType: "__unassigned__", PointName: "旧点位B1"},
	}
	if _, _, err := mappingStore.ImportPointMappings(ctx, seedPoints, "seed", nil); err != nil {
		t.Fatalf("seed points: %v", err)
	}
	pointStats, err := mappingStore.ImportPointMappingsStream(ctx, "app_test", sliceImportSource([]PointImportRow{
		{Station: "S1", LinkKey: "link-a", LinkID: linkA, Coa: 1, Ioa: 1, DeviceID: "__unassigned__", BusinessType: "__unassigned__", PointName: "新点位A1"},
		{Station: "S1", LinkKey: "link-a", LinkID: linkA, Coa: 2, Ioa: 1, DeviceID: "__unassigned__", BusinessType: "__unassigned__", PointName: "新点位A2"},
		{Station: "S1", LinkKey: "link-b", LinkID: linkB, Coa: 1, Ioa: 1, DeviceID: "__unassigned__", BusinessType: "__unassigned__", PointName: "新点位B1"},
		{Station: "S1", LinkKey: "link-b", LinkID: linkB, Coa: 1, Ioa: 2, DeviceID: "__unassigned__", BusinessType: "__unassigned__", PointName: "新增点位B2"},
	}), ImportCallbacks{})
	if err != nil {
		t.Fatalf("point import: %v", err)
	}
	if pointStats.Created != 1 || pointStats.Updated != 3 {
		t.Fatalf("point stats = %+v, want created=1 updated=3", pointStats)
	}
	updated, err := mappingStore.FindOneByPointID(ctx, utilPointID(t, linkA, 2, 1))
	if err != nil || updated.PointName.String != "新点位A2" {
		t.Fatalf("updated point = %+v, err=%v", updated, err)
	}
}

func mustDeviceID(t *testing.T, db *gormx.DB, station, deviceID string) string {
	t.Helper()
	var device IecDevice
	if err := db.Where("station = ? AND device_id = ?", station, deviceID).First(&device).Error; err != nil {
		t.Fatalf("query device %s/%s: %v", station, deviceID, err)
	}
	return device.Id
}

func TestImportPointMappingsUpsertPreserveAndBulk(t *testing.T) {
	db := newImportTestDB(t)
	ctx := context.Background()
	store := NewDevicePointMappingStore(db)

	disabled := 0
	rows := []PointImportRow{{
		RowNumber:    2,
		Station:      "S1",
		LinkKey:      "link-1",
		LinkID:       "h1",
		Coa:          1,
		Ioa:          1,
		DeviceID:     "__unassigned__",
		PointName:    "点位1",
		BusinessType: "__unassigned__",
		PointType:    7,
		EnablePush:   &disabled,
		Description:  "备注",
		Ext1:         "alarm",
	}}
	// LinkID/PointID 实际由 linkKey 推导，这里覆盖为合法值。
	rows[0].LinkID = "h" + "2p"
	seedImportLinks(t, db,
		IecLink{Station: "S1", LinkKey: "link-1", LinkId: rows[0].LinkID, Host: "10.0.0.1", Port: 2404},
		IecLink{Station: "S1", LinkKey: "bulk-link", LinkId: "hbulk", Host: "10.0.0.3", Port: 2404},
	)
	created, updated, err := store.ImportPointMappings(ctx, rows, "app_test", nil)
	if err != nil {
		t.Fatalf("ImportPointMappings initial: %v", err)
	}
	if created != 1 || updated != 0 {
		t.Fatalf("initial counts = (%d,%d), want (1,0)", created, updated)
	}
	first, err := store.FindOneByPointID(ctx, utilPointID(t, rows[0].LinkID, 1, 1))
	if err != nil {
		t.Fatalf("find mapping: %v", err)
	}
	if first.PointType != 7 || first.EnablePush != 0 || first.PointName.String != "点位1" || first.Ext1.String != "alarm" {
		t.Fatalf("first mapping = %+v", first)
	}

	// 未填写 pointType / enablePush 时保留数据库原值。
	created, updated, err = store.ImportPointMappings(ctx, []PointImportRow{{
		RowNumber:    2,
		Station:      "S1",
		LinkKey:      "link-1",
		LinkID:       rows[0].LinkID,
		Coa:          1,
		Ioa:          1,
		PointName:    "点位1-改",
		BusinessType: "__unassigned__",
		DeviceID:     "__unassigned__",
	}}, "user_1", nil)
	if err != nil {
		t.Fatalf("ImportPointMappings update: %v", err)
	}
	if created != 0 || updated != 1 {
		t.Fatalf("update counts = (%d,%d), want (0,1)", created, updated)
	}
	updatedRow, err := store.FindOneByPointID(ctx, utilPointID(t, rows[0].LinkID, 1, 1))
	if err != nil {
		t.Fatalf("find updated mapping: %v", err)
	}
	if updatedRow.PointName.String != "点位1-改" {
		t.Fatalf("updated mapping = %+v", updatedRow)
	}
	if updatedRow.PointType != 7 || updatedRow.EnablePush != 0 {
		t.Fatalf("pointType/enablePush = (%d,%d), want preserve (7,0)", updatedRow.PointType, updatedRow.EnablePush)
	}
	if updatedRow.CreateUser != "app_test" || updatedRow.UpdateUser != "user_1" {
		t.Fatalf("users = (%q,%q), want (app_test,user_1)", updatedRow.CreateUser, updatedRow.UpdateUser)
	}

	// 跨批次验证 600 行批量 upsert。
	bulk := make([]PointImportRow, 0, 600)
	linkKey := "bulk-link"
	linkID := "hbulk"
	for i := 0; i < 600; i++ {
		bulk = append(bulk, PointImportRow{
			Station:      "S1",
			LinkKey:      linkKey,
			LinkID:       linkID,
			Coa:          1,
			Ioa:          i + 1,
			DeviceID:     "__unassigned__",
			BusinessType: "__unassigned__",
		})
	}
	created, updated, err = store.ImportPointMappings(ctx, bulk, "app_test", nil)
	if err != nil {
		t.Fatalf("ImportPointMappings bulk: %v", err)
	}
	if created != 600 || updated != 0 {
		t.Fatalf("bulk counts = (%d,%d), want (600,0)", created, updated)
	}
	var count int64
	if err := db.Model(&IecDevicePointMapping{}).Where("station = ?", "S1").Count(&count).Error; err != nil {
		t.Fatalf("count mappings: %v", err)
	}
	if count != 601 {
		t.Fatalf("mapping count = %d, want 601", count)
	}
}

func TestImportPointMappingsSkipsInvalidRows(t *testing.T) {
	db := newImportTestDB(t)
	ctx := context.Background()
	db.MustAutoMigrate(&IecBusinessType{})
	if err := db.Create(&IecBusinessType{Code: "telemetry", Name: "遥测", Enabled: 1}).Error; err != nil {
		t.Fatalf("create business type: %v", err)
	}
	deviceStore := NewIecDeviceStore(db)
	if _, _, err := deviceStore.ImportDevices(ctx, []DeviceImportRow{{Station: "S1", DeviceID: "D1", DeviceName: "设备1", DeptCode: "dept-1"}}, "app", nil); err != nil {
		t.Fatalf("import device: %v", err)
	}
	store := NewDevicePointMappingStore(db)
	seedImportLinks(t, db,
		IecLink{Station: "S1", LinkKey: "link-bad", LinkId: util.LinkIDFromKey("link-bad"), Host: "10.0.0.1", Port: 2404},
		IecLink{Station: "S1", LinkKey: "link-ok", LinkId: util.LinkIDFromKey("link-ok"), Host: "10.0.0.2", Port: 2404},
	)
	rows := []PointImportRow{
		{
			RowNumber: 2, RawValues: []string{"S1", "link-bad"}, Station: "S1", LinkKey: "link-bad",
			LinkID: util.LinkIDFromKey("link-bad"), Coa: 1, Ioa: 1,
			DeviceID: "D404", BusinessType: "telemetry",
		},
		{
			RowNumber: 3, RawValues: []string{"S1", "link-ok"}, Station: "S1", LinkKey: "link-ok",
			LinkID: util.LinkIDFromKey("link-ok"), Coa: 1, Ioa: 2,
			DeviceID: "D1", BusinessType: "telemetry",
		},
	}
	var issues []ImportIssue
	var progress []ImportProgress
	stats, err := store.ImportPointMappingsStream(ctx, "app", sliceImportSource(rows), ImportCallbacks{
		OnIssue: func(issue ImportIssue) error {
			issues = append(issues, issue)
			return nil
		},
		OnProgress: func(item ImportProgress) {
			progress = append(progress, item)
		},
	})
	if err != nil {
		t.Fatalf("ImportPointMappingsStream: %v", err)
	}
	if stats.Total != 2 || stats.Created != 1 || stats.Ignored != 1 {
		t.Fatalf("stats = %+v, want total=2 created=1 ignored=1", stats)
	}
	if len(issues) != 1 || issues[0].RowNumber != 2 || !strings.Contains(issues[0].Reason, "D404") || len(issues[0].Values) != 2 {
		t.Fatalf("issues = %+v", issues)
	}
	if len(progress) != 1 || progress[0].Ignored != 1 || progress[0].Total != 2 {
		t.Fatalf("progress = %+v", progress)
	}
	if _, err := store.FindOneByPointID(ctx, util.PointID(util.LinkIDFromKey("link-ok"), 1, 2)); err != nil {
		t.Fatalf("valid mapping not inserted: %v", err)
	}
	if _, err := store.FindOneByPointID(ctx, util.PointID(util.LinkIDFromKey("link-bad"), 1, 1)); err == nil {
		t.Fatal("invalid mapping should not be inserted")
	}
}

func TestImportPointMappingsIgnoresMissingAndMismatchedLinkRows(t *testing.T) {
	db := newImportTestDB(t)
	ctx := context.Background()
	seedImportLinks(t, db,
		IecLink{Station: "S1", LinkKey: "link-ok", LinkId: util.LinkIDFromKey("link-ok"), Host: "10.0.0.1", Port: 2404},
		IecLink{Station: "S2", LinkKey: "link-other", LinkId: util.LinkIDFromKey("link-other"), Host: "10.0.0.2", Port: 2404},
	)
	rows := []PointImportRow{
		{
			RowNumber: 2, RawValues: []string{"S1", "link-missing"},
			Station: "S1", LinkKey: "link-missing", LinkID: util.LinkIDFromKey("link-missing"),
			Coa: 1, Ioa: 1, DeviceID: "__unassigned__", BusinessType: "__unassigned__",
		},
		{
			RowNumber: 3, RawValues: []string{"S1", "link-other"},
			Station: "S1", LinkKey: "link-other", LinkID: util.LinkIDFromKey("link-other"),
			Coa: 1, Ioa: 2, DeviceID: "__unassigned__", BusinessType: "__unassigned__",
		},
		{
			RowNumber: 4, RawValues: []string{"S1", "link-ok"},
			Station: "S1", LinkKey: "link-ok", LinkID: util.LinkIDFromKey("link-ok"),
			Coa: 1, Ioa: 3, DeviceID: "__unassigned__", BusinessType: "__unassigned__",
		},
	}
	var issues []ImportIssue
	stats, err := NewDevicePointMappingStore(db).ImportPointMappingsStream(ctx, "app", sliceImportSource(rows), ImportCallbacks{
		OnIssue: func(issue ImportIssue) error {
			issues = append(issues, issue)
			return nil
		},
	})
	if err != nil {
		t.Fatalf("ImportPointMappingsStream: %v", err)
	}
	if stats.Total != 3 || stats.Created != 1 || stats.Ignored != 2 {
		t.Fatalf("stats = %+v, want total=3 created=1 ignored=2", stats)
	}
	if len(issues) != 2 {
		t.Fatalf("issues = %+v, want 2", issues)
	}
	if issues[0].RowNumber != 2 || !strings.Contains(issues[0].Reason, "不存在") {
		t.Fatalf("missing link issue = %+v", issues[0])
	}
	if issues[1].RowNumber != 3 || !strings.Contains(issues[1].Reason, "不一致") {
		t.Fatalf("mismatched link issue = %+v", issues[1])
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
	if err := store.UpdateProgress(ctx, pending.Id, ImportProgress{Total: 7, Created: 3, Updated: 1, Skipped: 1, Ignored: 2}); err != nil {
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
		ErrorFilePath: "iecscope/tmp/import-errors/20261221/task-error.xlsx",
	}); err != nil {
		t.Fatalf("Finish: %v", err)
	}
	// 已结束任务不再接受进度刷新，避免异步进度覆盖终态统计。
	if err := store.UpdateProgress(ctx, pending.Id, ImportProgress{Total: 99}); err != nil {
		t.Fatalf("UpdateProgress after finish: %v", err)
	}
	finished, err := store.FindOne(ctx, pending.Id)
	if err != nil {
		t.Fatalf("find finished: %v", err)
	}
	if finished.Status != ImportTaskStatusSucceeded || finished.FileUrl != "http://example.com/ledger.csv" ||
		finished.SourceFilePath.String != "app_1/ledger/20261221/ledger.csv" || !finished.SourceFilePath.Valid || finished.Total != 3 || finished.Ignored != 1 ||
		finished.ErrorFilePath.String != "iecscope/tmp/import-errors/20261221/task-error.xlsx" || !finished.ErrorFilePath.Valid || !finished.FinishedAt.Valid {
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

func TestImportPointMappingsStoresEmptyDeptCodeAsEmptyString(t *testing.T) {
	db := newImportTestDB(t)
	ctx := context.Background()
	store := NewDevicePointMappingStore(db)
	linkKey := "link-empty-dept"
	linkID := util.LinkIDFromKey(linkKey)
	seedImportLinks(t, db, IecLink{Station: "S1", LinkKey: linkKey, LinkId: linkID, Host: "10.0.0.1", Port: 2404})
	pointID := util.PointID(linkID, 1, 1)
	rows := []PointImportRow{{
		Station:      "S1",
		LinkKey:      linkKey,
		LinkID:       linkID,
		Coa:          1,
		Ioa:          1,
		PointID:      pointID,
		DeviceID:     util.Unassigned,
		BusinessType: util.Unassigned,
	}}
	if _, _, err := store.ImportPointMappings(ctx, rows, "app_test", nil); err != nil {
		t.Fatalf("ImportPointMappings: %v", err)
	}
	var deptCode sql.NullString
	if err := db.Raw("SELECT dept_code FROM iec_device_point_mapping WHERE point_id = ?", pointID).Scan(&deptCode).Error; err != nil {
		t.Fatalf("query dept_code: %v", err)
	}
	if !deptCode.Valid || deptCode.String != "" {
		t.Fatalf("dept_code = %+v, want valid empty string", deptCode)
	}

	// 更新为已有机构编码后再导入空值也应落空字符串而非 NULL。
	rows[0].DeptCode = "dept-1"
	if _, _, err := store.ImportPointMappings(ctx, rows, "app_test", nil); err != nil {
		t.Fatalf("ImportPointMappings set dept: %v", err)
	}
	rows[0].DeptCode = ""
	if _, _, err := store.ImportPointMappings(ctx, rows, "app_test", nil); err != nil {
		t.Fatalf("ImportPointMappings clear dept: %v", err)
	}
	deptCode = sql.NullString{}
	if err := db.Raw("SELECT dept_code FROM iec_device_point_mapping WHERE point_id = ?", pointID).Scan(&deptCode).Error; err != nil {
		t.Fatalf("query dept_code after update: %v", err)
	}
	if !deptCode.Valid || deptCode.String != "" {
		t.Fatalf("dept_code after update = %+v, want valid empty string", deptCode)
	}
}
