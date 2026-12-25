package logic

import (
	"context"
	"database/sql"
	"testing"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"
	"zero-service/common/dbx"
	"zero-service/common/gormx"
	"zero-service/model"
)

func TestListPointsReturnsExtFields(t *testing.T) {
	dsn := "file:" + t.TempDir() + "/listpoints.db?_loc=auto&parseTime=true"
	db := gormx.MustOpenWithConf(gormx.Config{DataSource: dsn})
	db.MustAutoMigrate(&model.IecDevice{}, &model.IecDevicePointMapping{}, &model.IecLink{})
	t.Cleanup(func() {
		if sqlDB, err := db.DB.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	store := model.NewDevicePointMappingStore(db)
	svcCtx := &svc.ServiceContext{DevicePointMappingStore: store}
	ctx := context.Background()

	if _, err := model.NewIecDeviceStore(db).Create(ctx, &model.IecDevice{
		Station: "S1", DeviceId: "dev-1", DeviceName: "设备1", DeviceType: "一次设备",
	}); err != nil {
		t.Fatalf("create device: %v", err)
	}
	if _, err := store.Create(ctx, &model.IecDevicePointMapping{
		Station:     "S1",
		LinkKey:     "link-1",
		Coa:         1,
		Ioa:         1,
		DeviceId:    "dev-1",
		PointName:   model.NullableString("点位1"),
		Description: sql.NullString{String: "备注", Valid: true},
		Ext1:        sql.NullString{String: "1", Valid: true},
		Ext2:        sql.NullString{String: "2", Valid: true},
		Ext3:        sql.NullString{String: "3", Valid: true},
		Ext4:        sql.NullString{String: "4", Valid: true},
		Ext5:        sql.NullString{String: "5", Valid: true},
	}); err != nil {
		t.Fatalf("create mapping: %v", err)
	}

	res, err := NewListPointsLogic(ctx, svcCtx).ListPoints(&iecscope.ListPointsReq{
		StationId: "S1",
		PageSize:  10,
		PageNum:   1,
	})
	if err != nil {
		t.Fatalf("ListPoints error: %v", err)
	}
	if len(res.GetItems()) != 1 {
		t.Fatalf("items len = %d, want 1", len(res.GetItems()))
	}
	item := res.GetItems()[0]
	if item.GetDeviceType() != "一次设备" {
		t.Fatalf("device_type = %q, want 一次设备", item.GetDeviceType())
	}
	if item.GetExt1() != "1" || item.GetExt2() != "2" || item.GetExt3() != "3" ||
		item.GetExt4() != "4" || item.GetExt5() != "5" {
		t.Fatalf("ext fields = (%q,%q,%q,%q,%q), want (1,2,3,4,5)",
			item.GetExt1(), item.GetExt2(), item.GetExt3(), item.GetExt4(), item.GetExt5())
	}
}

func TestListPointsFiltersPointTypes(t *testing.T) {
	dsn := "file:" + t.TempDir() + "/listpoints-type.db?_loc=auto&parseTime=true"
	db := gormx.MustOpenWithConf(gormx.Config{DataSource: dsn})
	db.MustAutoMigrate(&model.IecDevice{}, &model.IecDevicePointMapping{}, &model.IecLink{})
	t.Cleanup(func() {
		if sqlDB, err := db.DB.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	store := model.NewDevicePointMappingStore(db)
	svcCtx := &svc.ServiceContext{DevicePointMappingStore: store}
	ctx := context.Background()

	for i, pointType := range []int{1, 7, 2} {
		if _, err := store.Create(ctx, &model.IecDevicePointMapping{
			Station:   "S1",
			LinkKey:   "link-1",
			Coa:       1,
			Ioa:       i + 1,
			PointType: pointType,
		}); err != nil {
			t.Fatalf("create mapping pointType=%d: %v", pointType, err)
		}
	}

	res, err := NewListPointsLogic(ctx, svcCtx).ListPoints(&iecscope.ListPointsReq{
		StationId:  "S1",
		PointTypes: []PointType{PointType_POINT_TYPE_SINGLE_POINT, PointType_POINT_TYPE_MEASURED_FLOAT},
		PageSize:   10,
		PageNum:    1,
	})
	if err != nil {
		t.Fatalf("ListPoints error: %v", err)
	}
	if res.GetTotal() != 2 || len(res.GetItems()) != 2 {
		t.Fatalf("ListPoints total=%d len=%d, want 2/2", res.GetTotal(), len(res.GetItems()))
	}
	for _, item := range res.GetItems() {
		if item.GetPointType() != PointType_POINT_TYPE_SINGLE_POINT &&
			item.GetPointType() != PointType_POINT_TYPE_MEASURED_FLOAT {
			t.Fatalf("unexpected pointType in result: %v", item.GetPointType())
		}
	}

	_, err = NewListPointsLogic(ctx, svcCtx).ListPoints(&iecscope.ListPointsReq{
		StationId:  "S1",
		PointTypes: []PointType{PointType_POINT_TYPE_UNSPECIFIED},
		PageSize:   10,
		PageNum:    1,
	})
	if err == nil {
		t.Fatal("expected invalid pointType=UNSPECIFIED to be rejected")
	}
}

func newCursorLogicTestContext(t *testing.T) (*svc.ServiceContext, context.Context) {
	t.Helper()
	dsn := "file:" + t.TempDir() + "/cursorlogic.db?_loc=auto&parseTime=true"
	db := gormx.MustOpenWithConf(gormx.Config{DataSource: dsn})
	db.MustAutoMigrate(&model.IecDevice{}, &model.IecDevicePointMapping{}, &model.IecLink{})
	t.Cleanup(func() {
		if sqlDB, err := db.DB.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	return &svc.ServiceContext{
		DevicePointMappingStore: model.NewDevicePointMappingStore(db),
		IecDeviceStore:          model.NewIecDeviceStore(db),
	}, context.Background()
}

func TestListPointsByCursorPaginatesAllRows(t *testing.T) {
	svcCtx, ctx := newCursorLogicTestContext(t)
	store := svcCtx.DevicePointMappingStore
	if _, err := svcCtx.IecDeviceStore.Create(ctx, &model.IecDevice{
		Station: "S1", DeviceId: "D1", DeviceName: "设备1", DeviceType: "一次设备",
	}); err != nil {
		t.Fatalf("create device: %v", err)
	}
	inputs := []model.IecDevicePointMapping{
		{Station: "S1", LinkKey: "link-a", Coa: 1, Ioa: 1, DeviceId: "D1", BusinessType: "telemetry"},
		{Station: "S1", LinkKey: "link-a", Coa: 1, Ioa: 2, DeviceId: "D1", BusinessType: "telemetry"},
		{Station: "S1", LinkKey: "link-a", Coa: 1, Ioa: 3, DeviceId: "D1", BusinessType: "telesignal"},
		{Station: "S1", LinkKey: "link-b", Coa: 2, Ioa: 1, DeviceId: "D1", BusinessType: "telemetry"},
		{Station: "S2", LinkKey: "link-c", Coa: 1, Ioa: 1, DeviceId: "D2", BusinessType: "telemetry"},
	}
	for i := range inputs {
		if _, err := store.Create(ctx, &inputs[i]); err != nil {
			t.Fatalf("create mapping %d: %v", i, err)
		}
	}

	var got []*iecscope.PointMappingItem
	token := ""
	pages := 0
	for {
		res, err := NewListPointsByCursorLogic(ctx, svcCtx).ListPointsByCursor(&iecscope.ListPointsByCursorReq{
			StationId: "S1",
			PageSize:  2,
			PageToken: token,
		})
		if err != nil {
			t.Fatalf("ListPointsByCursor page %d: %v", pages, err)
		}
		pages++
		got = append(got, res.GetItems()...)
		if res.GetNextPageToken() == "" {
			break
		}
		token = res.GetNextPageToken()
		if pages > 5 {
			t.Fatal("ListPointsByCursor pagination did not terminate")
		}
	}
	if pages != 2 {
		t.Fatalf("pages = %d, want 2", pages)
	}
	if len(got) != 4 {
		t.Fatalf("items = %d, want 4", len(got))
	}
	seen := make(map[string]struct{}, len(got))
	for i, item := range got {
		if _, dup := seen[item.GetPointId()]; dup {
			t.Fatalf("duplicate point %s", item.GetPointId())
		}
		seen[item.GetPointId()] = struct{}{}
		if item.GetStationId() != "S1" {
			t.Fatalf("item[%d] station = %q, want S1", i, item.GetStationId())
		}
	}
	if got[0].GetBusinessType() != "telemetry" || got[1].GetBusinessType() != "telemetry" ||
		got[2].GetDeviceName() != "设备1" || got[3].GetDeviceType() != "一次设备" {
		t.Fatalf("unexpected items: %+v", got)
	}

	// 非法/串接口游标应显式拒绝。
	if _, err := NewListPointsByCursorLogic(ctx, svcCtx).ListPointsByCursor(&iecscope.ListPointsByCursorReq{
		StationId: "S1",
		PageToken: dbx.EncodeCursor("legacy-token"),
	}); err == nil {
		t.Fatal("invalid pageToken should be rejected")
	}
	if _, err := NewListPointsByCursorLogic(ctx, svcCtx).ListPointsByCursor(&iecscope.ListPointsByCursorReq{
		StationId: "S1",
		PageToken: "invalid-token",
	}); err == nil {
		t.Fatal("malformed pageToken should be rejected")
	}
	if _, err := NewListPointsByCursorLogic(ctx, svcCtx).ListPointsByCursor(&iecscope.ListPointsByCursorReq{
		PageSize: 201,
	}); err == nil {
		t.Fatal("pageSize over max should be rejected")
	}
}

func TestListDevicesByCursorPaginatesAllRows(t *testing.T) {
	svcCtx, ctx := newCursorLogicTestContext(t)
	devices := []model.IecDevice{
		{Station: "S1", DeviceId: "D1", DeviceName: "设备1", DeviceType: "一次设备"},
		{Station: "S1", DeviceId: "D2", DeviceName: "设备2", DeviceType: "二次装置"},
		{Station: "S1", DeviceId: "D3", DeviceName: "设备3", DeviceType: "一次设备"},
		{Station: "S2", DeviceId: "D4", DeviceName: "设备4", DeviceType: "一次设备"},
	}
	for i := range devices {
		if _, err := svcCtx.IecDeviceStore.Create(ctx, &devices[i]); err != nil {
			t.Fatalf("create device %d: %v", i, err)
		}
	}
	if _, err := svcCtx.DevicePointMappingStore.Create(ctx, &model.IecDevicePointMapping{
		Station: "S1", LinkKey: "link-a", Coa: 1, Ioa: 1, DeviceId: "D1", BusinessType: "telemetry",
	}); err != nil {
		t.Fatalf("create mapping: %v", err)
	}

	var got []*iecscope.DeviceItem
	token := ""
	pages := 0
	for {
		res, err := NewListDevicesByCursorLogic(ctx, svcCtx).ListDevicesByCursor(&iecscope.ListDevicesByCursorReq{
			StationId: "S1",
			PageSize:  2,
			PageToken: token,
		})
		if err != nil {
			t.Fatalf("ListDevicesByCursor page %d: %v", pages, err)
		}
		pages++
		got = append(got, res.GetItems()...)
		if res.GetNextPageToken() == "" {
			break
		}
		token = res.GetNextPageToken()
		if pages > 5 {
			t.Fatal("ListDevicesByCursor pagination did not terminate")
		}
	}
	if pages != 2 {
		t.Fatalf("pages = %d, want 2", pages)
	}
	if len(got) != 3 {
		t.Fatalf("items = %d, want 3", len(got))
	}
	if got[0].GetDeviceId() != "D1" || got[1].GetDeviceId() != "D2" || got[2].GetDeviceId() != "D3" {
		t.Fatalf("device order = %s,%s,%s", got[0].GetDeviceId(), got[1].GetDeviceId(), got[2].GetDeviceId())
	}
	if got[0].GetPointCount() != 1 || got[1].GetPointCount() != 0 {
		t.Fatalf("point counts = %d,%d", got[0].GetPointCount(), got[1].GetPointCount())
	}

	// 关键字过滤 + 非法游标校验。
	filtered, err := NewListDevicesByCursorLogic(ctx, svcCtx).ListDevicesByCursor(&iecscope.ListDevicesByCursorReq{
		StationId: "S1",
		Keyword:   "设备2",
	})
	if err != nil {
		t.Fatalf("ListDevicesByCursor keyword: %v", err)
	}
	if len(filtered.GetItems()) != 1 || filtered.GetItems()[0].GetDeviceId() != "D2" {
		t.Fatalf("keyword items = %+v, want D2", filtered.GetItems())
	}
	if _, err := NewListDevicesByCursorLogic(ctx, svcCtx).ListDevicesByCursor(&iecscope.ListDevicesByCursorReq{
		StationId: "S1",
		PageToken: "invalid-token",
	}); err == nil {
		t.Fatal("invalid pageToken should be rejected")
	}
	if _, err := NewListDevicesByCursorLogic(ctx, svcCtx).ListDevicesByCursor(&iecscope.ListDevicesByCursorReq{
		PageSize: 201,
	}); err == nil {
		t.Fatal("pageSize over max should be rejected")
	}
}
