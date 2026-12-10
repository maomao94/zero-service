package model

import (
	"context"
	"testing"
	"time"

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

func TestListLinkEndpointsTakesLatestPerLink(t *testing.T) {
	store := newPointMappingTestStore(t)
	ctx := context.Background()

	base := time.Date(2026, 12, 10, 2, 0, 0, 0, time.UTC)
	create := func(station, linkKey, host string, port, ioa int, updateTime time.Time) *IecDevicePointMapping {
		t.Helper()
		mapping, err := store.Create(ctx, &IecDevicePointMapping{
			Station: station, LinkKey: linkKey, Host: host, Port: port,
			Coa: 1, Ioa: ioa, UpdateTime: updateTime,
		})
		if err != nil {
			t.Fatalf("create mapping (%s/%s) error = %v", station, linkKey, err)
		}
		return mapping
	}

	create("station-1", "link-a", "10.0.0.1", 2404, 1, base)
	create("station-1", "link-a", "10.0.0.2", 2405, 2, base.Add(time.Minute))
	create("station-2", "link-b", "10.0.0.3", 2406, 3, base)
	deleted := create("station-2", "link-b", "10.0.0.9", 9999, 4, base.Add(time.Hour))
	create("station-3", "link-c", "", 0, 5, base)

	if err := store.db.WithContext(ctx).Delete(deleted).Error; err != nil {
		t.Fatalf("soft delete mapping error = %v", err)
	}

	endpoints, err := store.ListLinkEndpoints(ctx, "", "")
	if err != nil {
		t.Fatalf("ListLinkEndpoints error = %v", err)
	}
	got := make(map[string]LinkEndpoint, len(endpoints))
	for _, endpoint := range endpoints {
		got[endpoint.StationId+"/"+endpoint.LinkKey] = endpoint
	}
	if len(endpoints) != 2 {
		t.Fatalf("endpoints = %+v, want 2 links (link-c 无 host 不应出现)", endpoints)
	}
	// link-a 取更新更晚的 10.0.0.2:2405
	if ep := got["station-1/link-a"]; ep.Host != "10.0.0.2" || ep.Port != 2405 {
		t.Fatalf("link-a endpoint = %+v, want host 10.0.0.2 port 2405", ep)
	}
	// link-b 最新一条已软删除，应回落到 10.0.0.3:2406
	if ep := got["station-2/link-b"]; ep.Host != "10.0.0.3" || ep.Port != 2406 {
		t.Fatalf("link-b endpoint = %+v, want host 10.0.0.3 port 2406", ep)
	}

	filtered, err := store.ListLinkEndpoints(ctx, "station-1", "")
	if err != nil {
		t.Fatalf("ListLinkEndpoints with station filter error = %v", err)
	}
	if len(filtered) != 1 || filtered[0].LinkKey != "link-a" {
		t.Fatalf("station filter endpoints = %+v, want only link-a", filtered)
	}
}
