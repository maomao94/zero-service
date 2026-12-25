package logic

import (
	"context"
	"strings"
	"testing"

	"zero-service/app/ieccaller/ieccaller"
	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"
	"zero-service/app/iecscope/internal/tagsync"
	"zero-service/common/iec104/util"
	"zero-service/model"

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

func newPointMutationTestContext(pointID string, caller *fakePointMappingCaller) (*svc.ServiceContext, *logicTestTagStore) {
	tagStore := &logicTestTagStore{
		existing: map[string]bool{"iec_measured_value_float\x00mf_" + pointID: true},
	}
	svcCtx := &svc.ServiceContext{
		IecCallerClient: caller,
		PointTagSyncer: tagsync.NewSyncer(&logicTestMappingFinder{rows: []model.IecDevicePointMapping{
			{PointId: pointID, PointType: 7, DeviceId: "D1", BusinessType: "telemetry"},
		}}, tagStore),
	}
	return svcCtx, tagStore
}

func TestUpdatePointMappingProxiesIecCallerAndSyncsTags(t *testing.T) {
	pointID := util.PointID("h1", 1, 9001)
	caller := &fakePointMappingCaller{
		updateRes: &ieccaller.UpdatePointMappingRes{
			Mapping: &ieccaller.PbDevicePointMapping{PointId: pointID},
		},
	}
	svcCtx, tagStore := newPointMutationTestContext(pointID, caller)
	res, err := NewUpdatePointMappingLogic(context.Background(), svcCtx).UpdatePointMapping(&iecscope.UpdatePointMappingReq{
		Id:           "id-1",
		DeviceId:     "D1",
		BusinessType: "telemetry",
		PointType:    2,
	})
	if err != nil {
		t.Fatalf("UpdatePointMapping: %v", err)
	}
	if caller.updateReq.GetId() != "id-1" || caller.updateReq.GetDeviceId() != "D1" ||
		caller.updateReq.GetBusinessType() != "telemetry" || caller.updateReq.GetPointType() != 2 {
		t.Fatalf("forwarded request = %+v", caller.updateReq)
	}
	if res.GetPointId() != pointID || res.GetSynced() != 1 || res.GetSkipped() != 0 {
		t.Fatalf("res = %+v, want pointId and synced=1", res)
	}
	tags := tagStore.altered["mf_"+pointID]
	if len(tags) != 2 || tags[0].Value != "D1" || tags[1].Value != "telemetry" {
		t.Fatalf("altered tags = %+v", tags)
	}
	if len(caller.clearKeys) != 1 || len(caller.clearKeys[0]) != 1 || caller.clearKeys[0][0] != pointID {
		t.Fatalf("clear cache keys = %+v, want [%s]", caller.clearKeys, pointID)
	}
}

func TestBindDevicePointsProxiesAndSkipsSyncOnUpstreamError(t *testing.T) {
	pointID := util.PointID("h1", 1, 9002)
	caller := &fakePointMappingCaller{}
	svcCtx, tagStore := newPointMutationTestContext(pointID, caller)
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
	if len(tagStore.altered["mf_"+pointID]) != 2 {
		t.Fatalf("altered tags = %+v, want sync after bind", tagStore.altered)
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

func TestPointMutationRequiresIecCallerClient(t *testing.T) {
	if _, err := NewUpdatePointMappingLogic(context.Background(), &svc.ServiceContext{}).UpdatePointMapping(&iecscope.UpdatePointMappingReq{Id: "id-1"}); err == nil || !strings.Contains(err.Error(), "IecCallerConf") {
		t.Fatalf("missing client error = %v, want IecCallerConf error", err)
	}
}
