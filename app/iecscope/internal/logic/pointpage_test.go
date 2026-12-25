package logic

import (
	"context"
	"testing"

	"zero-service/common/gormx"
	"zero-service/common/iec104/util"
	"zero-service/model"
)

func newPointPageTestStore(t *testing.T) *model.DevicePointMappingStore {
	t.Helper()
	dsn := "file:" + t.TempDir() + "/pointpage.db?_loc=auto&parseTime=true"
	db := gormx.MustOpenWithConf(gormx.Config{DataSource: dsn})
	db.MustAutoMigrate(&model.IecDevice{}, &model.IecDevicePointMapping{}, &model.IecLink{})
	t.Cleanup(func() {
		if sqlDB, err := db.DB.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	return model.NewDevicePointMappingStore(db)
}

func TestListPointPageUsesRelationCursor(t *testing.T) {
	store := newPointPageTestStore(t)
	ctx := context.Background()
	info, err := parsePointType(PointType_POINT_TYPE_MEASURED_FLOAT)
	if err != nil {
		t.Fatalf("parsePointType: %v", err)
	}

	created := []*model.IecDevicePointMapping{}
	inputs := []model.IecDevicePointMapping{
		{Station: "S1", LinkKey: "link-1", Coa: 1, Ioa: 1, PointType: 7, DeviceId: "D1", BusinessType: "telemetry"},
		{Station: "S1", LinkKey: "link-1", Coa: 1, Ioa: 2, PointType: 7, DeviceId: "D1", BusinessType: "telemetry"},
		{Station: "S1", LinkKey: "link-1", Coa: 1, Ioa: 3, PointType: 7, DeviceId: "D2", BusinessType: "telesignal"},
		{Station: "S1", LinkKey: "link-1", Coa: 1, Ioa: 4, PointType: 1, DeviceId: "D1", BusinessType: "telemetry"},
		{Station: "S2", LinkKey: "link-2", Coa: 1, Ioa: 1, PointType: 7, DeviceId: "D1", BusinessType: "telemetry"},
	}
	for i := range inputs {
		m, createErr := store.Create(ctx, &inputs[i])
		if createErr != nil {
			t.Fatalf("create mapping %d: %v", i, createErr)
		}
		created = append(created, m)
	}

	filter := scopeFilter{stationID: "S1", businessTypes: []string{"telemetry"}}
	first, nextToken, err := listPointPage(ctx, store, filter, info, 1, "")
	if err != nil {
		t.Fatalf("listPointPage first: %v", err)
	}
	if len(first) != 1 {
		t.Fatalf("first page len = %d, want 1", len(first))
	}
	if nextToken == "" {
		t.Fatal("first page nextToken empty, want more")
	}
	got := first[0]
	if got.GetPointId() != created[0].PointId || got.GetStationId() != "S1" ||
		got.GetLinkId() != created[0].LinkId || got.GetPointType() != PointType_POINT_TYPE_MEASURED_FLOAT ||
		got.GetValueType() != PointValueType_POINT_VALUE_TYPE_FLOAT ||
		got.GetCoa() != 1 || got.GetIoa() != 1 ||
		got.GetDeviceId() != "D1" || got.GetBusinessType() != "telemetry" {
		t.Fatalf("first point = %+v, mapping = %+v", got, created[0])
	}

	cursor, err := decodeToken(nextToken)
	if err != nil {
		t.Fatalf("decodeToken: %v", err)
	}
	second, nextToken2, err := listPointPage(ctx, store, filter, info, 1, cursor)
	if err != nil {
		t.Fatalf("listPointPage second: %v", err)
	}
	if len(second) != 1 || second[0].GetPointId() != created[1].PointId {
		t.Fatalf("second page = %+v, want point %s", second, created[1].PointId)
	}
	if nextToken2 != "" {
		t.Fatalf("second page nextToken = %q, want empty", nextToken2)
	}

	// 范围过滤条件均应下推到关系库查询。
	scopeFiltered := scopeFilter{
		stationID:     "S1",
		linkIDs:       []string{created[1].LinkId},
		pointIDs:      []string{created[1].PointId},
		deviceIDs:     []string{"D1"},
		businessTypes: []string{"telemetry"},
	}
	filtered, _, err := listPointPage(ctx, store, scopeFiltered, info, 10, "")
	if err != nil {
		t.Fatalf("listPointPage filtered: %v", err)
	}
	if len(filtered) != 1 || filtered[0].GetPointId() != created[1].PointId {
		t.Fatalf("filtered points = %+v, want one %s", filtered, created[1].PointId)
	}

	// 点位类型不匹配时直接返回空，不再扫描时序库。
	otherInfo, err := parsePointType(PointType_POINT_TYPE_DOUBLE_POINT)
	if err != nil {
		t.Fatalf("parsePointType single: %v", err)
	}
	noMatch, nextToken3, err := listPointPage(ctx, store, filter, otherInfo, 10, "")
	if err != nil {
		t.Fatalf("listPointPage other type: %v", err)
	}
	if len(noMatch) != 0 || nextToken3 != "" {
		t.Fatalf("other type page = (%+v, %q), want empty", noMatch, nextToken3)
	}

	if _, _, err := listPointPage(ctx, store, filter, info, 10, "not-a-point-id"); err == nil {
		t.Fatal("invalid cursor should fail")
	}
}

func TestPointItemFromMappingDefaultsAssignment(t *testing.T) {
	info, err := parsePointType(PointType_POINT_TYPE_MEASURED_FLOAT)
	if err != nil {
		t.Fatalf("parsePointType: %v", err)
	}
	item := pointItemFromMapping(&model.IecDevicePointMapping{
		Station: "S1", LinkId: "h1", PointId: util.PointID("h1", 1, 2), Coa: 1, Ioa: 2,
	}, info)
	if item.GetDeviceId() != util.Unassigned || item.GetBusinessType() != util.Unassigned {
		t.Fatalf("defaults = (%q, %q), want (%q, %q)",
			item.GetDeviceId(), item.GetBusinessType(), util.Unassigned, util.Unassigned)
	}
	if item.GetPointType() != PointType_POINT_TYPE_MEASURED_FLOAT {
		t.Fatalf("pointType = %v", item.GetPointType())
	}
}
