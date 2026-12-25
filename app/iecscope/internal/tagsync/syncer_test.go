package tagsync

import (
	"context"
	"errors"
	"strings"
	"testing"

	"zero-service/common/iec104/util"
	"zero-service/common/tsdbx"
	"zero-service/model"
)

type fakeMappingFinder struct {
	rows []model.IecDevicePointMapping
	ids  []string
	err  error
}

func (f *fakeMappingFinder) FindByPointIDs(_ context.Context, pointIDs []string) ([]model.IecDevicePointMapping, error) {
	f.ids = append([]string(nil), pointIDs...)
	if f.err != nil {
		return nil, f.err
	}
	return f.rows, nil
}

type fakeTagStore struct {
	existing map[string]bool
	exists   map[string]bool
	setErr   map[string]error
	altered  map[string][]tsdbx.TagValue
	order    []string
}

func (f *fakeTagStore) SubtableExists(_ context.Context, stable, table string) (bool, error) {
	if f.exists != nil {
		f.exists[stable+"\x00"+table] = true
	}
	return f.existing[stable+"\x00"+table], nil
}

func (f *fakeTagStore) SetSubtableTags(_ context.Context, table string, tags ...tsdbx.TagValue) error {
	if err := f.setErr[table]; err != nil {
		return err
	}
	if f.altered == nil {
		f.altered = map[string][]tsdbx.TagValue{}
	}
	f.altered[table] = append([]tsdbx.TagValue(nil), tags...)
	f.order = append(f.order, table)
	return nil
}

func TestSyncerSync(t *testing.T) {
	floatPoint := util.PointID("h1", 1, 9001)
	unwrittenPoint := util.PointID("h1", 1, 9002)
	unknownTypePoint := util.PointID("h1", 1, 9003)
	unknownPoint := util.PointID("h1", 1, 9004)
	finder := &fakeMappingFinder{rows: []model.IecDevicePointMapping{
		{PointId: floatPoint, PointType: 7, DeviceId: "D1", BusinessType: "telemetry"},
		{PointId: unwrittenPoint, PointType: 7, DeviceId: "D2", BusinessType: "telemetry"},
		{PointId: unknownTypePoint, PointType: 0, DeviceId: "D3", BusinessType: ""},
	}}
	tags := &fakeTagStore{
		existing: map[string]bool{
			"iec_measured_value_float\x00mf_" + floatPoint:     true,
			"iec_measured_value_float\x00mf_" + unwrittenPoint: false,
		},
		setErr: map[string]error{},
	}
	syncer := NewSyncer(finder, tags)

	res, err := syncer.Sync(context.Background(), []string{floatPoint, unwrittenPoint, unknownTypePoint, unknownPoint, floatPoint, "bad"})
	if err != nil {
		t.Fatalf("Sync: %v", err)
	}
	if res.Synced != 1 || res.Skipped != 3 {
		t.Fatalf("result = %+v, want synced=1 skipped=3", res)
	}
	if len(finder.ids) != 4 {
		t.Fatalf("finder ids = %v, want 4 unique ids", finder.ids)
	}
	altered := tags.altered["mf_"+floatPoint]
	if len(altered) != 2 ||
		altered[0].Name != "tag_device_id" || altered[0].Value != "D1" ||
		altered[1].Name != "tag_business_type" || altered[1].Value != "telemetry" {
		t.Fatalf("altered tags = %+v", altered)
	}
}

func TestSyncerNormalizesUnassignedTags(t *testing.T) {
	pointID := util.PointID("h1", 1, 9001)
	finder := &fakeMappingFinder{rows: []model.IecDevicePointMapping{
		{PointId: pointID, PointType: 7, DeviceId: " ", BusinessType: util.Unassigned},
	}}
	tags := &fakeTagStore{
		existing: map[string]bool{"iec_measured_value_float\x00mf_" + pointID: true},
	}
	res, err := NewSyncer(finder, tags).Sync(context.Background(), []string{pointID})
	if err != nil || res.Synced != 1 {
		t.Fatalf("Sync = (%+v, %v), want synced=1", res, err)
	}
	altered := tags.altered["mf_"+pointID]
	if altered[0].Value != util.Unassigned || altered[1].Value != util.Unassigned {
		t.Fatalf("altered = %+v, want both unassigned", altered)
	}
}

func TestSyncerContinuesAfterPartialError(t *testing.T) {
	pointA := util.PointID("h1", 1, 9001)
	pointB := util.PointID("h1", 1, 9002)
	finder := &fakeMappingFinder{rows: []model.IecDevicePointMapping{
		{PointId: pointA, PointType: 7, DeviceId: "D1", BusinessType: "telemetry"},
		{PointId: pointB, PointType: 7, DeviceId: "D2", BusinessType: "telemetry"},
	}}
	tags := &fakeTagStore{
		existing: map[string]bool{
			"iec_measured_value_float\x00mf_" + pointA: true,
			"iec_measured_value_float\x00mf_" + pointB: true,
		},
		setErr: map[string]error{"mf_" + pointA: errors.New("alter failed")},
	}
	res, err := NewSyncer(finder, tags).Sync(context.Background(), []string{pointA, pointB})
	if err == nil || !strings.Contains(err.Error(), pointA) {
		t.Fatalf("err = %v, want point error", err)
	}
	if res.Synced != 1 || len(tags.altered["mf_"+pointB]) != 2 {
		t.Fatalf("res = %+v altered = %+v, want pointB synced", res, tags.altered)
	}
}
