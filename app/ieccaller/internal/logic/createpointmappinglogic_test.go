package logic

import (
	"context"
	"testing"

	"zero-service/app/ieccaller/ieccaller"
)

func TestCreatePointMappingValidatesHostAndPort(t *testing.T) {
	svcCtx, _ := newPointMappingLogicSvcCtx(t)
	ctx := context.Background()

	req := func() *ieccaller.CreatePointMappingReq {
		return &ieccaller.CreatePointMappingReq{
			Station:    "S1",
			LinkKey:    "link-1",
			Host:       " 10.0.0.1 ",
			Port:       2404,
			Coa:        1,
			Ioa:        1,
			EnablePush: 1,
		}
	}
	res, err := NewCreatePointMappingLogic(ctx, &svcCtx).CreatePointMapping(req())
	if err != nil {
		t.Fatalf("CreatePointMapping error = %v", err)
	}
	if res.GetMapping().GetHost() != "10.0.0.1" || res.GetMapping().GetPort() != 2404 {
		t.Fatalf("created host/port = %q/%d, want 10.0.0.1/2404", res.GetMapping().GetHost(), res.GetMapping().GetPort())
	}

	for name, mutate := range map[string]func(*ieccaller.CreatePointMappingReq){
		"invalid station hash":  func(r *ieccaller.CreatePointMappingReq) { r.Station = "S1#" },
		"invalid station space": func(r *ieccaller.CreatePointMappingReq) { r.Station = "S 1" },
		"invalid device id":     func(r *ieccaller.CreatePointMappingReq) { r.DeviceId = "dev#1" },
		"blank host":            func(r *ieccaller.CreatePointMappingReq) { r.Host = "  " },
		"port zero":             func(r *ieccaller.CreatePointMappingReq) { r.Port = 0 },
		"port too big":          func(r *ieccaller.CreatePointMappingReq) { r.Port = 65536 },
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
