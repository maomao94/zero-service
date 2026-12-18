package logic

import (
	"context"
	"testing"

	"zero-service/app/ieccaller/ieccaller"
	"zero-service/model"
)

func TestPageListPointMappingFiltersPointTypes(t *testing.T) {
	svcCtx, store := newPointMappingLogicSvcCtx(t)
	ctx := context.Background()

	for i, pointType := range []int{1, 7, 2} {
		if _, err := store.Create(ctx, &model.IecDevicePointMapping{
			Station:   "S1",
			LinkKey:   "link-1",
			Host:      "10.0.0.1",
			Port:      2404,
			Coa:       1,
			Ioa:       i + 1,
			PointType: pointType,
		}); err != nil {
			t.Fatalf("create mapping pointType=%d: %v", pointType, err)
		}
	}

	res, err := NewPageListPointMappingLogic(ctx, &svcCtx).PageListPointMapping(&ieccaller.PageListPointMappingReq{
		Station:    "S1",
		PointTypes: []int32{1, 7},
		PageNum:    1,
		PageSize:   20,
	})
	if err != nil {
		t.Fatalf("PageListPointMapping error: %v", err)
	}
	if res.GetTotal() != 2 || len(res.GetMappings()) != 2 {
		t.Fatalf("PageListPointMapping total=%d len=%d, want 2/2", res.GetTotal(), len(res.GetMappings()))
	}
	for _, mapping := range res.GetMappings() {
		if mapping.GetPointType() != 1 && mapping.GetPointType() != 7 {
			t.Fatalf("unexpected pointType in result: %d", mapping.GetPointType())
		}
	}

	if _, err := NewPageListPointMappingLogic(ctx, &svcCtx).PageListPointMapping(&ieccaller.PageListPointMappingReq{
		Station:    "S1",
		PointTypes: []int32{0},
		PageNum:    1,
		PageSize:   20,
	}); err == nil {
		t.Fatal("expected invalid pointType=0 to be rejected")
	}
}
