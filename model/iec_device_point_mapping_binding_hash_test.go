package model

import (
	"context"
	"testing"

	"zero-service/common/iec104/util"
)

func TestPointMappingBindingHashLifecycle(t *testing.T) {
	store := newPointMappingTestStore(t)
	ctx := context.Background()

	mapping, err := store.CreatePm(ctx, PointMappingSeed{
		Station:   "station-1",
		LinkKey:   "link-1",
		Coa:       1,
		Ioa:       100,
		PointType: 1,
	})
	if err != nil {
		t.Fatalf("CreatePm error = %v", err)
	}
	wantHash := util.BindingHash(mapping.PointId, util.Unassigned, util.Unassigned)
	if mapping.BindingHash == "" || mapping.BindingHash != wantHash {
		t.Fatalf("BindingHash = %q, want %q", mapping.BindingHash, wantHash)
	}

	// 仅修改展示字段不改变绑定指纹。
	renamed, err := store.Update(ctx, mapping.Id, map[string]any{"point_name": "新名称"})
	if err != nil {
		t.Fatalf("Update point_name error = %v", err)
	}
	if renamed.BindingHash != wantHash {
		t.Fatalf("BindingHash after rename = %q, want %q", renamed.BindingHash, wantHash)
	}

	// 修改设备/业务类型后重算绑定指纹。
	changed, err := store.Update(ctx, mapping.Id, map[string]any{
		"device_id":     "device-1",
		"business_type": "alarm",
	})
	if err != nil {
		t.Fatalf("Update binding error = %v", err)
	}
	wantChanged := util.BindingHash(mapping.PointId, "device-1", "alarm")
	if changed.BindingHash != wantChanged {
		t.Fatalf("BindingHash after binding change = %q, want %q", changed.BindingHash, wantChanged)
	}
	if changed.BindingHash == wantHash {
		t.Fatal("BindingHash did not change after binding fields changed")
	}
}

func TestBatchUpdateByPointIDsRecomputesBindingHash(t *testing.T) {
	store := newPointMappingTestStore(t)
	ctx := context.Background()

	first, err := store.Create(ctx, &IecDevicePointMapping{
		Station: "station-1", LinkKey: "link-1", Coa: 1, Ioa: 100, PointType: 1,
	})
	if err != nil {
		t.Fatalf("create first mapping: %v", err)
	}
	second, err := store.Create(ctx, &IecDevicePointMapping{
		Station: "station-1", LinkKey: "link-1", Coa: 1, Ioa: 101, PointType: 1,
	})
	if err != nil {
		t.Fatalf("create second mapping: %v", err)
	}

	affected, err := store.BatchUpdateByPointIDs(ctx, "station-1",
		[]string{first.PointId, second.PointId},
		map[string]any{"device_id": "device-1"})
	if err != nil {
		t.Fatalf("BatchUpdateByPointIDs error = %v", err)
	}
	if affected != 2 {
		t.Fatalf("affected = %d, want 2", affected)
	}

	for _, pointID := range []string{first.PointId, second.PointId} {
		got, err := store.FindOneByPointID(ctx, pointID)
		if err != nil {
			t.Fatalf("FindOneByPointID(%s): %v", pointID, err)
		}
		want := util.BindingHash(pointID, "device-1", util.Unassigned)
		if got.BindingHash != want {
			t.Fatalf("point %s BindingHash = %q, want %q", pointID, got.BindingHash, want)
		}
	}
}
