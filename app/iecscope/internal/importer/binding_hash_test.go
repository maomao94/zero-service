package importer

import (
	"context"
	"testing"

	"zero-service/common/iec104/util"
	"zero-service/model"
)

func TestImportPointMappingsMaintainsBindingHash(t *testing.T) {
	db := newImporterTestDB(t)
	ctx := context.Background()
	store := newImportStore(db)
	queryStore := model.NewDevicePointMappingStore(db)

	linkID := util.LinkIDFromKey("binding-link")
	seedImportLinks(t, db, model.IecLink{
		Station: "S1", LinkKey: "binding-link", LinkId: linkID, Host: "10.0.0.1", Port: 2404,
	})
	if err := db.WithContext(ctx).Create(&model.IecDevice{
		Station: "S1", DeviceId: "device-1", DeviceName: "设备1",
	}).Error; err != nil {
		t.Fatalf("create device: %v", err)
	}
	if err := db.WithContext(ctx).Create(&model.IecBusinessType{
		Code: "alarm", Name: "告警", Enabled: 1,
	}).Error; err != nil {
		t.Fatalf("create business type: %v", err)
	}

	row := PointImportRow{
		Station:      "S1",
		LinkKey:      "binding-link",
		LinkID:       linkID,
		Coa:          1,
		Ioa:          100,
		PointID:      util.PointID(linkID, 1, 100),
		DeviceID:     "__unassigned__",
		BusinessType: "__unassigned__",
		PointType:    1,
	}
	if _, _, err := store.importPointMappings(ctx, []PointImportRow{row}, "app_test", nil); err != nil {
		t.Fatalf("import initial: %v", err)
	}
	created, err := queryStore.FindOneByPointID(ctx, row.PointID)
	if err != nil {
		t.Fatalf("find created mapping: %v", err)
	}
	wantCreated := util.BindingHash(row.PointID, util.Unassigned, util.Unassigned)
	if created.BindingHash != wantCreated {
		t.Fatalf("created BindingHash = %q, want %q", created.BindingHash, wantCreated)
	}

	// 更新绑定字段时同批重算指纹。
	row.DeviceID = "device-1"
	row.BusinessType = "alarm"
	if _, _, err := store.importPointMappings(ctx, []PointImportRow{row}, "app_test", nil); err != nil {
		t.Fatalf("import update: %v", err)
	}
	updated, err := queryStore.FindOneByPointID(ctx, row.PointID)
	if err != nil {
		t.Fatalf("find updated mapping: %v", err)
	}
	wantUpdated := util.BindingHash(row.PointID, "device-1", "alarm")
	if updated.BindingHash != wantUpdated {
		t.Fatalf("updated BindingHash = %q, want %q", updated.BindingHash, wantUpdated)
	}
	if updated.BindingHash == wantCreated {
		t.Fatal("BindingHash did not change after import updated binding fields")
	}
}
