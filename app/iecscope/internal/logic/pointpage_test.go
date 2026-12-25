package logic

import (
	"context"
	"testing"

	"zero-service/app/iecscope/iecscope"
	"zero-service/common/dbx"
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

func listPointPageByCursorForTest(
	ctx context.Context,
	store *model.DevicePointMappingStore,
	filter scopeFilter,
	info pointTypeInfo,
	pageSize int,
	cursor *model.PointPageCursor,
) ([]*iecscope.PointItem, string, error) {
	rows, nextPageToken, err := store.ListPointMappingsByCursor(ctx, model.DevicePointMappingFilter{
		Station:       filter.stationID,
		LinkIds:       filter.linkIDs,
		PointIds:      filter.pointIDs,
		DeviceIds:     filter.deviceIDs,
		BusinessTypes: filter.businessTypes,
		PointTypes:    []int{int(info.pointType)},
	}, pageSize, cursor, queryLatestPointCursorPrefix)
	if err != nil {
		return nil, "", err
	}
	points := make([]*iecscope.PointItem, 0, len(rows))
	for i := range rows {
		points = append(points, pointItemFromMapping(&rows[i], info))
	}
	return points, nextPageToken, nil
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
	first, nextToken, err := listPointPageByCursorForTest(ctx, store, filter, info, 1, nil)
	if err != nil {
		t.Fatalf("listPointPageByCursor first: %v", err)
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

	cursor, err := model.DecodePointPageCursor(nextToken, queryLatestPointCursorPrefix)
	if err != nil {
		t.Fatalf("decodePointPageCursor: %v", err)
	}
	if cursor == nil || cursor.Station != "S1" || cursor.LinkKey != "link-1" ||
		cursor.Coa != 1 || cursor.Ioa != 1 ||
		cursor.BusinessType != created[0].BusinessType || cursor.Id != created[0].Id {
		t.Fatalf("cursor = %+v, want mapping %+v", cursor, created[0])
	}
	second, nextToken2, err := listPointPageByCursorForTest(ctx, store, filter, info, 1, cursor)
	if err != nil {
		t.Fatalf("listPointPageByCursor second: %v", err)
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
	filtered, _, err := listPointPageByCursorForTest(ctx, store, scopeFiltered, info, 10, nil)
	if err != nil {
		t.Fatalf("listPointPageByCursor filtered: %v", err)
	}
	if len(filtered) != 1 || filtered[0].GetPointId() != created[1].PointId {
		t.Fatalf("filtered points = %+v, want one %s", filtered, created[1].PointId)
	}

	// 点位类型不匹配时直接返回空，不再扫描时序库。
	otherInfo, err := parsePointType(PointType_POINT_TYPE_DOUBLE_POINT)
	if err != nil {
		t.Fatalf("parsePointType double: %v", err)
	}
	noMatch, nextToken3, err := listPointPageByCursorForTest(ctx, store, filter, otherInfo, 10, nil)
	if err != nil {
		t.Fatalf("listPointPageByCursor other type: %v", err)
	}
	if len(noMatch) != 0 || nextToken3 != "" {
		t.Fatalf("other type page = (%+v, %q), want empty", noMatch, nextToken3)
	}

	if _, err := model.DecodePointPageCursor("not-a-point-id", queryLatestPointCursorPrefix); err == nil {
		t.Fatal("invalid cursor should fail")
	}
	// 旧版单 point_id 游标不再兼容，必须显式按非法游标拒绝。
	if _, err := model.DecodePointPageCursor(dbx.EncodeCursor(created[0].PointId), queryLatestPointCursorPrefix); err == nil {
		t.Fatal("legacy single point_id token should be rejected")
	}

	// 空 token 表示首页。
	if empty, err := model.DecodePointPageCursor("", queryLatestPointCursorPrefix); err != nil || empty != nil {
		t.Fatalf("empty token = (%+v, %v), want (nil, nil)", empty, err)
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
