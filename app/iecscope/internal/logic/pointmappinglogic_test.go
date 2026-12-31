package logic

import (
	"context"
	"strings"
	"testing"

	"zero-service/app/ieccaller/ieccaller"
	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"
	"zero-service/common/iec104/util"

	"google.golang.org/grpc"
)

type fakePointMappingCaller struct {
	ieccaller.IecCallerClient

	updateReq *ieccaller.UpdatePointMappingReq
	updateRes *ieccaller.UpdatePointMappingRes
	updateErr error
	bindReq   *ieccaller.BindDevicePointsReq
	bindErr   error
	clearKeys [][]string
	clearErr  error
}

func (f *fakePointMappingCaller) ClearPointMappingCache(_ context.Context, in *ieccaller.ClearPointMappingCacheReq, _ ...grpc.CallOption) (*ieccaller.ClearPointMappingCacheRes, error) {
	f.clearKeys = append(f.clearKeys, append([]string(nil), in.GetKeys()...))
	return &ieccaller.ClearPointMappingCacheRes{}, f.clearErr
}

func (f *fakePointMappingCaller) UpdatePointMapping(_ context.Context, in *ieccaller.UpdatePointMappingReq, _ ...grpc.CallOption) (*ieccaller.UpdatePointMappingRes, error) {
	f.updateReq = in
	return f.updateRes, f.updateErr
}

func (f *fakePointMappingCaller) BindDevicePoints(_ context.Context, in *ieccaller.BindDevicePointsReq, _ ...grpc.CallOption) (*ieccaller.BindDevicePointsRes, error) {
	f.bindReq = in
	return &ieccaller.BindDevicePointsRes{}, f.bindErr
}

func newPointMutationTestContext(caller *fakePointMappingCaller) *svc.ServiceContext {
	return &svc.ServiceContext{IecCallerClient: caller}
}

func TestUpdatePointMappingProxiesIecCallerAndClearsCache(t *testing.T) {
	pointID := util.PointID("h1", 1, 9001)
	caller := &fakePointMappingCaller{
		updateRes: &ieccaller.UpdatePointMappingRes{
			Mapping: &ieccaller.PbDevicePointMapping{PointId: pointID},
		},
	}
	svcCtx := newPointMutationTestContext(caller)
	dept := "dept-A"
	res, err := NewUpdatePointMappingLogic(context.Background(), svcCtx).UpdatePointMapping(&iecscope.UpdatePointMappingReq{
		Id:           "id-1",
		DeptCode:     dept,
		DeviceId:     "D1",
		BusinessType: "telemetry",
		PointType:    2,
	})
	if err != nil {
		t.Fatalf("UpdatePointMapping: %v", err)
	}
	if caller.updateReq.GetDeptCode() != dept || caller.updateReq.GetId() != "id-1" || caller.updateReq.GetDeviceId() != "D1" ||
		caller.updateReq.GetBusinessType() != "telemetry" || caller.updateReq.GetPointType() != 2 {
		t.Fatalf("forwarded request = %+v", caller.updateReq)
	}
	if res.GetPointId() != pointID {
		t.Fatalf("res = %+v, want pointId %s", res, pointID)
	}
	if len(caller.clearKeys) != 1 || len(caller.clearKeys[0]) != 1 || caller.clearKeys[0][0] != pointID {
		t.Fatalf("clear cache keys = %+v, want [%s]", caller.clearKeys, pointID)
	}
}

func TestBindDevicePointsProxiesAndSkipsCacheClearOnUpstreamError(t *testing.T) {
	pointID := util.PointID("h1", 1, 9002)
	caller := &fakePointMappingCaller{}
	svcCtx := newPointMutationTestContext(caller)
	if _, err := NewBindDevicePointsLogic(context.Background(), svcCtx).BindDevicePoints(&iecscope.BindDevicePointsReq{
		Station:  "S1",
		DeviceId: "D1",
		PointIds: []string{pointID},
	}); err != nil {
		t.Fatalf("BindDevicePoints: %v", err)
	}
	if caller.bindReq.GetDeviceId() != "D1" || len(caller.bindReq.GetPointIds()) != 1 {
		t.Fatalf("forwarded bind request = %+v", caller.bindReq)
	}
	if len(caller.clearKeys) != 1 || len(caller.clearKeys[0]) != 1 || caller.clearKeys[0][0] != pointID {
		t.Fatalf("clear cache keys = %+v, want [%s]", caller.clearKeys, pointID)
	}

	caller.bindErr = context.DeadlineExceeded
	caller.clearKeys = nil
	if _, err := NewBindDevicePointsLogic(context.Background(), svcCtx).BindDevicePoints(&iecscope.BindDevicePointsReq{
		Station:  "S1",
		DeviceId: "D2",
		PointIds: []string{pointID},
	}); err == nil || !strings.Contains(err.Error(), "批量绑定点位到设备失败") {
		t.Fatalf("bind upstream error = %v", err)
	}
	if len(caller.clearKeys) != 0 {
		t.Fatalf("clear cache keys on upstream error = %+v, want none", caller.clearKeys)
	}
}
