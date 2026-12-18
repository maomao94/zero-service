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
	db.MustAutoMigrate(&model.IecDevice{}, &model.IecDevicePointMapping{})
	t.Cleanup(func() {
		if sqlDB, err := db.DB.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	store := model.NewDevicePointMappingStore(db)
	svcCtx := &svc.ServiceContext{DevicePointMappingStore: store}
	ctx := context.Background()

	if _, err := store.Create(ctx, &model.IecDevicePointMapping{
		Station:     "S1",
		LinkKey:     "link-1",
		Coa:         1,
		Ioa:         1,
		PointName:   "点位1",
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
	if item.GetExt1() != "1" || item.GetExt2() != "2" || item.GetExt3() != "3" ||
		item.GetExt4() != "4" || item.GetExt5() != "5" {
		t.Fatalf("ext fields = (%q,%q,%q,%q,%q), want (1,2,3,4,5)",
			item.GetExt1(), item.GetExt2(), item.GetExt3(), item.GetExt4(), item.GetExt5())
	}
}
