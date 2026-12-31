package importer

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"testing"

	"zero-service/common/gormx"
	"zero-service/common/iec104/util"
	"zero-service/common/importx"
	"zero-service/model"

	"gorm.io/gorm"
)

func seedImportLinks(t *testing.T, db *gormx.DB, links ...model.IecLink) {
	t.Helper()
	for i := range links {
		if err := db.WithContext(context.Background()).Create(&links[i]).Error; err != nil {
			t.Fatalf("seed link %s: %v", links[i].LinkKey, err)
		}
	}
}

func mustDeviceID(t *testing.T, db *gormx.DB, station, deviceID string) string {
	t.Helper()
	var device model.IecDevice
	if err := db.Where("station = ? AND device_id = ?", station, deviceID).First(&device).Error; err != nil {
		t.Fatalf("query device %s/%s: %v", station, deviceID, err)
	}
	return device.Id
}

func utilPointID(t *testing.T, linkID string, coa, ioa int) string {
	t.Helper()
	id := util.PointID(linkID, uint32(coa), int64(ioa))
	if id == "" {
		t.Fatalf("derive point id failed linkID=%s coa=%d ioa=%d", linkID, coa, ioa)
	}
	return id
}

func TestImportDevicesCreatesUpdatesAndRestores(t *testing.T) {
	db := newImporterTestDB(t)
	ctx := context.Background()
	store := newImportStore(db)
	queryStore := model.NewIecDeviceStore(db)

	created, updated, err := store.importDevices(ctx, []DeviceImportRow{
		{Station: "S1", DeviceID: "D1", DeviceName: "设备1", DeptCode: "dept-1"},
		{Station: "S1", DeviceID: "D2", DeviceName: "设备2", DeptCode: "dept-2"},
	}, "app_test", nil)
	if err != nil {
		t.Fatalf("ImportDevices initial: %v", err)
	}
	if created != 2 || updated != 0 {
		t.Fatalf("initial counts = (%d,%d), want (2,0)", created, updated)
	}
	device, err := queryStore.FindOneByID(ctx, mustDeviceID(t, db, "S1", "D1"))
	if err != nil {
		t.Fatalf("find device: %v", err)
	}
	if device.DeviceName != "设备1" || device.DeptCode != "dept-1" || device.CreateUser != "app_test" || device.UpdateUser != "app_test" {
		t.Fatalf("device = %+v", device)
	}

	// 软删除后再次导入应恢复，并按唯一键计入更新。
	if err := db.WithContext(ctx).Delete(&model.IecDevice{LegacyStringBaseModel: gormx.LegacyStringBaseModel{LegacyStringIDMixin: gormx.LegacyStringIDMixin{Id: device.Id}}}).Error; err != nil {
		t.Fatalf("soft delete device: %v", err)
	}
	created, updated, err = store.importDevices(ctx, []DeviceImportRow{
		{Station: "S1", DeviceID: "D1", DeviceName: "设备1-新", DeptCode: "dept-9"},
		{Station: "S2", DeviceID: "D1", DeviceName: "跨站同名", DeptCode: "dept-2"},
	}, "user_1", nil)
	if err != nil {
		t.Fatalf("ImportDevices upsert: %v", err)
	}
	if created != 1 || updated != 1 {
		t.Fatalf("upsert counts = (%d,%d), want (1,1)", created, updated)
	}
	restored, err := queryStore.FindOneByID(ctx, device.Id)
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

	// 更新已有设备时同步变更机构编码。
	created, updated, err = store.importDevices(ctx, []DeviceImportRow{
		{Station: "S1", DeviceID: "D1", DeviceName: "设备1-变更机构", DeptCode: "dept-3"},
	}, "user_2", nil)
	if err != nil {
		t.Fatalf("ImportDevices change dept: %v", err)
	}
	if created != 0 || updated != 1 {
		t.Fatalf("change dept counts = (%d,%d), want (0,1)", created, updated)
	}
	changed, err := queryStore.FindOneByID(ctx, device.Id)
	if err != nil {
		t.Fatalf("find changed device: %v", err)
	}
	if changed.DeviceName != "设备1-变更机构" || changed.DeptCode != "dept-3" || changed.UpdateUser != "user_2" {
		t.Fatalf("changed device = %+v", changed)
	}
}

func TestImportDevicesRollsBackAndWrapsSourceError(t *testing.T) {
	db := newImporterTestDB(t)
	ctx := context.Background()
	store := newImportStore(db)

	_, err := store.importDevicesStream(ctx, "app_test", func(emit func(DeviceImportRow) error, reject func(importx.Issue) error) error {
		for i := 0; i < 2; i++ {
			if emitErr := emit(DeviceImportRow{
				Station: "S1", DeviceID: "D" + string(rune('1'+i)), DeviceName: "设备", DeptCode: "dept-1",
			}); emitErr != nil {
				return emitErr
			}
		}
		return errors.New("第 4 行：设备名称不能为空")
	}, importx.Callbacks{})
	if err == nil {
		t.Fatal("importDevicesStream error = nil, want validation error")
	}
	var validationErr *importx.ValidationError
	if !errors.As(err, &validationErr) || !strings.Contains(validationErr.Message, "第 4 行") {
		t.Fatalf("err = %v, want importx.ValidationError", err)
	}
	var count int64
	if err := db.Model(&model.IecDevice{}).Where("station = ?", "S1").Count(&count).Error; err != nil {
		t.Fatalf("count devices: %v", err)
	}
	if count != 0 {
		t.Fatalf("device count = %d, want 0 after rollback", count)
	}
}

func TestImportDevicesBatchCommitKeepsPriorBatchesAndStats(t *testing.T) {
	db := newImporterTestDB(t)
	ctx := context.Background()
	store := newImportStore(db)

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

	var progressList []importx.Progress
	stats, err := store.importDevicesStream(ctx, "app_test", func(emit func(DeviceImportRow) error, reject func(importx.Issue) error) error {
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
		return reject(importx.Issue{RowNumber: 1002, Reason: "模拟非法行"})
	}, importx.Callbacks{
		OnIssue: func(importx.Issue) error { return nil },
		OnProgress: func(progress importx.Progress) {
			progressList = append(progressList, progress)
		},
	})
	if err == nil || !strings.Contains(err.Error(), "模拟第二批写入失败") {
		t.Fatalf("err = %v, want second batch error", err)
	}
	if stats.Created != 500 || stats.Updated != 0 || stats.Ignored != 0 || stats.Skipped != 0 || stats.Total != 500 {
		t.Fatalf("stats = %+v, want only first committed batch stats", stats)
	}
	if len(progressList) != 1 || progressList[0] != (importx.Progress{Total: 500, Created: 500}) {
		t.Fatalf("progress = %+v, want one committed batch progress", progressList)
	}
	var count int64
	if err := db.Model(&model.IecDevice{}).Where("station = ?", "S1").Count(&count).Error; err != nil {
		t.Fatalf("count devices: %v", err)
	}
	if count != 500 {
		t.Fatalf("device count = %d, want 500 from committed first batch", count)
	}
}

func TestImportDevicesPreservesCommittedStatsOnSourceError(t *testing.T) {
	db := newImporterTestDB(t)
	ctx := context.Background()
	store := newImportStore(db)

	stats, err := store.importDevicesStream(ctx, "app_test", func(emit func(DeviceImportRow) error, reject func(importx.Issue) error) error {
		for i := 0; i < 500; i++ {
			if emitErr := emit(DeviceImportRow{Station: "S1", DeviceID: fmt.Sprintf("D%04d", i), DeviceName: "设备", DeptCode: "dept-1"}); emitErr != nil {
				return emitErr
			}
		}
		return errors.New("第 502 行：设备名称不能为空")
	}, importx.Callbacks{})
	if err == nil {
		t.Fatal("importDevicesStream error = nil, want validation error")
	}
	var validationErr *importx.ValidationError
	if !errors.As(err, &validationErr) {
		t.Fatalf("err = %v, want importx.ValidationError", err)
	}
	if stats.Created != 500 || stats.Total != 500 {
		t.Fatalf("stats = %+v, want committed first batch stats", stats)
	}
	var count int64
	if err := db.Model(&model.IecDevice{}).Where("station = ?", "S1").Count(&count).Error; err != nil {
		t.Fatalf("count devices: %v", err)
	}
	if count != 500 {
		t.Fatalf("device count = %d, want 500 from committed first batch", count)
	}
}

func TestImportDevicesReportsProgressPerBatch(t *testing.T) {
	db := newImporterTestDB(t)
	ctx := context.Background()
	store := newImportStore(db)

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

	var progressList []importx.Progress
	stats, err := store.importDevicesStream(ctx, "app_test", importx.SourceFromSlice(rows), importx.Callbacks{
		OnProgress: func(progress importx.Progress) {
			progressList = append(progressList, progress)
		},
	})
	if err != nil {
		t.Fatalf("importDevicesStream: %v", err)
	}
	if stats.Created != 500 || stats.Updated != 0 || stats.Skipped != 1 || stats.Ignored != 0 || stats.Total != 501 {
		t.Fatalf("stats = %+v, want created=500 skipped=1 total=501", stats)
	}
	want := []importx.Progress{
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
	var first model.IecDevice
	if err := db.Where("station = ? AND device_id = ?", "S1", "D000").First(&first).Error; err != nil || first.DeviceName != "最终名称" {
		t.Fatalf("D000 = %+v, err=%v", first, err)
	}
}

// 设备预查必须按场站分组走 (station, device_id) 索引，查询次数不能随批次内业务键数量线性膨胀。
func TestImportDevicesLookupQueryCountStable(t *testing.T) {
	db := newImporterTestDB(t)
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
	stats, err := newImportStore(db).importDevicesStream(ctx, "app_test", importx.SourceFromSlice(rows), importx.Callbacks{})
	if err != nil {
		t.Fatalf("importDevicesStream: %v", err)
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
	db := newImporterTestDB(t)
	ctx := context.Background()
	seedImportLinks(t, db, model.IecLink{Station: "S1", LinkKey: "link-1", LinkId: "h1", Host: "10.0.0.1", Port: 2404})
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
	stats, err := newImportStore(db).importPointMappingsStream(ctx, "app_test", importx.SourceFromSlice(rows), importx.Callbacks{})
	if err != nil {
		t.Fatalf("importPointMappingsStream: %v", err)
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
	db := newImporterTestDB(t)
	ctx := context.Background()
	deviceStore := newImportStore(db)
	if _, _, err := deviceStore.importDevices(ctx, []DeviceImportRow{
		{Station: "S1", DeviceID: "D1", DeviceName: "旧设备1", DeptCode: "dept-1"},
		{Station: "S1", DeviceID: "D2", DeviceName: "旧设备2", DeptCode: "dept-1"},
		{Station: "S2", DeviceID: "D1", DeviceName: "旧设备3", DeptCode: "dept-2"},
	}, "seed", nil); err != nil {
		t.Fatalf("seed devices: %v", err)
	}
	stats, err := deviceStore.importDevicesStream(ctx, "app_test", importx.SourceFromSlice([]DeviceImportRow{
		{Station: "S1", DeviceID: "D1", DeviceName: "更新设备1", DeptCode: "dept-1"},
		{Station: "S2", DeviceID: "D1", DeviceName: "更新设备3", DeptCode: "dept-2"},
		{Station: "S2", DeviceID: "D2", DeviceName: "新增设备2", DeptCode: "dept-2"},
		{Station: "S3", DeviceID: "D2", DeviceName: "新增设备4", DeptCode: "dept-3"},
	}), importx.Callbacks{})
	if err != nil {
		t.Fatalf("device import: %v", err)
	}
	if stats.Created != 2 || stats.Updated != 2 {
		t.Fatalf("device stats = %+v, want created=2 updated=2", stats)
	}

	mappingStore := newImportStore(db)
	queryMappingStore := model.NewDevicePointMappingStore(db)
	linkA, linkB := util.LinkIDFromKey("link-a"), util.LinkIDFromKey("link-b")
	seedImportLinks(t, db,
		model.IecLink{Station: "S1", LinkKey: "link-a", LinkId: linkA, Host: "10.0.0.1", Port: 2404},
		model.IecLink{Station: "S1", LinkKey: "link-b", LinkId: linkB, Host: "10.0.0.2", Port: 2404},
	)
	seedPoints := []PointImportRow{
		{Station: "S1", LinkKey: "link-a", LinkID: linkA, Coa: 1, Ioa: 1, DeviceID: "__unassigned__", BusinessType: "__unassigned__", PointName: "旧点位A1"},
		{Station: "S1", LinkKey: "link-a", LinkID: linkA, Coa: 2, Ioa: 1, DeviceID: "__unassigned__", BusinessType: "__unassigned__", PointName: "旧点位A2"},
		{Station: "S1", LinkKey: "link-b", LinkID: linkB, Coa: 1, Ioa: 1, DeviceID: "__unassigned__", BusinessType: "__unassigned__", PointName: "旧点位B1"},
	}
	if _, _, err := mappingStore.importPointMappings(ctx, seedPoints, "seed", nil); err != nil {
		t.Fatalf("seed points: %v", err)
	}
	pointStats, err := mappingStore.importPointMappingsStream(ctx, "app_test", importx.SourceFromSlice([]PointImportRow{
		{Station: "S1", LinkKey: "link-a", LinkID: linkA, Coa: 1, Ioa: 1, DeviceID: "__unassigned__", BusinessType: "__unassigned__", PointName: "新点位A1"},
		{Station: "S1", LinkKey: "link-a", LinkID: linkA, Coa: 2, Ioa: 1, DeviceID: "__unassigned__", BusinessType: "__unassigned__", PointName: "新点位A2"},
		{Station: "S1", LinkKey: "link-b", LinkID: linkB, Coa: 1, Ioa: 1, DeviceID: "__unassigned__", BusinessType: "__unassigned__", PointName: "新点位B1"},
		{Station: "S1", LinkKey: "link-b", LinkID: linkB, Coa: 1, Ioa: 2, DeviceID: "__unassigned__", BusinessType: "__unassigned__", PointName: "新增点位B2"},
	}), importx.Callbacks{})
	if err != nil {
		t.Fatalf("point import: %v", err)
	}
	if pointStats.Created != 1 || pointStats.Updated != 3 {
		t.Fatalf("point stats = %+v, want created=1 updated=3", pointStats)
	}
	updated, err := queryMappingStore.FindOneByPointID(ctx, utilPointID(t, linkA, 2, 1))
	if err != nil || updated.PointName.String != "新点位A2" {
		t.Fatalf("updated point = %+v, err=%v", updated, err)
	}
}

func TestImportPointMappingsUpsertPreserveAndBulk(t *testing.T) {
	db := newImporterTestDB(t)
	ctx := context.Background()
	store := newImportStore(db)
	queryStore := model.NewDevicePointMappingStore(db)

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
		model.IecLink{Station: "S1", LinkKey: "link-1", LinkId: rows[0].LinkID, Host: "10.0.0.1", Port: 2404},
		model.IecLink{Station: "S1", LinkKey: "bulk-link", LinkId: "hbulk", Host: "10.0.0.3", Port: 2404},
	)
	created, updated, err := store.importPointMappings(ctx, rows, "app_test", nil)
	if err != nil {
		t.Fatalf("ImportPointMappings initial: %v", err)
	}
	if created != 1 || updated != 0 {
		t.Fatalf("initial counts = (%d,%d), want (1,0)", created, updated)
	}
	first, err := queryStore.FindOneByPointID(ctx, utilPointID(t, rows[0].LinkID, 1, 1))
	if err != nil {
		t.Fatalf("find mapping: %v", err)
	}
	if first.PointType != 7 || first.EnablePush != 0 || first.PointName.String != "点位1" || first.Ext1.String != "alarm" {
		t.Fatalf("first mapping = %+v", first)
	}

	// 未填写 pointType / enablePush 时保留数据库原值。
	created, updated, err = store.importPointMappings(ctx, []PointImportRow{{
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
	updatedRow, err := queryStore.FindOneByPointID(ctx, utilPointID(t, rows[0].LinkID, 1, 1))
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
	created, updated, err = store.importPointMappings(ctx, bulk, "app_test", nil)
	if err != nil {
		t.Fatalf("ImportPointMappings bulk: %v", err)
	}
	if created != 600 || updated != 0 {
		t.Fatalf("bulk counts = (%d,%d), want (600,0)", created, updated)
	}
	var count int64
	if err := db.Model(&model.IecDevicePointMapping{}).Where("station = ?", "S1").Count(&count).Error; err != nil {
		t.Fatalf("count mappings: %v", err)
	}
	if count != 601 {
		t.Fatalf("mapping count = %d, want 601", count)
	}
}

func TestImportPointMappingsSkipsInvalidRows(t *testing.T) {
	db := newImporterTestDB(t)
	ctx := context.Background()
	db.MustAutoMigrate(&model.IecBusinessType{})
	if err := db.Create(&model.IecBusinessType{Code: "telemetry", Name: "遥测", Enabled: 1}).Error; err != nil {
		t.Fatalf("create business type: %v", err)
	}
	deviceStore := newImportStore(db)
	if _, _, err := deviceStore.importDevices(ctx, []DeviceImportRow{{Station: "S1", DeviceID: "D1", DeviceName: "设备1", DeptCode: "dept-1"}}, "app", nil); err != nil {
		t.Fatalf("import device: %v", err)
	}
	store := newImportStore(db)
	queryStore := model.NewDevicePointMappingStore(db)
	seedImportLinks(t, db,
		model.IecLink{Station: "S1", LinkKey: "link-bad", LinkId: util.LinkIDFromKey("link-bad"), Host: "10.0.0.1", Port: 2404},
		model.IecLink{Station: "S1", LinkKey: "link-ok", LinkId: util.LinkIDFromKey("link-ok"), Host: "10.0.0.2", Port: 2404},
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
	var issues []importx.Issue
	var progress []importx.Progress
	stats, err := store.importPointMappingsStream(ctx, "app", importx.SourceFromSlice(rows), importx.Callbacks{
		OnIssue: func(issue importx.Issue) error {
			issues = append(issues, issue)
			return nil
		},
		OnProgress: func(item importx.Progress) {
			progress = append(progress, item)
		},
	})
	if err != nil {
		t.Fatalf("importPointMappingsStream: %v", err)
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
	if _, err := queryStore.FindOneByPointID(ctx, util.PointID(util.LinkIDFromKey("link-ok"), 1, 2)); err != nil {
		t.Fatalf("valid mapping not inserted: %v", err)
	}
	if _, err := queryStore.FindOneByPointID(ctx, util.PointID(util.LinkIDFromKey("link-bad"), 1, 1)); err == nil {
		t.Fatal("invalid mapping should not be inserted")
	}
}

func TestImportPointMappingsIgnoresMissingAndMismatchedLinkRows(t *testing.T) {
	db := newImporterTestDB(t)
	ctx := context.Background()
	seedImportLinks(t, db,
		model.IecLink{Station: "S1", LinkKey: "link-ok", LinkId: util.LinkIDFromKey("link-ok"), Host: "10.0.0.1", Port: 2404},
		model.IecLink{Station: "S2", LinkKey: "link-other", LinkId: util.LinkIDFromKey("link-other"), Host: "10.0.0.2", Port: 2404},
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
	var issues []importx.Issue
	stats, err := newImportStore(db).importPointMappingsStream(ctx, "app", importx.SourceFromSlice(rows), importx.Callbacks{
		OnIssue: func(issue importx.Issue) error {
			issues = append(issues, issue)
			return nil
		},
	})
	if err != nil {
		t.Fatalf("importPointMappingsStream: %v", err)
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

func TestImportPointMappingsStoresEmptyDeptCodeAsEmptyString(t *testing.T) {
	db := newImporterTestDB(t)
	ctx := context.Background()
	store := newImportStore(db)
	linkKey := "link-empty-dept"
	linkID := util.LinkIDFromKey(linkKey)
	seedImportLinks(t, db, model.IecLink{Station: "S1", LinkKey: linkKey, LinkId: linkID, Host: "10.0.0.1", Port: 2404})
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
	if _, _, err := store.importPointMappings(ctx, rows, "app_test", nil); err != nil {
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
	if _, _, err := store.importPointMappings(ctx, rows, "app_test", nil); err != nil {
		t.Fatalf("ImportPointMappings set dept: %v", err)
	}
	rows[0].DeptCode = ""
	if _, _, err := store.importPointMappings(ctx, rows, "app_test", nil); err != nil {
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
