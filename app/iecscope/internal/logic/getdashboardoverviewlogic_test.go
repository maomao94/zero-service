package logic

import (
	"context"
	"testing"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"
	"zero-service/common/gormx"
	"zero-service/common/iec104/util"
	"zero-service/model"
)

func newDashboardOverviewTestContext(t *testing.T) *svc.ServiceContext {
	t.Helper()
	dsn := "file:" + t.TempDir() + "/dashboard.db?_loc=auto&parseTime=true"
	db := gormx.MustOpenWithConf(gormx.Config{DataSource: dsn})
	db.MustAutoMigrate(&model.IecDevice{}, &model.IecDevicePointMapping{}, &model.IecLink{})
	t.Cleanup(func() {
		if sqlDB, err := db.DB.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})

	links := []model.IecLink{
		{Station: "S1", LinkKey: "link-1", LinkId: util.LinkIDFromKey("link-1"), Host: "10.0.0.1", Port: 2404},
		{Station: "S1", LinkKey: "link-2", LinkId: util.LinkIDFromKey("link-2"), Host: "10.0.0.2", Port: 2404},
		{Station: "S2", LinkKey: "link-3", LinkId: util.LinkIDFromKey("link-3"), Host: "10.0.0.3", Port: 2404},
		{Station: "S3", LinkKey: "link-4", LinkId: util.LinkIDFromKey("link-4"), Host: "10.0.0.4", Port: 2404},
	}
	if err := db.Create(&links).Error; err != nil {
		t.Fatalf("create links: %v", err)
	}
	devices := []model.IecDevice{
		{Station: "S1", DeviceId: "D1", DeviceName: "设备1"},
		{Station: "S1", DeviceId: "D2", DeviceName: "设备2"},
		{Station: "S2", DeviceId: "D3", DeviceName: "设备3"},
	}
	if err := db.Create(&devices).Error; err != nil {
		t.Fatalf("create devices: %v", err)
	}
	mappingStore := model.NewDevicePointMappingStore(db)
	points := []struct {
		station string
		linkKey string
		count   int
	}{
		{"S1", "link-1", 2},
		{"S2", "link-3", 3},
		{"S3", "link-4", 1},
	}
	for _, point := range points {
		for i := 1; i <= point.count; i++ {
			if _, err := mappingStore.Create(context.Background(), &model.IecDevicePointMapping{
				Station: point.station, LinkKey: point.linkKey, Coa: 1, Ioa: i,
				DeviceId: util.Unassigned, BusinessType: util.Unassigned,
			}); err != nil {
				t.Fatalf("create mapping %s/%s/%d: %v", point.station, point.linkKey, i, err)
			}
		}
	}

	return &svc.ServiceContext{
		DevicePointMappingStore: mappingStore,
		IecLinkStore:            model.NewIecLinkStore(db),
		IecDeviceStore:          model.NewIecDeviceStore(db),
	}
}

func TestGetDashboardOverviewTotalsAndTopStations(t *testing.T) {
	svcCtx := newDashboardOverviewTestContext(t)
	res, err := NewGetDashboardOverviewLogic(context.Background(), svcCtx).
		GetDashboardOverview(&iecscope.GetDashboardOverviewReq{})
	if err != nil {
		t.Fatalf("GetDashboardOverview: %v", err)
	}
	if res.GetStationCount() != 3 || res.GetLinkCount() != 4 || res.GetPointCount() != 6 || res.GetDeviceCount() != 3 {
		t.Fatalf("totals = %+v, want station=3 link=4 point=6 device=3", res)
	}
	top := res.GetTopStations()
	if len(top) != 3 {
		t.Fatalf("top stations len = %d, want 3", len(top))
	}
	wantStations := []string{"S2", "S1", "S3"}
	wantPoints := []int64{3, 2, 1}
	for i := range wantStations {
		if top[i].GetStationId() != wantStations[i] || top[i].GetPointCount() != wantPoints[i] {
			t.Fatalf("top[%d] = %+v, want station=%s point=%d", i, top[i], wantStations[i], wantPoints[i])
		}
	}
	if top[0].GetLinkCount() != 1 || top[0].GetDeviceCount() != 1 {
		t.Fatalf("top[0] link/device = %d/%d, want 1/1", top[0].GetLinkCount(), top[0].GetDeviceCount())
	}
	if top[1].GetLinkCount() != 2 || top[1].GetDeviceCount() != 2 {
		t.Fatalf("top[1] link/device = %d/%d, want 2/2", top[1].GetLinkCount(), top[1].GetDeviceCount())
	}
}

func TestGetDashboardOverviewTopNAndValidation(t *testing.T) {
	svcCtx := newDashboardOverviewTestContext(t)
	ctx := context.Background()
	res, err := NewGetDashboardOverviewLogic(ctx, svcCtx).
		GetDashboardOverview(&iecscope.GetDashboardOverviewReq{TopN: 2})
	if err != nil {
		t.Fatalf("GetDashboardOverview topN=2: %v", err)
	}
	if len(res.GetTopStations()) != 2 || res.GetTopStations()[0].GetStationId() != "S2" || res.GetTopStations()[1].GetStationId() != "S1" {
		t.Fatalf("topN=2 stations = %+v", res.GetTopStations())
	}
	if res.GetStationCount() != 3 || res.GetPointCount() != 6 {
		t.Fatalf("topN=2 totals = %+v, want full totals", res)
	}
	if _, err := NewGetDashboardOverviewLogic(ctx, svcCtx).
		GetDashboardOverview(&iecscope.GetDashboardOverviewReq{TopN: -1}); err == nil {
		t.Fatal("negative topN error = nil, want validation error")
	}
	if _, err := NewGetDashboardOverviewLogic(ctx, svcCtx).
		GetDashboardOverview(&iecscope.GetDashboardOverviewReq{TopN: maxDashboardTopN + 1}); err == nil {
		t.Fatal("oversized topN error = nil, want validation error")
	}
}
