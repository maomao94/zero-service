package logic

import (
	"context"
	"database/sql"
	"strings"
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
		DeptCode:     "old-dept",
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
		DeptCode:   "old-dept",
		EnablePush: &zeros,
		PointType:  7,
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
	if got.GetPointType() != 7 {
		t.Fatalf("PointType = %d, want 7", got.GetPointType())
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
	if persisted.DeptCode != "old-dept" {
		t.Fatal("unexpected persisted deptCode")
	}
	if persisted.PointType != 7 {
		t.Fatalf("persisted PointType = %d, want 7", persisted.PointType)
	}

	if _, err := svcCtx.BusinessTypeStore.Create(ctx, &model.IecBusinessType{
		Code: "biz-1", Name: "业务类型1",
	}); err != nil {
		t.Fatalf("create business type: %v", err)
	}
	for _, dept := range []string{"", "  ", strings.Repeat("部", 65)} {
		if _, err := NewUpdatePointMappingLogic(ctx, &svcCtx).UpdatePointMapping(&ieccaller.UpdatePointMappingReq{Id: mapping.Id, PointType: 7, DeptCode: dept}); err == nil || !strings.Contains(err.Error(), "deptCode") {
			t.Fatalf("invalid deptCode: %v", err)
		}
	}
	ones := int32(1)
	filled, err := NewUpdatePointMappingLogic(ctx, &svcCtx).UpdatePointMapping(&ieccaller.UpdatePointMappingReq{
		Id:           mapping.Id,
		DeptCode:     " new-dept ",
		DeviceId:     "dev-1",
		BusinessType: "biz-1",
		PointName:    "新名称",
		Description:  "新备注",
		Ext1:         "normal",
		Ext5:         "tail",
		EnablePush:   &ones,
		PointType:    3,
	})
	if err != nil {
		t.Fatalf("UpdatePointMapping fill error = %v", err)
	}
	if filled.GetMapping().GetDeptCode() != "new-dept" || filled.GetMapping().GetExt1() != "normal" || filled.GetMapping().GetExt5() != "tail" ||
		filled.GetMapping().GetPointName() != "新名称" || filled.GetMapping().GetDescription() != "新备注" ||
		filled.GetMapping().GetPointType() != 3 {
		t.Fatalf("filled mapping = %+v", filled.GetMapping())
	}
}

func TestUpdatePointMappingValidatesBusinessType(t *testing.T) {
	svcCtx, store := newPointMappingLogicSvcCtx(t)
	ctx := context.Background()
	mapping, err := store.Create(ctx, &model.IecDevicePointMapping{
		Station:    "S1",
		LinkKey:    "link-1",
		Coa:        1,
		Ioa:        1,
		EnablePush: 1,
	})
	if err != nil {
		t.Fatalf("create mapping: %v", err)
	}
	if _, err := svcCtx.BusinessTypeStore.Create(ctx, &model.IecBusinessType{Code: "biz-1", Name: "业务1"}); err != nil {
		t.Fatalf("create biz-1: %v", err)
	}
	if _, err := svcCtx.BusinessTypeStore.Create(ctx, &model.IecBusinessType{Code: "biz-disabled", Name: "停用业务"}); err != nil {
		t.Fatalf("create biz-disabled: %v", err)
	}
	if _, err := svcCtx.BusinessTypeStore.UpdateEnabled(ctx, "biz-disabled", false); err != nil {
		t.Fatalf("disable biz-disabled: %v", err)
	}

	update := func(businessType string) (*ieccaller.UpdatePointMappingRes, error) {
		return NewUpdatePointMappingLogic(ctx, &svcCtx).UpdatePointMapping(&ieccaller.UpdatePointMappingReq{
			DeptCode:     "dept-A",
			Id:           mapping.Id,
			BusinessType: businessType,
			PointType:    1,
		})
	}

	for name, tc := range map[string]struct {
		code string
		want string
	}{
		"missing":       {code: "not-exists", want: "不存在"},
		"disabled":      {code: "biz-disabled", want: "已停用"},
		"invalid token": {code: "biz#1", want: "businessType"},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := update(tc.code); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("UpdatePointMapping(%q) error = %v, want %q", tc.code, err, tc.want)
			}
		})
	}

	res, err := update("biz-1")
	if err != nil {
		t.Fatalf("UpdatePointMapping valid business type error = %v", err)
	}
	if res.GetMapping().GetBusinessType() != "biz-1" {
		t.Fatalf("business_type = %q, want biz-1", res.GetMapping().GetBusinessType())
	}
	cleared, err := update("")
	if err != nil {
		t.Fatalf("UpdatePointMapping blank business type error = %v", err)
	}
	if cleared.GetMapping().GetBusinessType() != util.Unassigned {
		t.Fatalf("cleared business_type = %q, want %q", cleared.GetMapping().GetBusinessType(), util.Unassigned)
	}
}

func TestUpdatePointMappingValidatesPointType(t *testing.T) {
	svcCtx, store := newPointMappingLogicSvcCtx(t)
	ctx := context.Background()
	mapping, err := store.Create(ctx, &model.IecDevicePointMapping{
		Station:    "S1",
		LinkKey:    "link-1",
		Coa:        1,
		Ioa:        1,
		PointType:  1,
		EnablePush: 1,
	})
	if err != nil {
		t.Fatalf("create mapping: %v", err)
	}

	for _, invalid := range []int32{0, 13, 21, -1} {
		if _, err := NewUpdatePointMappingLogic(ctx, &svcCtx).UpdatePointMapping(&ieccaller.UpdatePointMappingReq{
			DeptCode:  "dept-A",
			Id:        mapping.Id,
			PointType: invalid,
		}); err == nil || !strings.Contains(err.Error(), "pointType") {
			t.Fatalf("UpdatePointMapping(pointType=%d) error = %v, want pointType error", invalid, err)
		}
	}

	res, err := NewUpdatePointMappingLogic(ctx, &svcCtx).UpdatePointMapping(&ieccaller.UpdatePointMappingReq{
		DeptCode:  "dept-A",
		Id:        mapping.Id,
		PointType: 7,
	})
	if err != nil {
		t.Fatalf("UpdatePointMapping(pointType=7): %v", err)
	}
	if res.GetMapping().GetPointType() != 7 {
		t.Fatalf("PointType = %d, want 7", res.GetMapping().GetPointType())
	}
}
