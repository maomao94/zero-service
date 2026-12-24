package svc

import (
	"context"
	"testing"

	"zero-service/common/gormx"
	"zero-service/common/iec104/types"
	"zero-service/common/iec104/util"
	"zero-service/model"
)

func newDevicePushServiceContext(t *testing.T) (ServiceContext, *fakeMqttClient, *gormx.DB) {
	t.Helper()
	dsn := "file:" + t.TempDir() + "/push.db?_loc=auto&parseTime=true"
	db := gormx.MustOpenWithConf(gormx.Config{DataSource: dsn})
	db.MustAutoMigrate(&model.IecDevice{}, &model.IecDevicePointMapping{}, &model.IecLink{})
	t.Cleanup(func() {
		if sqlDB, err := db.DB.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})

	fake := &fakeMqttClient{}
	svcCtx := newTestServiceContext(t, []string{"iec/asdu/{{.Host}}"}, true, fake)
	svcCtx.DB = db
	svcCtx.DevicePointMappingStore = model.NewDevicePointMappingStore(db)
	svcCtx.IecDeviceStore = model.NewIecDeviceStore(db)
	return svcCtx, fake, db
}

func createTestMapping(t *testing.T, db *gormx.DB, deviceID string) {
	t.Helper()
	mapping := &model.IecDevicePointMapping{
		Station:    testStationID,
		LinkKey:    "link-1",
		Coa:        1,
		Ioa:        int(testIoa),
		DeviceId:   deviceID,
		PointType:  1,
		EnablePush: 1,
	}
	if err := db.WithContext(context.Background()).Create(mapping).Error; err != nil {
		t.Fatalf("create mapping: %v", err)
	}
}

func newDeviceTestMsgBody() *types.MsgBody {
	data := newTestMsgBody()
	data.LinkKey = "link-1"
	data.LinkId = util.LinkIDFromKey("link-1")
	data.PointId = util.PointID(data.LinkId, uint32(data.Coa), int64(testIoa))
	return data
}

// 未配置设备（__unassigned__）时直接推送。
func TestPushASDUUnassignedDevicePushes(t *testing.T) {
	svcCtx, fake, db := newDevicePushServiceContext(t)
	createTestMapping(t, db, util.Unassigned)

	data := newDeviceTestMsgBody()
	if err := svcCtx.PushASDU(context.Background(), data, testIoa); err != nil {
		t.Fatalf("PushASDU failed: %v", err)
	}
	flushMqttAsdu(svcCtx)

	assertTopics(t, fake.topics(), []string{"iec/asdu/" + testHost})
	if data.Pm == nil || data.Pm.DeviceName != "" {
		t.Fatalf("Pm = %+v, want empty device name", data.Pm)
	}
}

// 链路地址变化后仍按当前 ASDU 的真实 host/port 推送，不再回写或清理点位映射缓存。
func TestPushASDSUsesActualAddressWithoutUpdatingMapping(t *testing.T) {
	svcCtx, fake, db := newDevicePushServiceContext(t)
	createTestMapping(t, db, util.Unassigned)

	data := newDeviceTestMsgBody()
	data.Host = "10.0.0.2"
	data.Port = 2405
	if err := svcCtx.PushASDU(context.Background(), data, testIoa); err != nil {
		t.Fatalf("PushASDU failed: %v", err)
	}
	flushMqttAsdu(svcCtx)

	assertTopics(t, fake.topics(), []string{"iec/asdu/10.0.0.2"})
	if _, ok := svcCtx.DevicePointMappingStore.GetCache(context.Background(), data.PointId); !ok {
		t.Fatalf("point mapping cache should stay warm after host/port change")
	}
}

// 点位映射的站点/链路身份与当前链路不一致：跳过推送且不输出任何通道。
func TestPushASDUSkipsWhenMappingIdentityMismatch(t *testing.T) {
	svcCtx, fake, db := newDevicePushServiceContext(t)
	createTestMapping(t, db, util.Unassigned)

	data := newDeviceTestMsgBody()
	data.Station = "OTHER_STATION"
	if err := svcCtx.PushASDU(context.Background(), data, testIoa); err != nil {
		t.Fatalf("PushASDU failed: %v", err)
	}
	flushMqttAsdu(svcCtx)

	if topics := fake.topics(); len(topics) != 0 {
		t.Fatalf("topics = %v, want none", topics)
	}
	if data.Pm != nil {
		t.Fatalf("Pm = %+v, want nil", data.Pm)
	}
}

// 已配置设备但设备表查不到：跳过推送，不报错。
func TestPushASDUSkipsWhenConfiguredDeviceMissing(t *testing.T) {
	svcCtx, fake, db := newDevicePushServiceContext(t)
	createTestMapping(t, db, "device-1")

	data := newDeviceTestMsgBody()
	if err := svcCtx.PushASDU(context.Background(), data, testIoa); err != nil {
		t.Fatalf("PushASDU failed: %v", err)
	}
	flushMqttAsdu(svcCtx)

	if topics := fake.topics(); len(topics) != 0 {
		t.Fatalf("topics = %v, want none", topics)
	}
	if data.Pm != nil {
		t.Fatalf("Pm = %+v, want nil", data.Pm)
	}
}

// 首次收到 ASDU 自动初始化映射时留存当前点位类型，并按默认 allow push 推送。
func TestPushASDUAutoInitMappingStoresPointType(t *testing.T) {
	svcCtx, fake, _ := newDevicePushServiceContext(t)

	data := newDeviceTestMsgBody()
	data.Asdu, data.AsduTypeId, data.PointType = "M_ME_NC_1", 13, 7
	if err := svcCtx.PushASDU(context.Background(), data, testIoa); err != nil {
		t.Fatalf("PushASDU failed: %v", err)
	}
	flushMqttAsdu(svcCtx)

	assertTopics(t, fake.topics(), []string{"iec/asdu/" + testHost})
	query, ok, err := svcCtx.DevicePointMappingStore.FindCacheOneByPointID(context.Background(), data.PointId)
	if err != nil || !ok {
		t.Fatalf("FindCacheOneByPointID = (%v, %v)", ok, err)
	}
	if topics := fake.topics(); len(topics) == 0 {
		t.Fatal("auto-created point should be pushed")
	}
	if _, ok := svcCtx.DevicePointMappingStore.GetCache(context.Background(), data.PointId); !ok {
		t.Fatal("auto-created point should warm cache in service layer")
	}
	if query.PointType != 7 || query.EnablePush != 1 {
		t.Fatalf("mapping = %+v, want PointType=7 EnablePush=1", query)
	}
}

func TestPushASDUSkipsWhenAutoCreatePointDisabled(t *testing.T) {
	svcCtx, fake, _ := newDevicePushServiceContext(t)
	svcCtx.Config.AutoCreatePoint = false

	data := newDeviceTestMsgBody()
	if err := svcCtx.PushASDU(context.Background(), data, testIoa); err != nil {
		t.Fatalf("PushASDU failed: %v", err)
	}
	flushMqttAsdu(svcCtx)

	if topics := fake.topics(); len(topics) != 0 {
		t.Fatalf("topics = %v, want none", topics)
	}
	if _, ok, err := svcCtx.DevicePointMappingStore.FindCacheOneByPointID(context.Background(), data.PointId); err != nil || ok {
		t.Fatalf("mapping lookup = (%v, %v), want not found", ok, err)
	}
}

// 点位类型非法（与 asduTypeId 推导值不一致）：忽略本次推送，不进入下游通道。
func TestPushASDUSkipsWhenPointTypeInvalid(t *testing.T) {
	svcCtx, fake, db := newDevicePushServiceContext(t)
	createTestMapping(t, db, util.Unassigned)

	data := newDeviceTestMsgBody()
	data.Asdu, data.AsduTypeId, data.PointType = "M_SP_NA_1", 1, 7
	if err := svcCtx.PushASDU(context.Background(), data, testIoa); err != nil {
		t.Fatalf("PushASDU failed: %v", err)
	}
	flushMqttAsdu(svcCtx)

	if topics := fake.topics(); len(topics) != 0 {
		t.Fatalf("topics = %v, want none", topics)
	}
}

// 已存在点位类型不匹配：忽略本次推送，不产生任何通道输出。
func TestPushASDUSkipsWhenPointTypeMismatch(t *testing.T) {
	svcCtx, fake, db := newDevicePushServiceContext(t)
	createTestMapping(t, db, util.Unassigned)

	data := newDeviceTestMsgBody()
	data.Asdu, data.AsduTypeId, data.PointType = "M_ME_NC_1", 13, 7
	if err := svcCtx.PushASDU(context.Background(), data, testIoa); err != nil {
		t.Fatalf("PushASDU failed: %v", err)
	}
	flushMqttAsdu(svcCtx)

	if topics := fake.topics(); len(topics) != 0 {
		t.Fatalf("topics = %v, want none", topics)
	}
	if data.Pm != nil {
		t.Fatalf("Pm = %+v, want nil", data.Pm)
	}
}

// 映射 point_type=0 属于异常配置：跳过推送并打印 error，不再回填。
func TestPushASDUSkipsWhenMappingPointTypeMissing(t *testing.T) {
	svcCtx, fake, db := newDevicePushServiceContext(t)
	mapping := &model.IecDevicePointMapping{
		Station: testStationID, LinkKey: "link-1",
		Coa: 1, Ioa: int(testIoa), DeviceId: util.Unassigned, PointType: 0,
	}
	if err := db.WithContext(context.Background()).Create(mapping).Error; err != nil {
		t.Fatalf("create mapping: %v", err)
	}

	data := newDeviceTestMsgBody()
	data.Asdu, data.AsduTypeId, data.PointType = "M_ME_NC_1", 13, 7
	if err := svcCtx.PushASDU(context.Background(), data, testIoa); err != nil {
		t.Fatalf("PushASDU failed: %v", err)
	}
	flushMqttAsdu(svcCtx)

	if topics := fake.topics(); len(topics) != 0 {
		t.Fatalf("topics = %v, want none", topics)
	}
	if data.Pm != nil {
		t.Fatalf("Pm = %+v, want nil", data.Pm)
	}
}

// 设备存在时按设备表补齐名称后推送。
func TestPushASDUConfiguredDevicePushes(t *testing.T) {
	svcCtx, fake, db := newDevicePushServiceContext(t)
	if err := db.WithContext(context.Background()).Create(&model.IecDevice{
		Station:    testStationID,
		DeviceId:   "device-1",
		DeviceName: "设备1",
	}).Error; err != nil {
		t.Fatalf("create device: %v", err)
	}
	createTestMapping(t, db, "device-1")

	data := newDeviceTestMsgBody()
	if err := svcCtx.PushASDU(context.Background(), data, testIoa); err != nil {
		t.Fatalf("PushASDU failed: %v", err)
	}
	flushMqttAsdu(svcCtx)

	assertTopics(t, fake.topics(), []string{"iec/asdu/" + testHost})
	if data.Pm == nil || data.Pm.DeviceId != "device-1" || data.Pm.DeviceName != "设备1" {
		t.Fatalf("Pm = %+v, want device-1/设备1", data.Pm)
	}
}
