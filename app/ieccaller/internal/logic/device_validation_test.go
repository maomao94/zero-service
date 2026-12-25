package logic

import (
	"context"
	"strings"
	"testing"

	"zero-service/app/ieccaller/ieccaller"
)

func TestCreateAndUpdateDeviceRequiresDeviceType(t *testing.T) {
	svcCtx, _ := newPointMappingLogicSvcCtx(t)
	ctx := context.Background()
	create := func(deviceType string) (*ieccaller.CreateDeviceRes, error) {
		return NewCreateDeviceLogic(ctx, &svcCtx).CreateDevice(&ieccaller.CreateDeviceReq{
			Station:    "S1",
			DeviceId:   "D1",
			DeviceName: "设备1",
			DeviceType: deviceType,
		})
	}
	if _, err := create("  "); err == nil || !strings.Contains(err.Error(), "deviceType 不能为空") {
		t.Fatalf("create blank deviceType error = %v, want required error", err)
	}
	if _, err := create("bad\x01type"); err == nil || !strings.Contains(err.Error(), "设备类型") {
		t.Fatalf("create invalid deviceType error = %v, want invalid error", err)
	}
	res, err := create(" 一次设备 ")
	if err != nil {
		t.Fatalf("create device with deviceType: %v", err)
	}
	if res.GetDevice().GetDeviceType() != "一次设备" {
		t.Fatalf("created deviceType = %q, want 一次设备", res.GetDevice().GetDeviceType())
	}

	update := func(deviceType string) (*ieccaller.UpdateDeviceRes, error) {
		return NewUpdateDeviceLogic(ctx, &svcCtx).UpdateDevice(&ieccaller.UpdateDeviceReq{
			Id:         res.GetDevice().GetId(),
			DeviceName: "设备1-改",
			DeviceType: deviceType,
		})
	}
	if _, err := update(""); err == nil || !strings.Contains(err.Error(), "deviceType 不能为空") {
		t.Fatalf("update blank deviceType error = %v, want required error", err)
	}
	updated, err := update("二次装置")
	if err != nil {
		t.Fatalf("update deviceType: %v", err)
	}
	if updated.GetDevice().GetDeviceType() != "二次装置" {
		t.Fatalf("updated deviceType = %q, want 二次装置", updated.GetDevice().GetDeviceType())
	}
}
