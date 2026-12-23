package logic

import (
	"context"
	"database/sql"
	"testing"

	"zero-service/app/ieccaller/ieccaller"
	"zero-service/app/ieccaller/internal/config"
	"zero-service/app/ieccaller/internal/svc"
	"zero-service/common/gormx"
	"zero-service/common/iec104/util"
	"zero-service/model"
)

func newPointMappingLogicSvcCtx(t *testing.T) (svc.ServiceContext, *model.DevicePointMappingStore) {
	t.Helper()
	dsn := "file:" + t.TempDir() + "/pointmapping.db?_loc=auto&parseTime=true"
	db := gormx.MustOpenWithConf(gormx.Config{DataSource: dsn})
	db.MustAutoMigrate(&model.IecDevice{}, &model.IecDevicePointMapping{}, &model.IecLink{}, &model.IecBusinessType{})
	t.Cleanup(func() {
		if sqlDB, err := db.DB.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	store := model.NewDevicePointMappingStore(db)
	return svc.ServiceContext{
		Config:                  config.Config{},
		DB:                      db,
		DevicePointMappingStore: store,
		IecLinkStore:            model.NewIecLinkStore(db),
		IecDeviceStore:          model.NewIecDeviceStore(db),
		BusinessTypeStore:       model.NewBusinessTypeStore(db),
	}, store
}

func TestUpdatePointMappingClearsBlankFields(t *testing.T) {
	svcCtx, store := newPointMappingLogicSvcCtx(t)
	ctx := context.Background()

	if err := svcCtx.DB.WithContext(ctx).Create(&model.IecDevice{
		Station: "S1", DeviceId: "dev-1", DeviceName: "设备1",
	}).Error; err != nil {
		t.Fatalf("create device: %v", err)
	}
	if devices, err := svcCtx.IecDeviceStore.FindByStationDeviceIDs(ctx, "S1", []string{"dev-1"}); err != nil || len(devices) != 1 {
		t.Fatalf("device after create = %v, err = %v", devices, err)
	}
	mapping, err := store.Create(ctx, &model.IecDevicePointMapping{
		Station:      "S1",
		LinkKey:      "link-1",
		Coa:          1,
		Ioa:          1,
		DeviceId:     "dev-1",
		BusinessType: "biz-1",
		PointName:    model.NullableString("旧名称"),
		Description:  sql.NullString{String: "旧备注", Valid: true},
		Ext1:         sql.NullString{String: "alarm", Valid: true},
		Ext2:         sql.NullString{String: "ext2", Valid: true},
		Ext3:         sql.NullString{String: "ext3", Valid: true},
		Ext4:         sql.NullString{String: "ext4", Valid: true},
		Ext5:         sql.NullString{String: "ext5", Valid: true},
		EnablePush:   1,
	})
	if err != nil {
		t.Fatalf("create mapping: %v", err)
	}
	if devices, err := svcCtx.IecDeviceStore.FindByStationDeviceIDs(ctx, "S1", []string{"dev-1"}); err != nil || len(devices) != 1 {
		t.Fatalf("device after mapping create = %v, err = %v", devices, err)
	}

	// 模拟前端整表提交：可选字段留空即清空，设备/业务类型恢复未分配。
	zeros := int32(0)
	res, err := NewUpdatePointMappingLogic(ctx, &svcCtx).UpdatePointMapping(&ieccaller.UpdatePointMappingReq{
		Id:         mapping.Id,
		EnablePush: &zeros,
	})
	if err != nil {
		t.Fatalf("UpdatePointMapping clear error = %v", err)
	}
	if devices, err := svcCtx.IecDeviceStore.FindByStationDeviceIDs(ctx, "S1", []string{"dev-1"}); err != nil || len(devices) != 1 {
		t.Fatalf("device after clear update = %v, err = %v", devices, err)
	}
	got := res.GetMapping()
	if got.GetDeviceId() != util.Unassigned || got.GetBusinessType() != util.Unassigned {
		t.Fatalf("assignments = (%q, %q), want (%q, %q)",
			got.GetDeviceId(), got.GetBusinessType(), util.Unassigned, util.Unassigned)
	}
	if got.GetPointName() != "" || got.GetDescription() != "" ||
		got.GetExt1() != "" || got.GetExt2() != "" || got.GetExt3() != "" || got.GetExt4() != "" || got.GetExt5() != "" {
		t.Fatalf("fields not cleared: name=%q desc=%q ext=%q,%q,%q,%q,%q",
			got.GetPointName(), got.GetDescription(),
			got.GetExt1(), got.GetExt2(), got.GetExt3(), got.GetExt4(), got.GetExt5())
	}
	if got.GetEnablePush() != 0 {
		t.Fatalf("EnablePush = %d, want 0", got.GetEnablePush())
	}

	// 重新查库确认已持久化，再验证填写值（含 ext1）可以覆盖写入。
	persisted, err := store.FindOne(ctx, mapping.Id)
	if err != nil {
		t.Fatalf("reload mapping: %v", err)
	}
	if persisted.DeviceId != util.Unassigned || persisted.BusinessType != util.Unassigned ||
		persisted.PointName.String != "" || persisted.Description.String != "" ||
		persisted.Ext1.String != "" || persisted.Ext2.String != "" ||
		persisted.Ext3.String != "" || persisted.Ext4.String != "" || persisted.Ext5.String != "" {
		t.Fatalf("persisted fields not cleared: %+v", persisted)
	}

	ones := int32(1)
	filled, err := NewUpdatePointMappingLogic(ctx, &svcCtx).UpdatePointMapping(&ieccaller.UpdatePointMappingReq{
		Id:           mapping.Id,
		DeviceId:     "dev-1",
		BusinessType: "biz-1",
		PointName:    "新名称",
		Description:  "新备注",
		Ext1:         "normal",
		Ext5:         "tail",
		EnablePush:   &ones,
	})
	if err != nil {
		t.Fatalf("UpdatePointMapping fill error = %v", err)
	}
	if filled.GetMapping().GetExt1() != "normal" || filled.GetMapping().GetExt5() != "tail" ||
		filled.GetMapping().GetPointName() != "新名称" || filled.GetMapping().GetDescription() != "新备注" {
		t.Fatalf("filled mapping = %+v", filled.GetMapping())
	}
}
