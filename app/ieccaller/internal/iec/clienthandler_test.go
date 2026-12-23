package iec

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"
	"zero-service/app/ieccaller/internal/svc"
	"zero-service/common/gormx"
	"zero-service/common/iec104"
	"zero-service/common/iec104/client"
	"zero-service/common/iec104/types"
	"zero-service/common/iec104/util"
	"zero-service/model"

	"github.com/wendy512/go-iecp5/asdu"
	"github.com/zeromicro/go-zero/core/logx"
)

func TestClientCallASDULogContextFillsUnifiedFields(t *testing.T) {
	var buf bytes.Buffer
	logx.SetWriter(logx.NewWriter(&buf))
	defer logx.Reset()

	linkKey := "link-a"
	linkID := util.LinkIDFromKey(linkKey)
	clientCall := NewClientCall(&svc.ServiceContext{}, client.ClientConfig{
		Host:    "127.0.0.1",
		Port:    2404,
		Station: "station-1",
		LinkKey: linkKey,
		LinkID:  linkID,
		MetaData: map[string]any{
			"stationId": "station-1",
		},
	})
	packet := &asdu.ASDU{
		Identifier: asdu.Identifier{
			Type:       asdu.M_SP_NA_1,
			CommonAddr: 7,
		},
	}

	ctx := context.Background()
	ctx = client.IecLogContext(ctx, packet, iec104.FrameTraceOptions{
		Host:    clientCall.cfg.Host,
		Port:    clientCall.cfg.Port,
		Station: clientCall.cfg.Station,
		LinkID:  linkID,
	})
	logx.WithContext(ctx).Error("asdu log context test")

	got := buf.String()
	for _, want := range []string{
		"asdu log context test",
		`"host":"127.0.0.1"`,
		`"port":2404`,
		`"station":"station-1"`,
		`"linkId":"` + linkID + `"`,
		`"asdu":"M_SP_NA_1"`,
		`"asduTypeId":1`,
		`"asduTypeCh":"单点信息"`,
		`"pointType":1`,
		`"pointTypeName":"SinglePoint"`,
		`"pointTypeCh":"单点遥信"`,
		`"coa":7`,
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("expected log to contain %q, got %q", want, got)
		}
	}
}

func TestClientCallNewMsgBodyFillsCommonFields(t *testing.T) {
	meta := map[string]any{"stationId": "station-1"}
	linkKey := "link-a"
	linkID := util.LinkIDFromKey(linkKey)
	clientCall := NewClientCall(&svc.ServiceContext{}, client.ClientConfig{
		Host:     "127.0.0.1",
		Port:     2404,
		Station:  "station-1",
		LinkKey:  linkKey,
		LinkID:   linkID,
		MetaData: meta,
	})
	packet := &asdu.ASDU{
		Identifier: asdu.Identifier{
			Type:       asdu.M_SP_NA_1,
			CommonAddr: 7,
		},
	}
	body := &types.SinglePointInfo{Ioa: 1}

	got := clientCall.newMsgBody(context.Background(), packet, "msg-1", packet.CommonAddr, body)

	if got.MsgId != "msg-1" {
		t.Fatalf("expected msgId msg-1, got %s", got.MsgId)
	}
	if got.Station != "station-1" {
		t.Fatalf("expected station station-1, got %s", got.Station)
	}
	if got.Host != "127.0.0.1" {
		t.Fatalf("expected host 127.0.0.1, got %s", got.Host)
	}
	if got.Port != 2404 {
		t.Fatalf("expected port 2404, got %d", got.Port)
	}
	if got.LinkKey != linkKey {
		t.Fatalf("expected linkKey %s, got %s", linkKey, got.LinkKey)
	}
	if got.LinkId != linkID {
		t.Fatalf("expected linkId %s, got %s", linkID, got.LinkId)
	}
	if want := util.PointID(linkID, uint32(packet.CommonAddr), 1); got.PointId != want {
		t.Fatalf("expected pointId %s, got %s", want, got.PointId)
	}
	if got.Asdu != client.GenTypeName(packet.Type) {
		t.Fatalf("expected asdu %s, got %s", client.GenTypeName(packet.Type), got.Asdu)
	}
	if got.AsduTypeId != int(packet.Type) {
		t.Fatalf("expected asduTypeId %d, got %d", int(packet.Type), got.AsduTypeId)
	}
	if got.PointType != int(client.GetDataType(packet.Type)) {
		t.Fatalf("expected pointType %d, got %d", int(client.GetDataType(packet.Type)), got.PointType)
	}
	if got.Coa != uint(packet.CommonAddr) {
		t.Fatalf("expected coa %d, got %d", packet.CommonAddr, got.Coa)
	}
	if got.Body != body {
		t.Fatalf("expected body pointer to be preserved")
	}
	if got.MetaData["stationId"] != "station-1" {
		t.Fatalf("expected metadata stationId station-1, got %v", got.MetaData["stationId"])
	}
	if _, ok := got.MetaData["traceId"]; ok {
		t.Fatalf("expected metaData NOT to contain traceId")
	}

	got.MetaData["stationId"] = "mutated-station"
	next := clientCall.newMsgBody(context.Background(), packet, "msg-2", packet.CommonAddr, body)
	if next.MetaData["stationId"] != "station-1" {
		t.Fatalf("expected next message metadata to use original stationId, got %v", next.MetaData["stationId"])
	}
	if meta["stationId"] != "station-1" {
		t.Fatalf("expected config metadata stationId not to be mutated, got %v", meta["stationId"])
	}
}

// 覆盖异步处理上下文：任务内带上整体超时的 deadline，并继承接收侧上下文的值。
func TestClientCallTaskContextHasDeadlineAndInheritsValues(t *testing.T) {
	linkID := util.LinkIDFromKey("link-a")
	clientCall := NewClientCall(&svc.ServiceContext{}, client.ClientConfig{Host: "127.0.0.1", Port: 2404, Station: "station-1", LinkKey: "link-a", LinkID: linkID})

	parent := context.WithValue(context.Background(), "station", "station-1")
	taskCtx, cancel := clientCall.newTaskContext(parent)
	defer cancel()

	deadline, ok := taskCtx.Deadline()
	if !ok {
		t.Fatal("expected task context to carry a deadline")
	}
	if remaining := time.Until(deadline); remaining <= 0 || remaining > asduTaskTimeout {
		t.Fatalf("unexpected task deadline in %s", remaining)
	}
	if got := taskCtx.Value("station"); got != "station-1" {
		t.Fatalf("expected task context to inherit station, got %v", got)
	}
}

func TestClientCallPushASDUKeepsNonBlockingSemantics(t *testing.T) {
	linkID := util.LinkIDFromKey("link-a")
	dsn := "file:" + t.TempDir() + "/clienthandler.db?_loc=auto&parseTime=true"
	db := gormx.MustOpenWithConf(gormx.Config{DataSource: dsn})
	db.MustAutoMigrate(&model.IecDevice{}, &model.IecDevicePointMapping{}, &model.IecLink{})
	t.Cleanup(func() {
		if sqlDB, err := db.DB.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	svcCtx := &svc.ServiceContext{DevicePointMappingStore: model.NewDevicePointMappingStore(db)}
	clientCall := NewClientCall(svcCtx, client.ClientConfig{Host: "127.0.0.1", Port: 2404, Station: "station-1", LinkKey: "link-a", LinkID: linkID})

	err := clientCall.pushASDU(context.Background(), &types.MsgBody{
		MsgId:   "msg-1",
		Station: "station-1",
		LinkKey: "link-a",
		LinkId:  linkID,
		Host:    "127.0.0.1",
		Port:    2404,
		Body:    &types.SinglePointInfo{Ioa: 1},
	}, 1)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
}
