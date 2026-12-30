package model

import (
	"context"
	"fmt"
	"testing"

	"zero-service/common/gormx"
	"zero-service/common/iec104/util"
)

func newPointMappingTestStore(t *testing.T) *DevicePointMappingStore {
	t.Helper()
	dsn := "file:" + t.TempDir() + "/mapping.db?_loc=auto&parseTime=true"
	db := gormx.MustOpenWithConf(gormx.Config{DataSource: dsn})
	db.MustAutoMigrate(&IecDevice{}, &IecDevicePointMapping{}, &IecLink{})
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
	if mapping.EnablePush != 1 {
		t.Fatalf("EnablePush = %d, want 1", mapping.EnablePush)
	}

	var got IecDevicePointMapping
	if err := store.db.WithContext(ctx).Where("id = ?", mapping.Id).First(&got).Error; err != nil {
		t.Fatalf("find mapping error = %v", err)
	}
	if got.DeviceId != util.Unassigned || got.BusinessType != util.Unassigned || got.EnablePush != 1 {
		t.Fatalf("persisted defaults = (%q, %q, enable_push=%d), want (%q, %q, 1)",
			got.DeviceId, got.BusinessType, got.EnablePush, util.Unassigned, util.Unassigned)
	}
}

func TestCreatePmPersistsPointType(t *testing.T) {
	store := newPointMappingTestStore(t)
	ctx := context.Background()

	mapping, err := store.CreatePm(ctx, PointMappingSeed{
		Station:   "station-1",
		LinkKey:   "link-1",
		Coa:       1,
		Ioa:       100,
		PointType: 7,
	})
	if err != nil {
		t.Fatalf("CreatePm error = %v", err)
	}
	if mapping.PointType != 7 {
		t.Fatalf("PointType = %d, want 7", mapping.PointType)
	}

	var got IecDevicePointMapping
	if err := store.db.WithContext(ctx).Where("id = ?", mapping.Id).First(&got).Error; err != nil {
		t.Fatalf("find mapping error = %v", err)
	}
	if got.PointType != 7 {
		t.Fatalf("persisted point_type = %d, want 7", got.PointType)
	}
}

func TestFillPointTypeIfUnset(t *testing.T) {
	store := newPointMappingTestStore(t)
	ctx := context.Background()

	mapping, err := store.Create(ctx, &IecDevicePointMapping{
		Station: "station-1", LinkKey: "link-1", Coa: 1, Ioa: 100, PointType: 0,
	})
	if err != nil {
		t.Fatalf("Create error = %v", err)
	}
	pointID := mapping.PointId
	store.cacheSet(mapping)

	filled, err := store.FillPointTypeIfUnset(ctx, pointID, 7)
	if err != nil || !filled {
		t.Fatalf("FillPointTypeIfUnset = (%v, %v), want (true, nil)", filled, err)
	}
	cached, ok, err := store.FindCacheOneByPointID(ctx, pointID)
	if err != nil || !ok || cached.PointType != 7 {
		t.Fatalf("cached mapping = (%+v, %v, %v), want PointType 7", cached, ok, err)
	}

	// 再次回填应幂等，不覆盖已写入的类型。
	filled, err = store.FillPointTypeIfUnset(ctx, pointID, 3)
	if err != nil || filled {
		t.Fatalf("second FillPointTypeIfUnset = (%v, %v), want (false, nil)", filled, err)
	}
	var got IecDevicePointMapping
	if err := store.db.WithContext(ctx).Where("id = ?", mapping.Id).First(&got).Error; err != nil {
		t.Fatalf("find mapping error = %v", err)
	}
	if got.PointType != 7 {
		t.Fatalf("persisted point_type = %d, want 7", got.PointType)
	}
}

func TestFindPageOrdersByExportOrder(t *testing.T) {
	store := newPointMappingTestStore(t)
	ctx := context.Background()

	inputs := []IecDevicePointMapping{
		{Station: "S2", LinkKey: "link-1", Coa: 1, Ioa: 1},
		{Station: "S1", LinkKey: "link-b", Coa: 2, Ioa: 1},
		{Station: "S1", LinkKey: "link-a", Coa: 10, Ioa: 1},
		{Station: "S1", LinkKey: "link-a", Coa: 2, Ioa: 10},
		{Station: "S1", LinkKey: "link-a", Coa: 2, Ioa: 2},
	}
	for i := range inputs {
		if _, err := store.Create(ctx, &inputs[i]); err != nil {
			t.Fatalf("create mapping %d error = %v", i, err)
		}
	}

	rows, total, err := store.FindPage(ctx, DevicePointMappingFilter{}, 1, 20)
	if err != nil {
		t.Fatalf("FindPage error = %v", err)
	}
	if total != int64(len(inputs)) || len(rows) != len(inputs) {
		t.Fatalf("FindPage total=%d len=%d, want %d/%d", total, len(rows), len(inputs), len(inputs))
	}
	want := []struct {
		station string
		linkKey string
		coa     int
		ioa     int
	}{
		{station: "S1", linkKey: "link-a", coa: 2, ioa: 2},
		{station: "S1", linkKey: "link-a", coa: 2, ioa: 10},
		{station: "S1", linkKey: "link-a", coa: 10, ioa: 1},
		{station: "S1", linkKey: "link-b", coa: 2, ioa: 1},
		{station: "S2", linkKey: "link-1", coa: 1, ioa: 1},
	}
	for i, row := range rows {
		if row.Station != want[i].station || row.LinkKey != want[i].linkKey ||
			row.Coa != want[i].coa || row.Ioa != want[i].ioa {
			t.Fatalf("row[%d] = (%s,%s,%d,%d), want (%s,%s,%d,%d)", i,
				row.Station, row.LinkKey, row.Coa, row.Ioa,
				want[i].station, want[i].linkKey, want[i].coa, want[i].ioa)
		}
	}
}

func TestListPointMappingsByCursorOrdersAndFilters(t *testing.T) {
	store := newPointMappingTestStore(t)
	ctx := context.Background()

	inputs := []IecDevicePointMapping{
		{Station: "S1", LinkKey: "link-a", Coa: 1, Ioa: 1, PointType: 7, DeviceId: "D1", BusinessType: "telemetry"},
		{Station: "S1", LinkKey: "link-a", Coa: 1, Ioa: 2, PointType: 7, DeviceId: "D1", BusinessType: "telemetry"},
		{Station: "S1", LinkKey: "link-a", Coa: 1, Ioa: 3, PointType: 7, DeviceId: "D1", BusinessType: "telemetry"},
		{Station: "S1", LinkKey: "link-a", Coa: 1, Ioa: 4, PointType: 7, DeviceId: "D2", BusinessType: "telesignal"},
		{Station: "S1", LinkKey: "link-b", Coa: 1, Ioa: 1, PointType: 1, DeviceId: "D1", BusinessType: "telemetry"},
		{Station: "S2", LinkKey: "link-c", Coa: 1, Ioa: 1, PointType: 7, DeviceId: "D1", BusinessType: "telemetry"},
	}
	for i := range inputs {
		if _, err := store.Create(ctx, &inputs[i]); err != nil {
			t.Fatalf("create mapping %d: %v", i, err)
		}
	}

	filter := DevicePointMappingFilter{
		Station:       "S1",
		PointTypes:    []int{7},
		BusinessTypes: []string{"telemetry"},
	}

	first, token1, err := store.ListPointMappingsByCursor(ctx, filter, 2, nil, "t:")
	if err != nil {
		t.Fatalf("first page: %v", err)
	}
	if token1 == "" {
		t.Fatal("first page nextPageToken empty, want more")
	}
	if len(first) != 2 {
		t.Fatalf("first page len = %d, want 2", len(first))
	}
	if first[0].PointId >= first[1].PointId {
		t.Fatalf("point ids not ascending: %s >= %s", first[0].PointId, first[1].PointId)
	}
	for i := range first {
		if first[i].Station != "S1" || first[i].PointType != 7 || first[i].BusinessType != "telemetry" {
			t.Fatalf("first page row[%d] = %+v, filter mismatch", i, first[i])
		}
	}

	decodedCursor, err := DecodePointPageCursor(token1, "t:")
	if err != nil {
		t.Fatalf("decodePointPageCursor: %v", err)
	}
	second, token2, err := store.ListPointMappingsByCursor(ctx, filter, 2, decodedCursor, "t:")
	if err != nil {
		t.Fatalf("second page: %v", err)
	}
	if token2 != "" {
		t.Fatalf("second page nextPageToken = %q, want empty", token2)
	}
	if len(second) != 1 {
		t.Fatalf("second page len = %d, want 1", len(second))
	}
	if second[0].PointId <= first[1].PointId {
		t.Fatalf("cursor not applied: %s <= %s", second[0].PointId, first[1].PointId)
	}

	third, _, err := store.ListPointMappingsByCursor(ctx, filter, 2, pointMappingCursorOf(second[0]), "t:")
	if err != nil {
		t.Fatalf("third page: %v", err)
	}
	if len(third) != 0 {
		t.Fatalf("third page len = %d, want 0", len(third))
	}

	byLink, _, err := store.ListPointMappingsByCursor(ctx, DevicePointMappingFilter{
		LinkIds:       []string{first[0].LinkId},
		DeviceIds:     []string{"D1"},
		BusinessTypes: []string{"telemetry"},
		PointTypes:    []int{7},
	}, 10, nil, "t:")
	if err != nil {
		t.Fatalf("filter by link/device: %v", err)
	}
	if len(byLink) != 3 {
		t.Fatalf("filter by link/device len = %d, want 3", len(byLink))
	}

	byPoint, _, err := store.ListPointMappingsByCursor(ctx, DevicePointMappingFilter{
		PointIds:   []string{second[0].PointId},
		PointTypes: []int{7},
	}, 10, nil, "t:")
	if err != nil {
		t.Fatalf("filter by point: %v", err)
	}
	if len(byPoint) != 1 || byPoint[0].PointId != second[0].PointId {
		t.Fatalf("filter by point = %+v, want %s", byPoint, second[0].PointId)
	}

	if _, _, err := store.ListPointMappingsByCursor(ctx, filter, 0, nil, "t:"); err == nil {
		t.Fatal("pageSize=0 should fail")
	}
	if _, err := DecodePointPageCursor(token1, "wrong:"); err == nil {
		t.Fatal("wrong cursor prefix should fail")
	}
}

func pointMappingCursorOf(row IecDevicePointMapping) *PointPageCursor {
	return &PointPageCursor{
		Station:      row.Station,
		LinkKey:      row.LinkKey,
		Coa:          row.Coa,
		Ioa:          row.Ioa,
		BusinessType: row.BusinessType,
		Id:           row.Id,
	}
}

func TestListPointMappingsByCursorNaturalOrder(t *testing.T) {
	store := newPointMappingTestStore(t)
	ctx := context.Background()

	inputs := []IecDevicePointMapping{
		{Station: "S2", LinkKey: "link-a", Coa: 1, Ioa: 1, PointType: 7},
		{Station: "S1", LinkKey: "link-b", Coa: 1, Ioa: 1, PointType: 7},
		{Station: "S1", LinkKey: "link-a", Coa: 2, Ioa: 9, PointType: 7},
		{Station: "S1", LinkKey: "link-a", Coa: 1, Ioa: 8, PointType: 7},
		{Station: "S1", LinkKey: "link-a", Coa: 1, Ioa: 2, PointType: 7},
	}
	for i := range inputs {
		if _, err := store.Create(ctx, &inputs[i]); err != nil {
			t.Fatalf("create mapping %d: %v", i, err)
		}
	}

	type wantKey struct {
		station string
		linkKey string
		coa     int
		ioa     int
	}
	want := []wantKey{
		{"S1", "link-a", 1, 2},
		{"S1", "link-a", 1, 8},
		{"S1", "link-a", 2, 9},
		{"S1", "link-b", 1, 1},
		{"S2", "link-a", 1, 1},
	}

	var got []IecDevicePointMapping
	var cursor *PointPageCursor
	for page := 0; page < 4; page++ {
		rows, nextToken, err := store.ListPointMappingsByCursor(ctx, DevicePointMappingFilter{
			PointTypes: []int{7},
		}, 2, cursor, "t:")
		if err != nil {
			t.Fatalf("page %d: %v", page, err)
		}
		if len(rows) == 0 {
			break
		}
		got = append(got, rows...)
		if nextToken == "" {
			break
		}
		cursor, err = DecodePointPageCursor(nextToken, "t:")
		if err != nil {
			t.Fatalf("page %d decode token: %v", page, err)
		}
	}
	if len(got) != len(want) {
		t.Fatalf("rows len = %d, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i].Station != want[i].station || got[i].LinkKey != want[i].linkKey ||
			got[i].Coa != want[i].coa || got[i].Ioa != want[i].ioa {
			t.Fatalf("row[%d] = (%s,%s,%d,%d), want (%s,%s,%d,%d)", i,
				got[i].Station, got[i].LinkKey, got[i].Coa, got[i].Ioa,
				want[i].station, want[i].linkKey, want[i].coa, want[i].ioa)
		}
	}
}

func TestFindPageFiltersPointTypes(t *testing.T) {
	store := newPointMappingTestStore(t)
	ctx := context.Background()

	for i, pointType := range []int{1, 2, 7} {
		if _, err := store.Create(ctx, &IecDevicePointMapping{
			Station: "station-1", LinkKey: "link-1", Coa: 1, Ioa: i + 1, PointType: pointType,
		}); err != nil {
			t.Fatalf("create mapping pointType=%d error = %v", pointType, err)
		}
	}

	rows, total, err := store.FindPage(ctx, DevicePointMappingFilter{
		Station:    "station-1",
		PointTypes: []int{1, 7},
	}, 1, 20)
	if err != nil {
		t.Fatalf("FindPage error = %v", err)
	}
	if total != 2 || len(rows) != 2 {
		t.Fatalf("FindPage total=%d len=%d, want 2/2", total, len(rows))
	}
	got := map[int]bool{}
	for i := range rows {
		got[rows[i].PointType] = true
	}
	if !got[1] || !got[7] || got[2] {
		t.Fatalf("filtered point types = %+v, want {1,7}", got)
	}
}

func TestToPointMappingFillsAssignmentDefaults(t *testing.T) {
	pm := (&IecDevicePointMapping{}).ToPointMapping()
	if pm.DeviceId != util.Unassigned || pm.BusinessType != util.Unassigned {
		t.Fatalf("point mapping defaults = (%q, %q), want (%q, %q)",
			pm.DeviceId, pm.BusinessType, util.Unassigned, util.Unassigned)
	}
}

func TestStationAndLinkBindingStats(t *testing.T) {
	db := newIecDeviceTestDB(t)
	ctx := context.Background()
	pmStore := NewDevicePointMappingStore(db)
	deviceStore := NewIecDeviceStore(db)

	devices := []IecDevice{
		{Station: "S1", DeviceId: "D1", DeviceName: "设备1"},
		{Station: "S1", DeviceId: "D2", DeviceName: "设备2"},
		{Station: "S1", DeviceId: "D3", DeviceName: "未绑定设备"},
		{Station: "S2", DeviceId: "D1", DeviceName: "其他站设备"},
	}
	if err := db.WithContext(ctx).Create(&devices).Error; err != nil {
		t.Fatalf("create devices: %v", err)
	}
	links := []IecLink{
		{Station: "S1", LinkKey: "link-1", LinkId: "h1", Host: "10.0.0.1", Port: 2404},
		{Station: "S1", LinkKey: "link-2", LinkId: "h2", Host: "10.0.0.2", Port: 2405},
		{Station: "S2", LinkKey: "link-9", LinkId: "h9", Host: "10.0.0.3", Port: 2404},
	}
	if err := db.WithContext(ctx).Create(&links).Error; err != nil {
		t.Fatalf("create links: %v", err)
	}
	mappings := []IecDevicePointMapping{
		{Station: "S1", LinkKey: "link-1", LinkId: "h1", Coa: 1, Ioa: 1, PointId: "p1", DeviceId: "D1", BusinessType: "telemetry"},
		{Station: "S1", LinkKey: "link-1", LinkId: "h1", Coa: 1, Ioa: 2, PointId: "p2", DeviceId: "D1", BusinessType: util.Unassigned},
		{Station: "S1", LinkKey: "link-1", LinkId: "h1", Coa: 1, Ioa: 3, PointId: "p3", DeviceId: util.Unassigned, BusinessType: "alarm"},
		{Station: "S1", LinkKey: "link-1", LinkId: "h1", Coa: 1, Ioa: 4, PointId: "p4", DeviceId: "D2", BusinessType: util.Unassigned},
		{Station: "S1", LinkKey: "link-2", LinkId: "h2", Coa: 2, Ioa: 1, PointId: "p5", DeviceId: "D2", BusinessType: "telemetry"},
		{Station: "S2", LinkKey: "link-9", LinkId: "h9", Coa: 1, Ioa: 1, PointId: "p6", DeviceId: "D1", BusinessType: "telesignal"},
	}
	if err := db.WithContext(ctx).Create(&mappings).Error; err != nil {
		t.Fatalf("create mappings: %v", err)
	}

	stationStat, err := pmStore.GetStationBindingStat(ctx, "S1")
	if err != nil {
		t.Fatalf("GetStationBindingStat: %v", err)
	}
	if stationStat.LinkCount != 2 || stationStat.PointCount != 5 ||
		stationStat.BoundPointCount != 4 || stationStat.UnboundPointCount != 1 ||
		stationStat.BusinessTypeBoundPointCount != 3 || stationStat.BusinessTypeUnboundPointCount != 2 {
		t.Fatalf("station point stat = %+v", stationStat)
	}

	deviceStat, err := deviceStore.GetStationDeviceBindingStat(ctx, "S1")
	if err != nil {
		t.Fatalf("GetStationDeviceBindingStat: %v", err)
	}
	if deviceStat.DeviceCount != 3 || deviceStat.BoundDeviceCount != 2 {
		t.Fatalf("station device stat = %+v", deviceStat)
	}

	counts, err := deviceStore.CountByStations(ctx, []string{"S1", "S2", "S3"})
	if err != nil {
		t.Fatalf("CountByStations: %v", err)
	}
	if counts["S1"] != 3 || counts["S2"] != 1 || counts["S3"] != 0 {
		t.Fatalf("CountByStations = %+v", counts)
	}

	linkStat, err := pmStore.GetLinkBindingStat(ctx, "S1", "link-1", "")
	if err != nil {
		t.Fatalf("GetLinkBindingStat: %v", err)
	}
	if linkStat.LinkKey != "link-1" || linkStat.LinkId != "h1" ||
		linkStat.Host != "10.0.0.1" || linkStat.Port != 2404 ||
		linkStat.PointCount != 4 || linkStat.BoundPointCount != 3 ||
		linkStat.UnboundPointCount != 1 || linkStat.BoundDeviceCount != 2 ||
		linkStat.BusinessTypeBoundPointCount != 2 || linkStat.BusinessTypeUnboundPointCount != 2 {
		t.Fatalf("link stat = %+v", linkStat)
	}

	// 仅按 link_id 查询同样收敛到单链路。
	linkByID, err := pmStore.GetLinkBindingStat(ctx, "S1", "", "h2")
	if err != nil {
		t.Fatalf("GetLinkBindingStat by link_id: %v", err)
	}
	if linkByID.LinkKey != "link-2" || linkByID.PointCount != 1 || linkByID.BoundDeviceCount != 1 {
		t.Fatalf("link stat by link_id = %+v", linkByID)
	}
}

func TestPointMappingBindingIndexCreated(t *testing.T) {
	db := newIecDeviceTestDB(t)
	var indexes []struct {
		Name string `gorm:"column:name"`
	}
	if err := db.WithContext(context.Background()).
		Raw("SELECT name FROM sqlite_master WHERE type = 'index' AND tbl_name = 'iec_device_point_mapping'").
		Find(&indexes).Error; err != nil {
		t.Fatalf("query indexes: %v", err)
	}
	found := false
	for _, idx := range indexes {
		if idx.Name == "idx_iec_device_point_mapping_station_binding" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("binding composite index not created: %+v", indexes)
	}

	var columns []struct {
		Name string `gorm:"column:name"`
	}
	if err := db.WithContext(context.Background()).
		Raw("SELECT name FROM pragma_index_info('idx_iec_device_point_mapping_station_binding') ORDER BY seqno").
		Find(&columns).Error; err != nil {
		t.Fatalf("query index columns: %v", err)
	}
	want := []string{"station", "link_key", "link_id", "device_id"}
	if len(columns) != len(want) {
		t.Fatalf("binding index columns = %+v, want %v", columns, want)
	}
	for i, name := range want {
		if columns[i].Name != name {
			t.Fatalf("binding index column[%d] = %q, want %q (all=%+v)", i, columns[i].Name, name, columns)
		}
	}
}

func TestPointMappingExportOrderIndexCreated(t *testing.T) {
	db := newIecDeviceTestDB(t)
	var indexes []struct {
		Name string `gorm:"column:name"`
	}
	if err := db.WithContext(context.Background()).
		Raw("SELECT name FROM sqlite_master WHERE type = 'index' AND tbl_name = 'iec_device_point_mapping'").
		Find(&indexes).Error; err != nil {
		t.Fatalf("query indexes: %v", err)
	}
	found := false
	for _, idx := range indexes {
		if idx.Name == "idx_iec_device_point_mapping_export_order" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("export order index not created: %+v", indexes)
	}

	var columns []struct {
		Name string `gorm:"column:name"`
	}
	if err := db.WithContext(context.Background()).
		Raw("SELECT name FROM pragma_index_info('idx_iec_device_point_mapping_export_order') ORDER BY seqno").
		Find(&columns).Error; err != nil {
		t.Fatalf("query index columns: %v", err)
	}
	want := []string{"station", "link_key", "coa", "ioa", "business_type"}
	if len(columns) != len(want) {
		t.Fatalf("export order index columns = %+v, want %v", columns, want)
	}
	for i, name := range want {
		if columns[i].Name != name {
			t.Fatalf("export order index column[%d] = %q, want %q (all=%+v)", i, columns[i].Name, name, columns)
		}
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

	updated, err := store.Update(ctx, mapping.Id, map[string]any{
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
	unchanged, err := store.Update(ctx, mapping.Id, map[string]any{"ext1": "bad"})
	if err != nil {
		t.Fatalf("Update with ext1 error = %v", err)
	}
	if unchanged.Ext1.String != "alarm" {
		t.Fatalf("Ext1 = %q after ignored ext1 update, want alarm", unchanged.Ext1.String)
	}
}

func TestUpdatePointMappingUnassignDeviceKeepsDeviceRow(t *testing.T) {
	store := newPointMappingTestStore(t)
	ctx := context.Background()

	if err := store.db.WithContext(ctx).Create(&IecDevice{
		Station: "station-1", DeviceId: "dev-1", DeviceName: "设备1",
	}).Error; err != nil {
		t.Fatalf("create device error = %v", err)
	}
	mapping, err := store.Create(ctx, &IecDevicePointMapping{
		Station: "station-1", LinkKey: "link-1", Coa: 1, Ioa: 1, DeviceId: "dev-1",
	})
	if err != nil {
		t.Fatalf("create mapping error = %v", err)
	}

	updated, err := store.Update(ctx, mapping.Id, map[string]any{
		"device_id": util.Unassigned,
	})
	if err != nil {
		t.Fatalf("Update device_id error = %v", err)
	}
	if updated.DeviceId != util.Unassigned {
		t.Fatalf("updated DeviceId = %q, want %q", updated.DeviceId, util.Unassigned)
	}

	var device IecDevice
	if err := store.db.WithContext(ctx).Where("station = ? AND device_id = ?", "station-1", "dev-1").First(&device).Error; err != nil {
		t.Fatalf("device row changed after unassigning mapping: %v", err)
	}
	if device.DeviceId != "dev-1" || device.DeviceName != "设备1" {
		t.Fatalf("device = %+v, want dev-1/设备1", device)
	}
}

func TestDeletePointMappingHardDeletesAndAllowsReinitialize(t *testing.T) {
	store := newPointMappingTestStore(t)
	ctx := context.Background()

	mapping, err := store.Create(ctx, &IecDevicePointMapping{
		Station: "station-1", LinkKey: "link-1", Coa: 1, Ioa: 1, PointName: NullableString("待删除点位"),
	})
	if err != nil {
		t.Fatalf("create mapping error = %v", err)
	}
	pointID := mapping.PointId
	store.cacheSet(mapping)
	if _, ok := store.GetCache(ctx, pointID); !ok {
		t.Fatal("cache miss before Delete")
	}

	deleted, err := store.Delete(ctx, mapping.Id)
	if err != nil {
		t.Fatalf("Delete error = %v", err)
	}
	if deleted.Id != mapping.Id {
		t.Fatalf("deleted id = %q, want %q", deleted.Id, mapping.Id)
	}

	var count int64
	if err := store.db.WithContext(ctx).Unscoped().Model(&IecDevicePointMapping{}).
		Where("id = ?", mapping.Id).Count(&count).Error; err != nil {
		t.Fatalf("count mapping error = %v", err)
	}
	if count != 0 {
		t.Fatalf("mapping row still exists after Delete, count = %d", count)
	}
	if _, ok := store.GetCache(ctx, pointID); ok {
		t.Fatal("cache hit after Delete")
	}

	// 真删除释放唯一键，同一点位重新上报时应能重新初始化映射。
	recreated, err := store.Create(ctx, &IecDevicePointMapping{
		Station: "station-1", LinkKey: "link-1", Coa: 1, Ioa: 1,
	})
	if err != nil {
		t.Fatalf("recreate mapping after Delete error = %v", err)
	}
	if recreated.Id == mapping.Id || recreated.PointId != pointID {
		t.Fatalf("recreated mapping = (id=%q, pointId=%q), want new id and same pointId %q",
			recreated.Id, recreated.PointId, pointID)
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
	pointID := mapping.PointId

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

func TestRemoveCacheByDevicesClearsBatch(t *testing.T) {
	store := newPointMappingTestStore(t)
	ctx := context.Background()

	m1, err := store.Create(ctx, &IecDevicePointMapping{
		Station: "station-1", LinkKey: "link-1", Coa: 1, Ioa: 1, DeviceId: "dev-1",
	})
	if err != nil {
		t.Fatalf("create mapping1 error = %v", err)
	}
	m2, err := store.Create(ctx, &IecDevicePointMapping{
		Station: "station-1", LinkKey: "link-2", Coa: 1, Ioa: 2, DeviceId: "dev-2",
	})
	if err != nil {
		t.Fatalf("create mapping2 error = %v", err)
	}
	store.cacheSet(m1)
	store.cacheSet(m2)

	cleared, err := store.RemoveCacheByDevices(ctx, []DeviceCacheKey{
		{Station: "station-1", DeviceID: "dev-1"},
		{Station: "station-1", DeviceID: "dev-2"},
		{Station: "station-1", DeviceID: "dev-1"},
		{Station: "", DeviceID: "ignored"},
	})
	if err != nil {
		t.Fatalf("RemoveCacheByDevices error = %v", err)
	}
	if cleared != 2 {
		t.Fatalf("cleared = %d, want 2", cleared)
	}
	for _, id := range []string{m1.PointId, m2.PointId} {
		if _, ok := store.GetCache(ctx, id); ok {
			t.Fatalf("cache %s not cleared", id)
		}
	}
}

func TestUpdatePointMappingRefreshesCache(t *testing.T) {
	store := newPointMappingTestStore(t)
	ctx := context.Background()

	mapping, err := store.Create(ctx, &IecDevicePointMapping{
		Station: "station-1", LinkKey: "link-1", Coa: 1, Ioa: 1, PointName: NullableString("旧名称"),
	})
	if err != nil {
		t.Fatalf("create mapping error = %v", err)
	}
	store.cacheSet(mapping)

	if _, err := store.Update(ctx, mapping.Id, map[string]any{"point_name": "新名称"}); err != nil {
		t.Fatalf("Update point_name error = %v", err)
	}

	got, ok, err := store.FindCacheOneByPointID(ctx, mapping.PointId)
	if err != nil {
		t.Fatalf("FindCacheOneByPointID error = %v", err)
	}
	if !ok || got.PointName.String != "新名称" {
		t.Fatalf("cached point_name = (%v, %q), want (true, 新名称)", ok, got.PointName.String)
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

func TestCreateRejectsInvalidPointID(t *testing.T) {
	store := newPointMappingTestStore(t)
	ctx := context.Background()

	if _, err := store.Create(ctx, &IecDevicePointMapping{
		Station: "station-1", LinkKey: "link-1", Coa: 1, Ioa: 0x1000000,
	}); err == nil {
		t.Fatal("want error for out-of-range ioa producing empty point_id")
	}
}

func TestListLinkEndpointsReadsIecLink(t *testing.T) {
	store := newPointMappingTestStore(t)
	ctx := context.Background()

	links := []IecLink{
		{Station: "station-1", LinkKey: "link-a", LinkId: "ha", Host: "10.0.0.2", Port: 2405},
		{Station: "station-2", LinkKey: "link-b", LinkId: "hb", Host: "10.0.0.3", Port: 2406},
	}
	if err := store.db.WithContext(ctx).Create(&links).Error; err != nil {
		t.Fatalf("create links error = %v", err)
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
		t.Fatalf("endpoints = %+v, want 2 links", endpoints)
	}
	if ep := got["station-1/link-a"]; ep.Host != "10.0.0.2" || ep.Port != 2405 {
		t.Fatalf("link-a endpoint = %+v, want host 10.0.0.2 port 2405", ep)
	}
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

func TestFindPointMappingsByPointIDsChunks(t *testing.T) {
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
			PointName: NullableString(fmt.Sprintf("点位%d", i+1)),
		})
	}
	if err := store.db.WithContext(ctx).Create(&mappings).Error; err != nil {
		t.Fatalf("create mappings error = %v", err)
	}

	ids := make([]string, 0, len(mappings))
	for i := range mappings {
		if mappings[i].PointId == "" {
			t.Fatalf("mapping[%d] point_id 未生成", i)
		}
		ids = append(ids, mappings[i].PointId)
	}

	// 空 ID 与重复 ID 会被过滤，不影响查全。
	got, err := store.FindPointMappingsByPointIDs(ctx, append([]string{"", ids[0]}, ids...))
	if err != nil {
		t.Fatalf("FindPointMappingsByPointIDs error = %v", err)
	}
	if len(got) != total {
		t.Fatalf("FindPointMappingsByPointIDs size = %d, want %d", len(got), total)
	}
	for i, pointID := range ids {
		mapping, ok := got[pointID]
		if !ok {
			t.Fatalf("point_id %s 未命中", pointID)
		}
		if mapping.PointName.String != fmt.Sprintf("点位%d", i+1) || mapping.Coa != 1 || mapping.Ioa != i+1 {
			t.Fatalf("mapping = %+v, want name=点位%d coa=1 ioa=%d", mapping, i+1, i+1)
		}
	}
}

func TestCreatePointMappingValidatesRequiredFields(t *testing.T) {
	store := newPointMappingTestStore(t)
	ctx := context.Background()

	valid := func() *IecDevicePointMapping {
		return &IecDevicePointMapping{
			Station: "station-1", LinkKey: "link-1", Coa: 1, Ioa: 1,
		}
	}
	cases := []struct {
		name   string
		mutate func(*IecDevicePointMapping)
	}{
		{"blank station", func(m *IecDevicePointMapping) { m.Station = "  " }},
		{"station with hash", func(m *IecDevicePointMapping) { m.Station = "station#1" }},
		{"station with space", func(m *IecDevicePointMapping) { m.Station = "station 1" }},
		{"device_id with hash", func(m *IecDevicePointMapping) { m.DeviceId = "device#1" }},
		{"device_id with slash", func(m *IecDevicePointMapping) { m.DeviceId = "device/1" }},
		{"device_id with space", func(m *IecDevicePointMapping) { m.DeviceId = "device 1" }},
		{"blank link_key", func(m *IecDevicePointMapping) { m.LinkKey = "  " }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := valid()
			tc.mutate(m)
			if _, err := store.Create(ctx, m); err == nil {
				t.Fatalf("Create() error = nil, want validation error")
			}
		})
	}
	if _, err := store.Create(ctx, valid()); err != nil {
		t.Fatalf("Create(valid) error = %v", err)
	}
}

func TestListLinkPointCountsScopedToCurrentPageLinks(t *testing.T) {
	store := newPointMappingTestStore(t)
	ctx := context.Background()
	linkA, linkB := util.LinkIDFromKey("link-a"), util.LinkIDFromKey("link-b")
	mappings := []IecDevicePointMapping{
		{Station: "S1", LinkKey: "link-a", LinkId: linkA, Coa: 1, Ioa: 1},
		{Station: "S1", LinkKey: "link-a", LinkId: linkA, Coa: 1, Ioa: 2},
		{Station: "S1", LinkKey: "link-b", LinkId: linkB, Coa: 1, Ioa: 3},
	}
	if err := store.db.WithContext(ctx).Create(&mappings).Error; err != nil {
		t.Fatalf("create mappings: %v", err)
	}
	counts, err := store.ListLinkPointCounts(ctx, []string{linkA})
	if err != nil {
		t.Fatalf("ListLinkPointCounts: %v", err)
	}
	if len(counts) != 1 || counts[0].LinkId != linkA || counts[0].PointCount != 2 {
		t.Fatalf("counts = %+v, want only %s=2", counts, linkA)
	}
	empty, err := store.ListLinkPointCounts(ctx, nil)
	if err != nil || len(empty) != 0 {
		t.Fatalf("empty counts = %+v, err = %v", empty, err)
	}
}

func TestUpdatePointMappingIgnoresHostPort(t *testing.T) {
	store := newPointMappingTestStore(t)
	ctx := context.Background()

	link := &IecLink{Station: "station-1", LinkKey: "link-1", LinkId: util.LinkIDFromKey("link-1"), Host: "10.0.0.1", Port: 2404}
	if err := store.db.WithContext(ctx).Create(link).Error; err != nil {
		t.Fatalf("create link error = %v", err)
	}
	mapping, err := store.Create(ctx, &IecDevicePointMapping{
		Station: "station-1", LinkKey: "link-1", Coa: 1, Ioa: 1, PointName: NullableString("旧名称"),
	})
	if err != nil {
		t.Fatalf("create mapping error = %v", err)
	}
	updated, err := store.Update(ctx, mapping.Id, map[string]any{
		"host": " 10.0.0.2 ", "port": 2405, "point_name": "新名称",
	})
	if err != nil {
		t.Fatalf("Update error = %v", err)
	}
	if updated.PointName.String != "新名称" {
		t.Fatalf("updated point_name = %q, want 新名称", updated.PointName.String)
	}
	var got IecLink
	if err := store.db.WithContext(ctx).Where("link_id = ?", link.LinkId).First(&got).Error; err != nil {
		t.Fatalf("reload link error = %v", err)
	}
	if got.Host != "10.0.0.1" || got.Port != 2404 {
		t.Fatalf("link host/port = %q/%d, want unchanged 10.0.0.1/2404", got.Host, got.Port)
	}
}
