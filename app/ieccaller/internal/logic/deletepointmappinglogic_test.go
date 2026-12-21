package logic

import (
	"context"
	"testing"

	"zero-service/app/ieccaller/ieccaller"
	"zero-service/model"
)

func TestDeletePointMappingRemovesRecordAndCache(t *testing.T) {
	svcCtx, store := newPointMappingLogicSvcCtx(t)
	ctx := context.Background()

	mapping, err := store.Create(ctx, &model.IecDevicePointMapping{
		Station: "S1", LinkKey: "link-1", Host: "10.0.0.1", Port: 2404, Coa: 1, Ioa: 1, PointName: model.NullableString("待删除点位"),
	})
	if err != nil {
		t.Fatalf("create mapping: %v", err)
	}
	pointID := mapping.PointId
	// 先回源一次，确保缓存已写入，再验证删除后缓存失效。
	if _, ok, err := store.FindCacheOneByPointID(ctx, pointID); err != nil || !ok {
		t.Fatalf("prime cache = (%v, %v), want (true, nil)", ok, err)
	}

	if _, err := NewDeletePointMappingLogic(ctx, &svcCtx).DeletePointMapping(&ieccaller.DeletePointMappingReq{
		Id: mapping.Id,
	}); err != nil {
		t.Fatalf("DeletePointMapping error = %v", err)
	}

	var count int64
	if err := svcCtx.DB.WithContext(ctx).Unscoped().Model(&model.IecDevicePointMapping{}).
		Where("id = ?", mapping.Id).Count(&count).Error; err != nil {
		t.Fatalf("count mapping: %v", err)
	}
	if count != 0 {
		t.Fatalf("mapping row still exists after delete, count = %d", count)
	}
	if _, ok := store.GetCache(ctx, pointID); ok {
		t.Fatal("cache still hit after delete")
	}

	if _, err := NewDeletePointMappingLogic(ctx, &svcCtx).DeletePointMapping(&ieccaller.DeletePointMappingReq{
		Id: mapping.Id,
	}); err == nil {
		t.Fatal("delete missing mapping error = nil, want error")
	}
}
