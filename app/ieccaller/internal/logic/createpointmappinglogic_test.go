package logic

import (
	"context"
	"testing"

	"zero-service/app/ieccaller/ieccaller"
	"zero-service/common/iec104/util"
	"zero-service/model"
)

func TestCreatePointMappingValidatesLinkAndRequiredFields(t *testing.T) {
	svcCtx, _ := newPointMappingLogicSvcCtx(t)
	ctx := context.Background()

	req := func() *ieccaller.CreatePointMappingReq {
		return &ieccaller.CreatePointMappingReq{
			Station:    "S1",
			LinkKey:    "link-1",
			Coa:        1,
			Ioa:        1,
			EnablePush: 1,
		}
	}
	// 装置不存在时创建点位映射应失败。
	if _, err := NewCreatePointMappingLogic(ctx, &svcCtx).CreatePointMapping(req()); err == nil {
		t.Fatal("CreatePointMapping without link error = nil, want error")
	}
	if _, err := svcCtx.IecLinkStore.UpsertFromClient(ctx, model.IecLinkSeed{
		Station: "S1", LinkKey: "link-1", LinkId: util.LinkIDFromKey("link-1"), Host: "10.0.0.1", Port: 2404,
	}); err != nil {
		t.Fatalf("seed link error = %v", err)
	}
	res, err := NewCreatePointMappingLogic(ctx, &svcCtx).CreatePointMapping(req())
	if err != nil {
		t.Fatalf("CreatePointMapping error = %v", err)
	}
	if res.GetMapping().GetStation() != "S1" || res.GetMapping().GetLinkId() != util.LinkIDFromKey("link-1") {
		t.Fatalf("created mapping = %+v", res.GetMapping())
	}

	for name, mutate := range map[string]func(*ieccaller.CreatePointMappingReq){
		"invalid station hash":  func(r *ieccaller.CreatePointMappingReq) { r.Station = "S1#" },
		"invalid station space": func(r *ieccaller.CreatePointMappingReq) { r.Station = "S 1" },
		"invalid device id":     func(r *ieccaller.CreatePointMappingReq) { r.DeviceId = "dev#1" },
		"coa zero":              func(r *ieccaller.CreatePointMappingReq) { r.Coa = 0 },
		"coa too big":           func(r *ieccaller.CreatePointMappingReq) { r.Coa = 65536 },
		"ioa negative":          func(r *ieccaller.CreatePointMappingReq) { r.Ioa = -1 },
		"ioa too big":           func(r *ieccaller.CreatePointMappingReq) { r.Ioa = 0x1000000 },
	} {
		t.Run(name, func(t *testing.T) {
			r := req()
			r.Ioa = 2
			mutate(r)
			if _, err := NewCreatePointMappingLogic(ctx, &svcCtx).CreatePointMapping(r); err == nil {
				t.Fatalf("CreatePointMapping error = nil, want error")
			}
		})
	}
}
