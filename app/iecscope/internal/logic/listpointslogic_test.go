package logic

import (
	"context"
	"database/sql"
	"testing"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"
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
		PointTypes: []iecscope.PointType{iecscope.PointType_POINT_TYPE_SINGLE_POINT, iecscope.PointType_POINT_TYPE_MEASURED_FLOAT},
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
		if item.GetPointType() != iecscope.PointType_POINT_TYPE_SINGLE_POINT &&
			item.GetPointType() != iecscope.PointType_POINT_TYPE_MEASURED_FLOAT {
			t.Fatalf("unexpected pointType in result: %v", item.GetPointType())
		}
	}

	_, err = NewListPointsLogic(ctx, svcCtx).ListPoints(&iecscope.ListPointsReq{
		StationId:  "S1",
		PointTypes: []iecscope.PointType{iecscope.PointType_POINT_TYPE_UNSPECIFIED},
		PageSize:   10,
		PageNum:    1,
	})
	if err == nil {
		t.Fatal("expected invalid pointType=UNSPECIFIED to be rejected")
	}
}
