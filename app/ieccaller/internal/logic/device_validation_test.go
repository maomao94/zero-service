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
			DeptCode:   " dept-A ",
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
			DeptCode:   "dept-A",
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
	if updated.GetDevice().GetDeptCode() != "dept-A" {
		t.Fatal("unexpected deptCode after update")
	}
	if updated.GetDevice().GetDeviceType() != "二次装置" {
		t.Fatalf("updated deviceType = %q, want 二次装置", updated.GetDevice().GetDeviceType())
	}

	req := &ieccaller.UpdateDeviceReq{Id: res.GetDevice().GetId(), DeviceName: "设备1", DeviceType: "一次设备", DeptCode: " dept-B "}
	changed, err := NewUpdateDeviceLogic(ctx, &svcCtx).UpdateDevice(req)
	if err != nil || changed.GetDevice().GetDeptCode() != "dept-B" {
		t.Fatalf("changed=%v err=%v", changed, err)
	}
	for _, value := range []string{"", "  ", strings.Repeat("部", 65)} {
		req.DeptCode = value
		if _, err := NewUpdateDeviceLogic(ctx, &svcCtx).UpdateDevice(req); err == nil || !strings.Contains(err.Error(), "deptCode") {
			t.Fatalf("invalid deptCode on update: %v", err)
		}
		if _, err := NewCreateDeviceLogic(ctx, &svcCtx).CreateDevice(&ieccaller.CreateDeviceReq{Station: "S1", DeviceId: "D2", DeviceType: "设备", DeptCode: value}); err == nil || !strings.Contains(err.Error(), "deptCode") {
			t.Fatalf("invalid deptCode on create: %v", err)
		}
	}
}
