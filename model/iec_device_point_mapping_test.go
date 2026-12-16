package model

import (
	"context"
	"fmt"
	"testing"
	"time"

	"zero-service/common/gormx"
	"zero-service/common/iec104/util"
)

func newPointMappingTestStore(t *testing.T) *DevicePointMappingStore {
	t.Helper()
	dsn := "file:" + t.TempDir() + "/mapping.db?_loc=auto&parseTime=true"
	db := gormx.MustOpenWithConf(gormx.Config{DataSource: dsn})
	db.MustAutoMigrate(&IecDevice{}, &IecDevicePointMapping{})
	t.Cleanup(func() {
		if sqlDB, err := db.DB.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	return NewDevicePointMappingStore(db)
}

func TestCreatePmFillsAssignmentDefaults(t *testing.T) {
	store := newPointMappingTestStore(t)
	ctx := context.Background()

	mapping, err := store.CreatePm(ctx, PointMappingSeed{
		Station: "station-1",
		LinkKey: "link-1",
		Coa:     1,
		Ioa:     100,
	})
	if err != nil {
		t.Fatalf("CreatePm error = %v", err)
	}
	if mapping.DeviceId != util.Unassigned {
		t.Fatalf("DeviceId = %q, want %q", mapping.DeviceId, util.Unassigned)
	}
	if mapping.BusinessType != util.Unassigned {
		t.Fatalf("BusinessType = %q, want %q", mapping.BusinessType, util.Unassigned)
	}

	var got IecDevicePointMapping
	if err := store.db.WithContext(ctx).Where("id = ?", mapping.Id).First(&got).Error; err != nil {
		t.Fatalf("find mapping error = %v", err)
	}
	if got.DeviceId != util.Unassigned || got.BusinessType != util.Unassigned {
		t.Fatalf("persisted defaults = (%q, %q), want (%q, %q)",
			got.DeviceId, got.BusinessType, util.Unassigned, util.Unassigned)
	}
}

func TestToPointMappingFillsAssignmentDefaults(t *testing.T) {
	pm := (&IecDevicePointMapping{}).ToPointMapping()
	if pm.DeviceId != util.Unassigned || pm.BusinessType != util.Unassigned {
		t.Fatalf("point mapping defaults = (%q, %q), want (%q, %q)",
			pm.DeviceId, pm.BusinessType, util.Unassigned, util.Unassigned)
	}
}

func TestUpdatePointMappingExtFields(t *testing.T) {
	store := newPointMappingTestStore(t)
	ctx := context.Background()

	mapping, err := store.Create(ctx, &IecDevicePointMapping{
		Station: "station-1", LinkKey: "link-1", Coa: 1, Ioa: 1,
	})
	if err != nil {
		t.Fatalf("create mapping error = %v", err)
	}

	updated, err := store.Update(ctx, mapping.Id, map[string]interface{}{
		"ext_1": "alarm", "ext_2": "b", "ext_3": "c", "ext_4": "d", "ext_5": "e",
	})
	if err != nil {
		t.Fatalf("Update ext fields error = %v", err)
	}
	if updated.Ext1.String != "alarm" || updated.Ext2.String != "b" ||
		updated.Ext3.String != "c" || updated.Ext4.String != "d" || updated.Ext5.String != "e" {
		t.Fatalf("updated ext fields = (%q,%q,%q,%q,%q)",
			updated.Ext1.String, updated.Ext2.String, updated.Ext3.String, updated.Ext4.String, updated.Ext5.String)
	}

	var got IecDevicePointMapping
	if err := store.db.WithContext(ctx).Where("id = ?", mapping.Id).First(&got).Error; err != nil {
		t.Fatalf("find mapping error = %v", err)
	}
	if got.Ext1.String != "alarm" || got.Ext5.String != "e" {
		t.Fatalf("persisted ext fields = (%q,%q)", got.Ext1.String, got.Ext5.String)
	}

	// 非列名的 ext1 不在白名单内，应被忽略而不是抛 SQL 错误
	unchanged, err := store.Update(ctx, mapping.Id, map[string]interface{}{"ext1": "bad"})
	if err != nil {
		t.Fatalf("Update with ext1 error = %v", err)
	}
	if unchanged.Ext1.String != "alarm" {
		t.Fatalf("Ext1 = %q after ignored ext1 update, want alarm", unchanged.Ext1.String)
	}
}

func TestRemoveCacheInvalidatesPrefixedKey(t *testing.T) {
	store := newPointMappingTestStore(t)
	ctx := context.Background()

	mapping, err := store.Create(ctx, &IecDevicePointMapping{
		Station: "station-1", LinkKey: "link-1", Coa: 1, Ioa: 1,
	})
	if err != nil {
		t.Fatalf("create mapping error = %v", err)
	}
	pointID := mapping.PointId.String

	store.cacheSet(mapping)
	if _, ok := store.GetCache(ctx, pointID); !ok {
		t.Fatal("GetCache(pointID) miss before RemoveCache")
	}
	if err := store.RemoveCache(ctx, pointID); err != nil {
		t.Fatalf("RemoveCache(pointID) error = %v", err)
	}
	if _, ok := store.GetCache(ctx, pointID); ok {
		t.Fatal("GetCache(pointID) hit after RemoveCache(pointID)")
	}

	// 已带前缀的 key 也应能正常清除
	store.cacheSet(mapping)
	if err := store.RemoveCache(ctx, store.GenerateCacheKey(pointID)); err != nil {
		t.Fatalf("RemoveCache(prefixed key) error = %v", err)
	}
	if _, ok := store.GetCache(ctx, pointID); ok {
		t.Fatal("GetCache(pointID) hit after RemoveCache(prefixed key)")
	}
}

func TestUpdatePointMappingRefreshesCache(t *testing.T) {
	store := newPointMappingTestStore(t)
	ctx := context.Background()

	mapping, err := store.Create(ctx, &IecDevicePointMapping{
		Station: "station-1", LinkKey: "link-1", Coa: 1, Ioa: 1, PointName: "旧名称",
	})
	if err != nil {
		t.Fatalf("create mapping error = %v", err)
	}
	store.cacheSet(mapping)

	if _, err := store.Update(ctx, mapping.Id, map[string]interface{}{"point_name": "新名称"}); err != nil {
		t.Fatalf("Update point_name error = %v", err)
	}

	got, ok, err := store.FindCacheOneByPointID(ctx, mapping.PointId.String)
	if err != nil {
		t.Fatalf("FindCacheOneByPointID error = %v", err)
	}
	if !ok || got.PointName != "新名称" {
		t.Fatalf("cached point_name = (%v, %q), want (true, 新名称)", ok, got.PointName)
	}
}

func TestFindOneByAddrPreloadsDevice(t *testing.T) {
	store := newPointMappingTestStore(t)
	ctx := context.Background()

	if err := store.db.WithContext(ctx).Create(&IecDevice{
		Station: "station-1", DeviceId: "dev-1", DeviceName: "设备1",
	}).Error; err != nil {
		t.Fatalf("create device error = %v", err)
	}
	if _, err := store.Create(ctx, &IecDevicePointMapping{
		Station: "station-1", LinkKey: "link-1", Coa: 1, Ioa: 1, DeviceId: "dev-1",
	}); err != nil {
		t.Fatalf("create mapping error = %v", err)
	}

	got, err := store.FindOneByAddr(ctx, util.LinkIDFromKey("link-1"), 1, 1)
	if err != nil {
		t.Fatalf("FindOneByAddr error = %v", err)
	}
	if got.Device == nil || got.Device.DeviceName != "设备1" {
		t.Fatalf("FindOneByAddr Device = %+v, want 设备1", got.Device)
	}
}

func TestAddrUniqueKeyIncludesLinkID(t *testing.T) {
	store := newPointMappingTestStore(t)
	ctx := context.Background()

	// 不同链路允许相同 (coa, ioa)
	if _, err := store.Create(ctx, &IecDevicePointMapping{
		Station: "station-1", LinkKey: "link-a", Coa: 1, Ioa: 10,
	}); err != nil {
		t.Fatalf("create link-a error = %v", err)
	}
	if _, err := store.Create(ctx, &IecDevicePointMapping{
		Station: "station-1", LinkKey: "link-b", Coa: 1, Ioa: 10,
	}); err != nil {
		t.Fatalf("create link-b with same (coa, ioa) error = %v", err)
	}
	// 同一链路重复 (coa, ioa) 应被唯一键拦截
	if _, err := store.Create(ctx, &IecDevicePointMapping{
		Station: "station-1", LinkKey: "link-a", Coa: 1, Ioa: 10,
	}); err == nil {
		t.Fatal("want unique key conflict for duplicate (link_id, coa, ioa)")
	}
}

func TestListLinkEndpointsTakesLatestPerLink(t *testing.T) {
	store := newPointMappingTestStore(t)
	ctx := context.Background()

	base := time.Date(2026, 12, 10, 2, 0, 0, 0, time.UTC)
	create := func(station, linkKey, host string, port, ioa int, updateTime time.Time) *IecDevicePointMapping {
		t.Helper()
		mapping, err := store.Create(ctx, &IecDevicePointMapping{
			Station: station, LinkKey: linkKey, Host: host, Port: port,
			Coa: 1, Ioa: ioa, UpdateTime: updateTime,
		})
		if err != nil {
			t.Fatalf("create mapping (%s/%s) error = %v", station, linkKey, err)
		}
		return mapping
	}

	create("station-1", "link-a", "10.0.0.1", 2404, 1, base)
	create("station-1", "link-a", "10.0.0.2", 2405, 2, base.Add(time.Minute))
	create("station-2", "link-b", "10.0.0.3", 2406, 3, base)
	deleted := create("station-2", "link-b", "10.0.0.9", 9999, 4, base.Add(time.Hour))
	create("station-3", "link-c", "", 0, 5, base)

	if err := store.db.WithContext(ctx).Delete(deleted).Error; err != nil {
		t.Fatalf("soft delete mapping error = %v", err)
	}

	endpoints, err := store.ListLinkEndpoints(ctx, "", "")
	if err != nil {
		t.Fatalf("ListLinkEndpoints error = %v", err)
	}
	got := make(map[string]LinkEndpoint, len(endpoints))
	for _, endpoint := range endpoints {
		got[endpoint.StationId+"/"+endpoint.LinkKey] = endpoint
	}
	if len(endpoints) != 2 {
		t.Fatalf("endpoints = %+v, want 2 links (link-c 无 host 不应出现)", endpoints)
	}
	// link-a 取更新更晚的 10.0.0.2:2405
	if ep := got["station-1/link-a"]; ep.Host != "10.0.0.2" || ep.Port != 2405 {
		t.Fatalf("link-a endpoint = %+v, want host 10.0.0.2 port 2405", ep)
	}
	// link-b 最新一条已软删除，应回落到 10.0.0.3:2406
	if ep := got["station-2/link-b"]; ep.Host != "10.0.0.3" || ep.Port != 2406 {
		t.Fatalf("link-b endpoint = %+v, want host 10.0.0.3 port 2406", ep)
	}

	filtered, err := store.ListLinkEndpoints(ctx, "station-1", "")
	if err != nil {
		t.Fatalf("ListLinkEndpoints with station filter error = %v", err)
	}
	if len(filtered) != 1 || filtered[0].LinkKey != "link-a" {
		t.Fatalf("station filter endpoints = %+v, want only link-a", filtered)
	}
}

func TestFindPointNamesByPointIDsChunks(t *testing.T) {
	store := newPointMappingTestStore(t)
	ctx := context.Background()

	// 超过单块上限，覆盖 stream 分块并行查询路径。
	total := pointIDsQueryChunk + 1
	mappings := make([]IecDevicePointMapping, 0, total)
	for i := 0; i < total; i++ {
		mappings = append(mappings, IecDevicePointMapping{
			Station:   "station-1",
			LinkKey:   "link-1",
			Coa:       1,
			Ioa:       i + 1,
			DeviceId:  "dev-1",
			PointName: fmt.Sprintf("点位%d", i+1),
		})
	}
	if err := store.db.WithContext(ctx).Create(&mappings).Error; err != nil {
		t.Fatalf("create mappings error = %v", err)
	}

	ids := make([]string, 0, len(mappings))
	for i := range mappings {
		if !mappings[i].PointId.Valid {
			t.Fatalf("mapping[%d] point_id 未生成", i)
		}
		ids = append(ids, mappings[i].PointId.String)
	}

	// 空 ID 与重复 ID 会被过滤，不影响查全。
	got, err := store.FindPointNamesByPointIDs(ctx, append([]string{"", ids[0]}, ids...))
	if err != nil {
		t.Fatalf("FindPointNamesByPointIDs error = %v", err)
	}
	if len(got) != total {
		t.Fatalf("FindPointNamesByPointIDs size = %d, want %d", len(got), total)
	}
	for i, pointID := range ids {
		name, ok := got[pointID]
		if !ok {
			t.Fatalf("point_id %s 未命中", pointID)
		}
		if name != fmt.Sprintf("点位%d", i+1) {
			t.Fatalf("point_name = %q, want 点位%d", name, i+1)
		}
	}
}
