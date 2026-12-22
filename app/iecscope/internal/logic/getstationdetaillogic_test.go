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

func TestGetStationDetailCountsLinksFromLinkTable(t *testing.T) {
	dsn := "file:" + t.TempDir() + "/stationdetail.db?_loc=auto&parseTime=true"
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
	}
	if err := db.Create(&links).Error; err != nil {
		t.Fatalf("create links: %v", err)
	}
	if err := db.Create(&model.IecDevicePointMapping{
		Station: "S1", LinkKey: "link-1", LinkId: util.LinkIDFromKey("link-1"),
		Coa: 1, Ioa: 1, DeviceId: util.Unassigned, BusinessType: util.Unassigned,
	}).Error; err != nil {
		t.Fatalf("create mapping: %v", err)
	}
	svcCtx := &svc.ServiceContext{
		DevicePointMappingStore: model.NewDevicePointMappingStore(db),
		IecLinkStore:            model.NewIecLinkStore(db),
		IecDeviceStore:          model.NewIecDeviceStore(db),
	}
	res, err := NewGetStationDetailLogic(context.Background(), svcCtx).
		GetStationDetail(&iecscope.GetStationDetailReq{StationId: "S1"})
	if err != nil {
		t.Fatalf("GetStationDetail: %v", err)
	}
	if res.GetLinkCount() != 2 {
		t.Fatalf("LinkCount = %d, want 2 (links include zero-point link)", res.GetLinkCount())
	}
	if res.GetPointCount() != 1 {
		t.Fatalf("PointCount = %d, want 1", res.GetPointCount())
	}
}
