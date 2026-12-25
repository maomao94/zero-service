package model

import (
	"context"
	"fmt"
	"testing"

	"zero-service/common/gormx"
	"zero-service/common/iec104/util"
)

func newIecDeviceTestDB(t *testing.T) *gormx.DB {
	t.Helper()
	dsn := "file:" + t.TempDir() + "/device.db?_loc=auto&parseTime=true"
	db := gormx.MustOpenWithConf(gormx.Config{DataSource: dsn})
	db.MustAutoMigrate(&IecDevice{}, &IecDevicePointMapping{}, &IecLink{})
	t.Cleanup(func() {
		if sqlDB, err := db.DB.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	return db
}

func TestIecDeviceAssociation(t *testing.T) {
	db := newIecDeviceTestDB(t)
	ctx := context.Background()

	if err := db.WithContext(ctx).Create(&IecDevice{
		Station:    "S1",
		DeviceId:   "D1",
		DeviceName: "设备1",
		DeptCode:   "dept-1",
	}).Error; err != nil {
		t.Fatalf("create device: %v", err)
	}

	pointID := util.PointID(util.LinkIDFromKey("link-1"), 1, 1)
	if err := db.WithContext(ctx).Create(&IecDevicePointMapping{
		Station:  "S1",
		LinkKey:  "link-1",
		Coa:      1,
		Ioa:      1,
		PointId:  pointID,
		DeviceId: "D1",
	}).Error; err != nil {
		t.Fatalf("create mapping: %v", err)
	}

	mapping, err := NewDevicePointMappingStore(db).FindOneByPointID(ctx, pointID)
	if err != nil {
		t.Fatalf("FindOneByPointID: %v", err)
	}
	if mapping.Device == nil || mapping.Device.DeviceName != "设备1" {
		t.Fatalf("Device = %+v, want 设备1", mapping.Device)
	}
	if pm := mapping.ToPointMapping(); pm.DeviceName != "设备1" {
		t.Fatalf("ToPointMapping.DeviceName = %q, want 设备1", pm.DeviceName)
	}
}

func TestIecDeviceRejectsInvalidTopicSegments(t *testing.T) {
	db := newIecDeviceTestDB(t)
	ctx := context.Background()

	for _, device := range []*IecDevice{
		{Station: "S1#", DeviceId: "D1", DeviceName: "设备1"},
		{Station: "S 1", DeviceId: "D1", DeviceName: "设备1"},
		{Station: "S1", DeviceId: "D1#", DeviceName: "设备1"},
		{Station: "S1", DeviceId: "D/1", DeviceName: "设备1"},
		{Station: "S1", DeviceId: "D 1", DeviceName: "设备1"},
	} {
		if err := db.WithContext(ctx).Create(device).Error; err == nil {
			t.Fatalf("Create(%+v) error = nil, want validation error", device)
		}
	}
}

func TestIecDeviceListDevices(t *testing.T) {
	db := newIecDeviceTestDB(t)
	ctx := context.Background()

	devices := []IecDevice{
		{Station: "S1", DeviceId: "D1", DeviceName: "设备1", DeviceType: "一次设备", DeptCode: "dept-1"},
		{Station: "S1", DeviceId: "D2", DeviceName: "设备2", DeptCode: "dept-2"},
	}
	if err := db.WithContext(ctx).Create(&devices).Error; err != nil {
		t.Fatalf("create devices: %v", err)
	}
	linkID1 := util.LinkIDFromKey("link-1")
	linkID2 := util.LinkIDFromKey("link-2")
	pointID1 := util.PointID(linkID1, 1, 1)
	mappings := []IecDevicePointMapping{
		{Station: "S1", LinkKey: "link-1", Coa: 1, Ioa: 1, DeviceId: "D1"},
		{Station: "S1", LinkKey: "link-1", Coa: 1, Ioa: 2, DeviceId: "D1"},
		{Station: "S1", LinkKey: "link-2", Coa: 1, Ioa: 3, DeviceId: "D2"},
	}
	if err := db.WithContext(ctx).Create(&mappings).Error; err != nil {
		t.Fatalf("create mappings: %v", err)
	}

	store := NewIecDeviceStore(db)
	options, _, err := store.ListDevices(ctx, "", "S1", "", nil, nil, nil, "", 1, 10)
	if err != nil {
		t.Fatalf("ListDevices: %v", err)
	}
	if len(options) != 2 {
		t.Fatalf("options = %d, want 2", len(options))
	}
	byID := make(map[string]DeviceOption, len(options))
	for _, option := range options {
		byID[option.DeviceId] = option
	}
	if byID["D1"].DeviceName != "设备1" || byID["D1"].PointCount != 2 || byID["D1"].Station != "S1" {
		t.Fatalf("D1 = %+v, want 设备1/2/S1", byID["D1"])
	}
	if byID["D2"].PointCount != 1 {
		t.Fatalf("D2 point_count = %d, want 1", byID["D2"].PointCount)
	}

	// 设备过滤：按设备 ID 多选。
	options, _, err = store.ListDevices(ctx, "", "S1", "", []string{"D1"}, nil, nil, "", 1, 10)
	if err != nil {
		t.Fatalf("ListDevices by device: %v", err)
	}
	if len(options) != 1 || options[0].DeviceId != "D1" {
		t.Fatalf("ListDevices by device = %+v, want D1", options)
	}

	// 点位过滤：只返回包含该点位的设备。
	options, _, err = store.ListDevices(ctx, "", "S1", "", nil, nil, []string{pointID1}, "", 1, 10)
	if err != nil {
		t.Fatalf("ListDevices by point: %v", err)
	}
	if len(options) != 1 || options[0].DeviceId != "D1" {
		t.Fatalf("ListDevices by point = %+v, want D1", options)
	}

	// 链路过滤：多选链路。
	options, _, err = store.ListDevices(ctx, "", "S1", "", nil, []string{linkID2}, nil, "", 1, 10)
	if err != nil {
		t.Fatalf("ListDevices by link: %v", err)
	}
	if len(options) != 1 || options[0].DeviceId != "D2" {
		t.Fatalf("ListDevices by link = %+v, want D2", options)
	}

	// 关联点位已软删除时，EXISTS 子查询应自动带上 is_deleted = 0，过滤结果为空。
	if err := db.WithContext(ctx).Delete(&mappings[2]).Error; err != nil {
		t.Fatalf("soft delete mapping: %v", err)
	}
	options, _, err = store.ListDevices(ctx, "", "S1", "", nil, []string{linkID2}, nil, "", 1, 10)
	if err != nil {
		t.Fatalf("ListDevices after soft delete: %v", err)
	}
	if len(options) != 0 {
		t.Fatalf("ListDevices after soft delete = %+v, want empty", options)
	}
}

func TestIecDeviceMaintenance(t *testing.T) {
	db := newIecDeviceTestDB(t)
	ctx := context.Background()
	store := NewIecDeviceStore(db)

	device, err := store.Create(ctx, &IecDevice{
		Station: "S1", DeviceId: "D1", DeviceName: "设备1", DeptCode: "dept-1",
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if _, err := store.Create(ctx, &IecDevice{Station: "S1", DeviceId: "D1"}); err == nil {
		t.Fatal("duplicate create should fail")
	}

	updated, err := store.Update(ctx, device.Id, "设备1-改", "一次设备", "dept-2", "op-1")
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if updated.DeviceName != "设备1-改" || updated.DeviceType != "一次设备" || updated.DeptCode != "dept-2" || updated.UpdateUser != "op-1" {
		t.Fatalf("updated = %+v", updated)
	}

	if err := db.WithContext(ctx).Create(&IecDevicePointMapping{
		Station: "S1", LinkKey: "link-1", Coa: 1, Ioa: 1, DeviceId: "D1",
	}).Error; err != nil {
		t.Fatalf("create mapping: %v", err)
	}
	if _, err := store.Delete(ctx, device.Id, "op-1"); err == nil {
		t.Fatal("delete with points should fail")
	}

	records, total, err := store.PageList(ctx, DeviceListFilter{Station: "S1"}, 1, 10)
	if err != nil {
		t.Fatalf("PageList: %v", err)
	}
	if total != 1 || len(records) != 1 || records[0].PointCount != 1 {
		t.Fatalf("PageList total=%d records=%+v", total, records)
	}
}

func TestFindByKeysChunksDeviceIDs(t *testing.T) {
	db := newIecDeviceTestDB(t)
	ctx := context.Background()

	total := deviceIDsQueryChunk + 1
	devices := make([]IecDevice, 0, total)
	for i := 0; i < total; i++ {
		devices = append(devices, IecDevice{
			Station:    "S1",
			DeviceId:   fmt.Sprintf("D%03d", i+1),
			DeviceName: fmt.Sprintf("设备%d", i+1),
		})
	}
	if err := db.WithContext(ctx).Create(&devices).Error; err != nil {
		t.Fatalf("create devices: %v", err)
	}

	keys := make([]DeviceKey, 0, total+1)
	keys = append(keys, DeviceKey{Station: "S1", DeviceId: ""})
	for i := range devices {
		keys = append(keys, DeviceKey{Station: "S1", DeviceId: devices[i].DeviceId})
	}

	got, err := NewIecDeviceStore(db).FindByKeys(ctx, keys)
	if err != nil {
		t.Fatalf("FindByKeys: %v", err)
	}
	if len(got) != total {
		t.Fatalf("FindByKeys size = %d, want %d", len(got), total)
	}
	for i := range devices {
		key := DeviceKey{Station: "S1", DeviceId: devices[i].DeviceId}
		if got[key].DeviceName != devices[i].DeviceName {
			t.Fatalf("%v = %+v, want %s", key, got[key], devices[i].DeviceName)
		}
	}
}

func TestFindByKeysAcrossStations(t *testing.T) {
	db := newIecDeviceTestDB(t)
	ctx := context.Background()

	devices := []IecDevice{
		{Station: "S1", DeviceId: "D1", DeviceName: "S1设备1"},
		{Station: "S2", DeviceId: "D1", DeviceName: "S2设备1"},
		{Station: "S2", DeviceId: "D2", DeviceName: "S2设备2"},
	}
	if err := db.WithContext(ctx).Create(&devices).Error; err != nil {
		t.Fatalf("create devices: %v", err)
	}

	got, err := NewIecDeviceStore(db).FindByKeys(ctx, []DeviceKey{
		{Station: "S1", DeviceId: "D1"},
		{Station: "S2", DeviceId: "D1"},
		{Station: "S2", DeviceId: "D2"},
		{Station: "S3", DeviceId: "D1"},
	})
	if err != nil {
		t.Fatalf("FindByKeys: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("FindByKeys size = %d, want 3", len(got))
	}
	for _, device := range devices {
		key := DeviceKey{Station: device.Station, DeviceId: device.DeviceId}
		if got[key].DeviceName != device.DeviceName {
			t.Fatalf("%v = %+v, want %s", key, got[key], device.DeviceName)
		}
	}
}

func TestIecDeviceTypeFilterAndValidation(t *testing.T) {
	db := newIecDeviceTestDB(t)
	ctx := context.Background()
	store := NewIecDeviceStore(db)
	devices := []IecDevice{
		{Station: "S1", DeviceId: "D1", DeviceName: "设备1", DeviceType: "一次设备"},
		{Station: "S1", DeviceId: "D2", DeviceName: "设备2", DeviceType: "传感器"},
	}
	if err := db.WithContext(ctx).Create(&devices).Error; err != nil {
		t.Fatalf("create devices: %v", err)
	}
	options, total, err := store.ListDevices(ctx, "", "S1", "一次设备", nil, nil, nil, "", 1, 10)
	if err != nil || total != 1 || len(options) != 1 || options[0].DeviceId != "D1" || options[0].DeviceType != "一次设备" {
		t.Fatalf("ListDevices by device_type = (%+v, %d, %v), want D1", options, total, err)
	}
	if _, err := store.Create(ctx, &IecDevice{Station: "S1", DeviceId: "D3", DeviceName: "坏类型", DeviceType: "bad\x01type"}); err == nil {
		t.Fatal("create with control char device_type should fail")
	}
}
