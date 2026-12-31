package logic

import (
	"context"
	"strings"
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
			DeptCode:   " dept-A ",
			Station:    "S1",
			LinkKey:    "link-1",
			Coa:        1,
			Ioa:        1,
			PointType:  1,
			EnablePush: 1,
		}
	}
	// 链路不存在时创建点位映射应失败。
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
	if res.GetMapping().GetDeptCode() != "dept-A" || res.GetMapping().GetStation() != "S1" || res.GetMapping().GetLinkId() != util.LinkIDFromKey("link-1") || res.GetMapping().GetPointType() != 1 {
		t.Fatalf("created mapping = %+v", res.GetMapping())
	}

	for name, mutate := range map[string]func(*ieccaller.CreatePointMappingReq){
		"blank dept":            func(r *ieccaller.CreatePointMappingReq) { r.DeptCode = "  " },
		"long dept":             func(r *ieccaller.CreatePointMappingReq) { r.DeptCode = strings.Repeat("部", 65) },
		"invalid station hash":  func(r *ieccaller.CreatePointMappingReq) { r.Station = "S1#" },
		"invalid station space": func(r *ieccaller.CreatePointMappingReq) { r.Station = "S 1" },
		"invalid device id":     func(r *ieccaller.CreatePointMappingReq) { r.DeviceId = "dev#1" },
		"coa zero":              func(r *ieccaller.CreatePointMappingReq) { r.Coa = 0 },
		"coa too big":           func(r *ieccaller.CreatePointMappingReq) { r.Coa = 65536 },
		"ioa negative":          func(r *ieccaller.CreatePointMappingReq) { r.Ioa = -1 },
		"ioa too big":           func(r *ieccaller.CreatePointMappingReq) { r.Ioa = 0x1000000 },
		"point type missing":    func(r *ieccaller.CreatePointMappingReq) { r.PointType = 0 },
		"point type control":    func(r *ieccaller.CreatePointMappingReq) { r.PointType = 13 },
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

func TestCreatePointMappingValidatesBusinessType(t *testing.T) {
	svcCtx, _ := newPointMappingLogicSvcCtx(t)
	ctx := context.Background()
	if _, err := svcCtx.IecLinkStore.UpsertFromClient(ctx, model.IecLinkSeed{
		Station: "S1", LinkKey: "link-1", LinkId: util.LinkIDFromKey("link-1"), Host: "10.0.0.1", Port: 2404,
	}); err != nil {
		t.Fatalf("seed link: %v", err)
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

	create := func(ioa int64, businessType string) (*ieccaller.CreatePointMappingRes, error) {
		return NewCreatePointMappingLogic(ctx, &svcCtx).CreatePointMapping(&ieccaller.CreatePointMappingReq{
			DeptCode:     " dept-A ",
			Station:      "S1",
			LinkKey:      "link-1",
			Coa:          1,
			Ioa:          ioa,
			PointType:    2,
			EnablePush:   1,
			BusinessType: businessType,
		})
	}

	for name, tc := range map[string]struct {
		ioa  int64
		code string
		want string
	}{
		"missing":       {ioa: 1, code: "not-exists", want: "不存在"},
		"disabled":      {ioa: 2, code: "biz-disabled", want: "已停用"},
		"invalid token": {ioa: 3, code: "biz#1", want: "businessType"},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := create(tc.ioa, tc.code); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("CreatePointMapping(%q) error = %v, want %q", tc.code, err, tc.want)
			}
		})
	}

	res, err := create(4, "biz-1")
	if err != nil {
		t.Fatalf("CreatePointMapping valid business type error = %v", err)
	}
	if res.GetMapping().GetBusinessType() != "biz-1" {
		t.Fatalf("business_type = %q, want biz-1", res.GetMapping().GetBusinessType())
	}
	blank, err := create(5, "")
	if err != nil {
		t.Fatalf("CreatePointMapping blank business type error = %v", err)
	}
	if blank.GetMapping().GetBusinessType() != util.Unassigned {
		t.Fatalf("blank business_type = %q, want %q", blank.GetMapping().GetBusinessType(), util.Unassigned)
	}
}
