package model

import (
	"context"
	"testing"

	"zero-service/common/gormx"
	"zero-service/common/iec104/util"
)

func newPointMappingTestStore(t *testing.T) *DevicePointMappingStore {
	t.Helper()
	dsn := "file:" + t.TempDir() + "/mapping.db?_loc=auto&parseTime=true"
	db := gormx.MustOpenWithConf(gormx.Config{DataSource: dsn})
	db.MustAutoMigrate(&IecDevice{}, &IecDevicePointMapping{})
	t.Cleanup(func() {
		if sqlDB, err := db.DB.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	return NewDevicePointMappingStore(db)
}

func TestEnsureByAddrFillsAssignmentDefaults(t *testing.T) {
	store := newPointMappingTestStore(t)
	ctx := context.Background()

	mapping, err := store.EnsureByAddr(ctx, PointMappingSeed{
		Station: "station-1",
		LinkKey: "link-1",
		Coa:     1,
		Ioa:     100,
	})
	if err != nil {
		t.Fatalf("EnsureByAddr error = %v", err)
	}
	if mapping.DeviceId != util.Unassigned {
		t.Fatalf("DeviceId = %q, want %q", mapping.DeviceId, util.Unassigned)
	}
	if mapping.BusinessType != util.Unassigned {
		t.Fatalf("BusinessType = %q, want %q", mapping.BusinessType, util.Unassigned)
	}

	var got IecDevicePointMapping
	if err := store.db.WithContext(ctx).Where("id = ?", mapping.Id).First(&got).Error; err != nil {
		t.Fatalf("find mapping error = %v", err)
	}
	if got.DeviceId != util.Unassigned || got.BusinessType != util.Unassigned {
		t.Fatalf("persisted defaults = (%q, %q), want (%q, %q)",
			got.DeviceId, got.BusinessType, util.Unassigned, util.Unassigned)
	}
}

func TestToPointMappingFillsAssignmentDefaults(t *testing.T) {
	pm := (&IecDevicePointMapping{}).ToPointMapping()
	if pm.DeviceId != util.Unassigned || pm.BusinessType != util.Unassigned {
		t.Fatalf("point mapping defaults = (%q, %q), want (%q, %q)",
			pm.DeviceId, pm.BusinessType, util.Unassigned, util.Unassigned)
	}
}
