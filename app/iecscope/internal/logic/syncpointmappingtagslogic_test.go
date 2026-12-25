package logic

import (
	"context"
	"strings"
	"testing"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"
	"zero-service/app/iecscope/internal/tagsync"
	"zero-service/common/iec104/util"
	"zero-service/common/tsdbx"
	"zero-service/model"
)

type logicTestMappingFinder struct {
	rows []model.IecDevicePointMapping
}

func (f *logicTestMappingFinder) FindByPointIDs(_ context.Context, _ []string) ([]model.IecDevicePointMapping, error) {
	return f.rows, nil
}

type logicTestTagStore struct {
	existing map[string]bool
	altered  map[string][]tsdbx.TagValue
}

func (s *logicTestTagStore) SubtableExists(_ context.Context, stable, table string) (bool, error) {
	return s.existing[stable+"\x00"+table], nil
}

func (s *logicTestTagStore) SetSubtableTags(_ context.Context, table string, tags ...tsdbx.TagValue) error {
	if s.altered == nil {
		s.altered = map[string][]tsdbx.TagValue{}
	}
	s.altered[table] = append([]tsdbx.TagValue(nil), tags...)
	return nil
}

func TestSyncPointMappingTags(t *testing.T) {
	pointID := util.PointID("h1", 1, 9001)
	skippedPointID := util.PointID("h1", 1, 9002)
	tagStore := &logicTestTagStore{
		existing: map[string]bool{"iec_measured_value_float\x00mf_" + pointID: true},
	}
	caller := &fakePointMappingCaller{}
	svcCtx := &svc.ServiceContext{
		IecCallerClient: caller,
		PointTagSyncer: tagsync.NewSyncer(&logicTestMappingFinder{rows: []model.IecDevicePointMapping{
			{PointId: pointID, PointType: 7, DeviceId: "D1", BusinessType: "telemetry"},
		}}, tagStore),
	}
	res, err := NewSyncPointMappingTagsLogic(context.Background(), svcCtx).SyncPointMappingTags(&iecscope.SyncPointMappingTagsReq{
		PointIds: []string{pointID, skippedPointID},
	})
	if err != nil {
		t.Fatalf("SyncPointMappingTags: %v", err)
	}
	if res.GetSynced() != 1 || res.GetSkipped() != 1 {
		t.Fatalf("res = %+v, want synced=1 skipped=1", res)
	}
	tags := tagStore.altered["mf_"+pointID]
	if len(tags) != 2 || tags[0].Value != "D1" || tags[1].Value != "telemetry" {
		t.Fatalf("altered tags = %+v", tags)
	}
	if len(caller.clearKeys) != 1 || len(caller.clearKeys[0]) != 2 || caller.clearKeys[0][0] != pointID || caller.clearKeys[0][1] != skippedPointID {
		t.Fatalf("clear cache keys = %+v, want [%s %s]", caller.clearKeys, pointID, skippedPointID)
	}
}

func TestSyncPointMappingTagsValidation(t *testing.T) {
	logic := NewSyncPointMappingTagsLogic(context.Background(), &svc.ServiceContext{})
	cases := []struct {
		name     string
		pointIDs []string
		want     string
	}{
		{name: "empty", want: "pointIds 不能为空"},
		{name: "blank item", pointIDs: []string{" "}, want: "不能包含空值"},
		{name: "too many", pointIDs: make([]string, 201), want: "单次最多 200 个"},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			_, err := logic.SyncPointMappingTags(&iecscope.SyncPointMappingTagsReq{PointIds: tt.pointIDs})
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("err = %v, want %q", err, tt.want)
			}
		})
	}
}
