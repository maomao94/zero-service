package logic

import (
	"context"
	"strings"
	"testing"

	"zero-service/app/ieccaller/ieccaller"
	"zero-service/app/ieccaller/internal/svc"
	"zero-service/common/authctx"
	"zero-service/common/iec104/util"
	"zero-service/model"
)

func seedDeviceForBinding(t *testing.T, svcCtx *svc.ServiceContext, station, deviceID string) {
	t.Helper()
	if _, err := svcCtx.IecDeviceStore.Create(context.Background(), &model.IecDevice{
		Station:    station,
		DeviceId:   deviceID,
		DeviceName: "设备-" + deviceID,
	}); err != nil {
		t.Fatalf("create device %s: %v", deviceID, err)
	}
}

func seedPointForBinding(t *testing.T, svcCtx *svc.ServiceContext, station string, ioa int, deviceID, businessType string) *model.IecDevicePointMapping {
	t.Helper()
	mapping, err := svcCtx.DevicePointMappingStore.Create(context.Background(), &model.IecDevicePointMapping{
		Station:      station,
		LinkKey:      "link-1",
		Coa:          1,
		Ioa:          ioa,
		DeviceId:     deviceID,
		BusinessType: businessType,
		PointName:    model.NullableString("点位"),
	})
	if err != nil {
		t.Fatalf("create point ioa=%d: %v", ioa, err)
	}
	return mapping
}

func seedBusinessType(t *testing.T, svcCtx *svc.ServiceContext, code string) {
	t.Helper()
	if _, err := svcCtx.BusinessTypeStore.Create(context.Background(), &model.IecBusinessType{
		Code: code,
		Name: "类型-" + code,
	}); err != nil {
		t.Fatalf("create business type %s: %v", code, err)
	}
}

func loadMapping(t *testing.T, svcCtx *svc.ServiceContext, pointID string) *model.IecDevicePointMapping {
	t.Helper()
	m, err := svcCtx.DevicePointMappingStore.FindOneByPointID(context.Background(), pointID)
	if err != nil {
		t.Fatalf("find mapping %s: %v", pointID, err)
	}
	return m
}

func TestBindDevicePointsSuccessPreservesBusinessTypeAndClearsCache(t *testing.T) {
	svcCtx, store := newPointMappingLogicSvcCtx(t)
	seedDeviceForBinding(t, &svcCtx, "S1", "dev-1")
	p1 := seedPointForBinding(t, &svcCtx, "S1", 1, "", "")
	p2 := seedPointForBinding(t, &svcCtx, "S1", 2, "", "biz-1")

	// 预热 p1 缓存，验证绑定后缓存失效。
	if _, ok, err := store.FindCacheOneByPointID(context.Background(), p1.PointId); err != nil || !ok {
		t.Fatalf("prime cache = (%v, %v), want (true, nil)", ok, err)
	}

	ctx := authctx.WithUserID(context.Background(), "user-1")
	if _, err := NewBindDevicePointsLogic(ctx, &svcCtx).BindDevicePoints(&ieccaller.BindDevicePointsReq{
		Station:  "S1",
		DeviceId: "dev-1",
		PointIds: []string{p1.PointId, p2.PointId},
	}); err != nil {
		t.Fatalf("BindDevicePoints error = %v", err)
	}

	got1 := loadMapping(t, &svcCtx, p1.PointId)
	if got1.DeviceId != "dev-1" || got1.BusinessType != util.Unassigned {
		t.Fatalf("p1 assignments = (%q, %q), want (dev-1, %q)", got1.DeviceId, got1.BusinessType, util.Unassigned)
	}
	if got1.UpdateUser != "user-1" {
		t.Fatalf("p1 update_user = %q, want user-1", got1.UpdateUser)
	}
	got2 := loadMapping(t, &svcCtx, p2.PointId)
	if got2.DeviceId != "dev-1" || got2.BusinessType != "biz-1" {
		t.Fatalf("p2 assignments = (%q, %q), want (dev-1, biz-1)", got2.DeviceId, got2.BusinessType)
	}
	if _, ok := store.GetCache(context.Background(), p1.PointId); ok {
		t.Fatal("p1 cache still hit after bind")
	}
}

func TestBindDevicePointsRejectsCrossStationWithoutPartialUpdate(t *testing.T) {
	svcCtx, _ := newPointMappingLogicSvcCtx(t)
	seedDeviceForBinding(t, &svcCtx, "S1", "dev-1")
	p1 := seedPointForBinding(t, &svcCtx, "S1", 1, "", "")
	p2 := seedPointForBinding(t, &svcCtx, "S2", 2, "", "")

	_, err := NewBindDevicePointsLogic(context.Background(), &svcCtx).BindDevicePoints(&ieccaller.BindDevicePointsReq{
		Station:  "S1",
		DeviceId: "dev-1",
		PointIds: []string{p1.PointId, p2.PointId},
	})
	if err == nil || !strings.Contains(err.Error(), "禁止跨场站") {
		t.Fatalf("error = %v, want cross-station rejection", err)
	}
	if got := loadMapping(t, &svcCtx, p1.PointId); got.DeviceId != util.Unassigned {
		t.Fatalf("p1 device_id = %q, want %q", got.DeviceId, util.Unassigned)
	}
}

func TestBindDevicePointsRejectsAlreadyBoundPoint(t *testing.T) {
	svcCtx, _ := newPointMappingLogicSvcCtx(t)
	seedDeviceForBinding(t, &svcCtx, "S1", "dev-1")
	seedDeviceForBinding(t, &svcCtx, "S1", "dev-2")
	p1 := seedPointForBinding(t, &svcCtx, "S1", 1, "", "")
	p2 := seedPointForBinding(t, &svcCtx, "S1", 2, "dev-2", "")

	_, err := NewBindDevicePointsLogic(context.Background(), &svcCtx).BindDevicePoints(&ieccaller.BindDevicePointsReq{
		Station:  "S1",
		DeviceId: "dev-1",
		PointIds: []string{p1.PointId, p2.PointId},
	})
	if err == nil {
		t.Fatal("BindDevicePoints error = nil, want already-bound rejection")
	}
	if got := loadMapping(t, &svcCtx, p1.PointId); got.DeviceId != util.Unassigned {
		t.Fatalf("p1 device_id = %q, want %q (no partial update)", got.DeviceId, util.Unassigned)
	}
}

func TestBindDevicePointsValidatesBatchLimitAndDevice(t *testing.T) {
	svcCtx, _ := newPointMappingLogicSvcCtx(t)
	// 单次上限 200。
	tooMany := make([]string, 201)
	for i := range tooMany {
		tooMany[i] = "p" + strings.Repeat("x", i%3)
	}
	if _, err := NewBindDevicePointsLogic(context.Background(), &svcCtx).BindDevicePoints(&ieccaller.BindDevicePointsReq{
		Station:  "S1",
		DeviceId: "dev-1",
		PointIds: tooMany,
	}); err == nil {
		t.Fatal("BindDevicePoints 201 points error = nil, want batch limit error")
	}

	// 设备不在目标场站拒绝跨场站绑定。
	seedDeviceForBinding(t, &svcCtx, "S2", "dev-1")
	p1 := seedPointForBinding(t, &svcCtx, "S1", 1, "", "")
	if _, err := NewBindDevicePointsLogic(context.Background(), &svcCtx).BindDevicePoints(&ieccaller.BindDevicePointsReq{
		Station:  "S1",
		DeviceId: "dev-1",
		PointIds: []string{p1.PointId},
	}); err == nil {
		t.Fatal("BindDevicePoints cross-station device error = nil, want error")
	}
}

func TestUnbindDevicePoints(t *testing.T) {
	svcCtx, _ := newPointMappingLogicSvcCtx(t)
	seedDeviceForBinding(t, &svcCtx, "S1", "dev-1")
	p1 := seedPointForBinding(t, &svcCtx, "S1", 1, "dev-1", "biz-1")
	p2 := seedPointForBinding(t, &svcCtx, "S1", 2, "dev-1", "")

	if _, err := NewUnbindDevicePointsLogic(context.Background(), &svcCtx).UnbindDevicePoints(&ieccaller.UnbindDevicePointsReq{
		Station:  "S1",
		DeviceId: "dev-1",
		PointIds: []string{p1.PointId, p2.PointId},
	}); err != nil {
		t.Fatalf("UnbindDevicePoints error = %v", err)
	}
	got1 := loadMapping(t, &svcCtx, p1.PointId)
	if got1.DeviceId != util.Unassigned || got1.BusinessType != "biz-1" {
		t.Fatalf("p1 assignments = (%q, %q), want (%q, biz-1)", got1.DeviceId, got1.BusinessType, util.Unassigned)
	}

	if _, err := NewUnbindDevicePointsLogic(context.Background(), &svcCtx).UnbindDevicePoints(&ieccaller.UnbindDevicePointsReq{
		Station:  "S1",
		DeviceId: "dev-1",
		PointIds: []string{p1.PointId},
	}); err == nil {
		t.Fatal("second unbind error = nil, want error")
	}
}

func TestBusinessTypePointsBindUnbindAndDisableGuard(t *testing.T) {
	svcCtx, _ := newPointMappingLogicSvcCtx(t)
	seedDeviceForBinding(t, &svcCtx, "S1", "dev-1")
	seedBusinessType(t, &svcCtx, "biz-1")
	seedBusinessType(t, &svcCtx, "biz-disabled")
	if _, err := svcCtx.BusinessTypeStore.UpdateEnabled(context.Background(), "biz-disabled", false); err != nil {
		t.Fatalf("disable biz-disabled: %v", err)
	}
	p1 := seedPointForBinding(t, &svcCtx, "S1", 1, "dev-1", "")
	p2 := seedPointForBinding(t, &svcCtx, "S1", 2, "", "")

	// 绑定到启用业务类型成功，且不影响设备绑定字段。
	if _, err := NewBindBusinessTypePointsLogic(context.Background(), &svcCtx).BindBusinessTypePoints(&ieccaller.BindBusinessTypePointsReq{
		Station:      "S1",
		BusinessType: "biz-1",
		PointIds:     []string{p1.PointId, p2.PointId},
	}); err != nil {
		t.Fatalf("BindBusinessTypePoints error = %v", err)
	}
	got1 := loadMapping(t, &svcCtx, p1.PointId)
	if got1.BusinessType != "biz-1" || got1.DeviceId != "dev-1" {
		t.Fatalf("p1 assignments = (%q, %q), want (dev-1, biz-1)", got1.DeviceId, got1.BusinessType)
	}

	// 仍有绑定点位时禁止停用。
	if _, err := NewUpdateBusinessTypeStatusLogic(context.Background(), &svcCtx).UpdateBusinessTypeStatus(&ieccaller.UpdateBusinessTypeStatusReq{
		Code: "biz-1", Enabled: false,
	}); err == nil || !strings.Contains(err.Error(), "仍有关联点位") {
		t.Fatalf("disable biz-1 error = %v, want bound points rejection", err)
	}
	if bt, err := svcCtx.BusinessTypeStore.GetByCode(context.Background(), "biz-1"); err != nil || bt.Enabled != 1 {
		t.Fatalf("biz-1 enabled = %v, err = %v, want still enabled", bt, err)
	}

	// 解绑一个后仍禁止停用；全部解绑后可停用。
	if _, err := NewUnbindBusinessTypePointsLogic(context.Background(), &svcCtx).UnbindBusinessTypePoints(&ieccaller.UnbindBusinessTypePointsReq{
		Station: "S1", BusinessType: "biz-1", PointIds: []string{p1.PointId},
	}); err != nil {
		t.Fatalf("unbind p1 error = %v", err)
	}
	if _, err := NewUpdateBusinessTypeStatusLogic(context.Background(), &svcCtx).UpdateBusinessTypeStatus(&ieccaller.UpdateBusinessTypeStatusReq{
		Code: "biz-1", Enabled: false,
	}); err == nil {
		t.Fatal("disable with one bound point error = nil, want error")
	}
	if _, err := NewUnbindBusinessTypePointsLogic(context.Background(), &svcCtx).UnbindBusinessTypePoints(&ieccaller.UnbindBusinessTypePointsReq{
		Station: "S1", BusinessType: "biz-1", PointIds: []string{p2.PointId},
	}); err != nil {
		t.Fatalf("unbind p2 error = %v", err)
	}
	if got := loadMapping(t, &svcCtx, p1.PointId); got.BusinessType != util.Unassigned || got.DeviceId != "dev-1" {
		t.Fatalf("p1 after unbind = (%q, %q), want (dev-1, %q)", got.DeviceId, got.BusinessType, util.Unassigned)
	}
	if _, err := NewUpdateBusinessTypeStatusLogic(context.Background(), &svcCtx).UpdateBusinessTypeStatus(&ieccaller.UpdateBusinessTypeStatusReq{
		Code: "biz-1", Enabled: false,
	}); err != nil {
		t.Fatalf("disable without bound points error = %v", err)
	}
	if bt, err := svcCtx.BusinessTypeStore.GetByCode(context.Background(), "biz-1"); err != nil || bt.Enabled != 0 {
		t.Fatalf("biz-1 enabled = %v, err = %v, want disabled", bt, err)
	}

	// 停用业务类型不允许绑定。
	if _, err := NewBindBusinessTypePointsLogic(context.Background(), &svcCtx).BindBusinessTypePoints(&ieccaller.BindBusinessTypePointsReq{
		Station: "S1", BusinessType: "biz-disabled", PointIds: []string{p1.PointId},
	}); err == nil || !strings.Contains(err.Error(), "已停用") {
		t.Fatalf("bind to disabled business type error = %v, want disabled rejection", err)
	}
}

func TestBusinessTypePointsRejectCrossStationAndWrongUnbind(t *testing.T) {
	svcCtx, _ := newPointMappingLogicSvcCtx(t)
	seedBusinessType(t, &svcCtx, "biz-1")
	p1 := seedPointForBinding(t, &svcCtx, "S1", 1, "", "")
	p2 := seedPointForBinding(t, &svcCtx, "S2", 2, "", "")

	if _, err := NewBindBusinessTypePointsLogic(context.Background(), &svcCtx).BindBusinessTypePoints(&ieccaller.BindBusinessTypePointsReq{
		Station: "S1", BusinessType: "biz-1", PointIds: []string{p1.PointId, p2.PointId},
	}); err == nil {
		t.Fatal("cross-station business type bind error = nil, want error")
	}
	if got := loadMapping(t, &svcCtx, p1.PointId); got.BusinessType != util.Unassigned {
		t.Fatalf("p1 business_type = %q, want %q (no partial update)", got.BusinessType, util.Unassigned)
	}

	if _, err := NewBindBusinessTypePointsLogic(context.Background(), &svcCtx).BindBusinessTypePoints(&ieccaller.BindBusinessTypePointsReq{
		Station: "S1", BusinessType: "missing", PointIds: []string{p1.PointId},
	}); err == nil {
		t.Fatal("missing business type bind error = nil, want error")
	}

	if _, err := NewUnbindBusinessTypePointsLogic(context.Background(), &svcCtx).UnbindBusinessTypePoints(&ieccaller.UnbindBusinessTypePointsReq{
		Station: "S1", BusinessType: "biz-1", PointIds: []string{p1.PointId},
	}); err == nil {
		t.Fatal("unbind unbound point error = nil, want error")
	}
}
