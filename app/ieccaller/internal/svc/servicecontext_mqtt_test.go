package svc

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"zero-service/app/ieccaller/internal/config"
	"zero-service/common/gormx"
	"zero-service/common/iec104/types"
	"zero-service/common/iec104/util"
	"zero-service/common/mqttx"
	"zero-service/model"
)

const (
	testHost      = "192.168.1.100"
	testPort      = 2404
	testStationID = "SITE_A"
	testIoa       = uint(16385)
)

// publishAttempt 记录一次 MQTT Publish 调用，便于断言 topic 生成结果和上下文超时。
type publishAttempt struct {
	topic       string
	payload     []byte
	timeout     time.Duration
	hasDeadline bool
	err         error
}

// fakeMqttClient 是 mqttx.Client 的测试实现，只记录发布行为。
type fakeMqttClient struct {
	mu          sync.Mutex
	attempts    []publishAttempt
	failTopic   map[string]error
	delay       time.Duration
	discard     bool // 置 true 时不记录 attempts，供 benchmark 使用
	inFlight    int
	maxInFlight int
}

func (f *fakeMqttClient) AddHandler(string, mqttx.ConsumeHandler) error { return nil }

func (f *fakeMqttClient) AddHandlerFunc(string, func(context.Context, []byte, string, string) error) error {
	return nil
}

func (f *fakeMqttClient) AddReplyRouter(string, mqttx.ConsumeHandler) error { return nil }

func (f *fakeMqttClient) Publish(ctx context.Context, topic string, payload []byte) error {
	attempt := publishAttempt{
		topic:   topic,
		payload: append([]byte(nil), payload...),
	}
	if deadline, ok := ctx.Deadline(); ok {
		attempt.hasDeadline = true
		attempt.timeout = time.Until(deadline)
	}

	f.mu.Lock()
	f.inFlight++
	if f.inFlight > f.maxInFlight {
		f.maxInFlight = f.inFlight
	}
	f.mu.Unlock()

	if f.delay > 0 {
		time.Sleep(f.delay)
	}

	f.mu.Lock()
	defer func() {
		f.inFlight--
		f.mu.Unlock()
	}()
	if f.discard {
		return nil
	}
	if err, ok := f.failTopic[topic]; ok {
		attempt.err = err
		f.attempts = append(f.attempts, attempt)
		return err
	}
	f.attempts = append(f.attempts, attempt)
	return nil
}

func (f *fakeMqttClient) PublishWithTrace(ctx context.Context, topic string, payload []byte) (string, error) {
	return "", f.Publish(ctx, topic, payload)
}

func (f *fakeMqttClient) Close() {}

func (f *fakeMqttClient) GetClientID() string { return "fake-mqtt-client" }

func (f *fakeMqttClient) snapshot() []publishAttempt {
	f.mu.Lock()
	defer f.mu.Unlock()
	attempts := make([]publishAttempt, len(f.attempts))
	copy(attempts, f.attempts)
	return attempts
}

func (f *fakeMqttClient) topics() []string {
	attempts := f.snapshot()
	topics := make([]string, 0, len(attempts))
	for _, attempt := range attempts {
		topics = append(topics, attempt.topic)
	}
	return topics
}

// maxConcurrent 返回观测到的最大并发发布数，用于验证分片并发与并发上限。
func (f *fakeMqttClient) maxConcurrent() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.maxInFlight
}

// newTestServiceContext 构造只启用 MQTT 推送的 ServiceContext。
// 默认并发度为 1（单协程串行），保证依赖发布顺序的断言稳定；并发场景用
// newTestServiceContextWithConcurrency 显式指定。
func newTestServiceContext(t *testing.T, topics []string, isPush bool, client mqttx.Client) ServiceContext {
	t.Helper()
	return newTestServiceContextWithConcurrency(t, topics, isPush, client, 1)
}

// newTestMappingStore 创建每个测试独立的 SQLite 临时关系库与 Store。
func newTestMappingStore(t *testing.T) (*gormx.DB, *model.DevicePointMappingStore) {
	t.Helper()
	dsn := "file:" + t.TempDir() + "/mapping.db?_loc=auto&parseTime=true"
	db := gormx.MustOpenWithConf(gormx.Config{DataSource: dsn})
	db.MustAutoMigrate(&model.IecDevice{}, &model.IecDevicePointMapping{}, &model.IecBusinessType{})
	t.Cleanup(func() {
		if sqlDB, err := db.DB.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	return db, model.NewDevicePointMappingStore(db)
}

// newTestServiceContextWithConcurrency 构造指定 MQTT 发布并发度的 ServiceContext。
func newTestServiceContextWithConcurrency(t *testing.T, topics []string, isPush bool, client mqttx.Client, concurrency int) ServiceContext {
	t.Helper()
	var cfg config.Config
	cfg.MqttConfig.Topic = topics
	cfg.MqttConfig.IsPush = isPush
	cfg.MqttConfig.Timeout = 2000
	cfg.MqttAsduChunkBytes = 32 * 1024
	cfg.MqttAsduFlushInterval = 100 * time.Millisecond
	cfg.MqttPublishConcurrency = concurrency
	db, store := newTestMappingStore(t)
	svcCtx := ServiceContext{
		Config:                  cfg,
		MqttClient:              client,
		DB:                      db,
		DevicePointMappingStore: store,
		IecDeviceStore:          model.NewIecDeviceStore(db),
		BusinessTypeStore:       model.NewBusinessTypeStore(db),
	}
	svcCtx.compileMqttTopicTemplates()
	if client != nil && isPush && len(topics) > 0 {
		svcCtx.MqttAsduPusher = NewMqttAsduPusher(
			client,
			svcCtx.mqttPublishTimeout(),
			cfg.MqttAsduChunkBytes,
			cfg.MqttAsduFlushInterval,
			cfg.MqttPublishConcurrency,
		)
	}
	return svcCtx
}

// flushMqttAsdu 等待 MQTT 推送队列排空，便于同步断言发布结果。
func flushMqttAsdu(svcCtx ServiceContext) {
	if svcCtx.MqttAsduPusher != nil {
		svcCtx.MqttAsduPusher.Close()
	}
}

func newTestMsgBody() *types.MsgBody {
	linkKey := "link-a"
	linkID := util.LinkIDFromKey(linkKey)
	return &types.MsgBody{
		MsgId:      "msg-001",
		Station:    testStationID,
		Host:       testHost,
		Port:       testPort,
		LinkKey:    linkKey,
		LinkId:     linkID,
		PointId:    util.PointID(linkID, 1, int64(testIoa)),
		Asdu:       "M_SP_NA_1",
		AsduTypeId: 1,
		PointType:  1,
		Coa:        1,
		Body:       &types.SinglePointInfo{Ioa: testIoa, Value: true},
		MetaData:   map[string]any{"stationId": testStationID},
	}
}

func assertTopics(t *testing.T, got, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("unexpected publish count: got %d (%v), want %d (%v)", len(got), got, len(want), want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("unexpected topic at index %d: got %q, want %q", i, got[i], want[i])
		}
	}
}

// 覆盖 PushASDU 中 topic 模板的逐条生成与发布：每条模板各发一次，携带同一份报文。
func TestPushASDUPublishesEachGeneratedTopic(t *testing.T) {
	fake := &fakeMqttClient{}
	svcCtx := newTestServiceContext(t, []string{
		"iec/asdu",
		"iec/asdu/{{.MetaData.stationId}}/{{.AsduTypeId}}",
		"iec/asdu/{{.Host}}/{{.Port}}",
		"iec/asdu/{{.MetaData.stationId}}/{{.Body.Ioa}}",
	}, true, fake)

	data := newTestMsgBody()
	if err := svcCtx.PushASDU(context.Background(), data, testIoa); err != nil {
		t.Fatalf("PushASDU failed: %v", err)
	}
	flushMqttAsdu(svcCtx)

	assertTopics(t, fake.topics(), []string{
		"iec/asdu",
		"iec/asdu/" + testStationID + "/1",
		"iec/asdu/" + testHost + "/2404",
		"iec/asdu/" + testStationID + "/16385",
	})

	attempts := fake.snapshot()
	for _, attempt := range attempts {
		if !attempt.hasDeadline {
			t.Errorf("topic %q published without deadline", attempt.topic)
			continue
		}
		if attempt.timeout <= 0 || attempt.timeout > 2100*time.Millisecond {
			t.Errorf("topic %q published with unexpected timeout %s", attempt.topic, attempt.timeout)
		}
		if attempt.err != nil {
			t.Errorf("topic %q unexpected publish error: %v", attempt.topic, attempt.err)
		}
	}

	if !bytes.Equal(attempts[0].payload, attempts[1].payload) ||
		!bytes.Equal(attempts[0].payload, attempts[2].payload) ||
		!bytes.Equal(attempts[0].payload, attempts[3].payload) {
		t.Fatalf("payload differs across topics")
	}

	var payload struct {
		MsgId      string `json:"msgId"`
		Host       string `json:"host"`
		Port       int    `json:"port"`
		AsduTypeId int    `json:"asduTypeId"`
		Coa        uint   `json:"coa"`
		Time       string `json:"time"`
		MetaData   struct {
			StationID string `json:"stationId"`
		} `json:"metaData"`
		Body struct {
			Ioa   uint `json:"ioa"`
			Value bool `json:"value"`
		} `json:"body"`
	}
	if err := json.Unmarshal(attempts[0].payload, &payload); err != nil {
		t.Fatalf("unmarshal payload failed: %v", err)
	}
	if payload.MsgId != "msg-001" || payload.Host != testHost || payload.Port != testPort {
		t.Fatalf("unexpected payload header: %+v", payload)
	}
	if payload.AsduTypeId != 1 || payload.Coa != 1 || payload.Body.Ioa != testIoa || !payload.Body.Value {
		t.Fatalf("unexpected payload body: %+v", payload)
	}
	if payload.MetaData.StationID != testStationID {
		t.Fatalf("unexpected metaData.stationId: %q", payload.MetaData.StationID)
	}
	if payload.Time == "" {
		t.Fatal("payload time should be filled before publish")
	}
}

// 多个模板渲染出相同 topic 时只发布一次，保留首次出现的顺序。
func TestPushASDUDeduplicatesGeneratedTopics(t *testing.T) {
	fake := &fakeMqttClient{}
	svcCtx := newTestServiceContext(t, []string{
		"iec/asdu",
		"iec/asdu/{{.Host}}",
		"iec/asdu", // 重复静态模板
		"iec/asdu/{{.Host}}/{{.Port}}",
		"iec/asdu/{{.Host}}", // 动态渲染后与前面重复
	}, true, fake)

	if err := svcCtx.PushASDU(context.Background(), newTestMsgBody(), testIoa); err != nil {
		t.Fatalf("PushASDU failed: %v", err)
	}
	flushMqttAsdu(svcCtx)

	assertTopics(t, fake.topics(), []string{
		"iec/asdu",
		"iec/asdu/" + testHost,
		"iec/asdu/" + testHost + "/2404",
	})
}

// 模板生成失败时只跳过该条模板，后续模板仍要发布。
func TestPushASDUSkipsInvalidTopicPatternAndContinues(t *testing.T) {
	fake := &fakeMqttClient{}
	svcCtx := newTestServiceContext(t, []string{
		"iec/asdu/{{.host}}", // Go 模板字段大小写不匹配
		"iec/asdu//invalid",  // 连续斜杠
		"iec/asdu/+/invalid", // 发布侧禁止通配符
		"iec/asdu/{{.Host}}/{{.Port}}",
	}, true, fake)

	if err := svcCtx.PushASDU(context.Background(), newTestMsgBody(), testIoa); err != nil {
		t.Fatalf("PushASDU failed: %v", err)
	}
	flushMqttAsdu(svcCtx)

	assertTopics(t, fake.topics(), []string{"iec/asdu/" + testHost + "/2404"})
}

// 点位映射模板依赖 data.Pm：未配置映射时自动补建默认映射，命中映射后按配置渲染。
func TestPushASDUDeviceTopicRequiresPointMapping(t *testing.T) {
	t.Run("without point mapping", func(t *testing.T) {
		fake := &fakeMqttClient{}
		svcCtx := newTestServiceContext(t, []string{
			"iec/asdu/device/{{.Pm.DeviceId}}",
			"iec/asdu/ext1/{{.Pm.Ext1}}",
			"iec/asdu/{{.Host}}",
		}, true, fake)

		data := newTestMsgBody()
		if err := svcCtx.PushASDU(context.Background(), data, testIoa); err != nil {
			t.Fatalf("PushASDU failed: %v", err)
		}
		flushMqttAsdu(svcCtx)

		assertTopics(t, fake.topics(), []string{
			"iec/asdu/device/" + util.Unassigned,
			"iec/asdu/" + testHost,
		})
	})

	t.Run("with point mapping", func(t *testing.T) {
		fake := &fakeMqttClient{}
		svcCtx := newTestServiceContext(t, []string{
			"iec/asdu/device/{{.Pm.DeviceId}}",
			"iec/asdu/ext1/{{.Pm.Ext1}}",
		}, true, fake)

		if _, err := svcCtx.IecDeviceStore.Create(context.Background(), &model.IecDevice{
			Station:    testStationID,
			DeviceId:   "device-1",
			DeviceName: "设备1",
		}); err != nil {
			t.Fatalf("create device: %v", err)
		}
		linkKey := "link-a"
		if _, err := svcCtx.DevicePointMappingStore.Create(context.Background(), &model.IecDevicePointMapping{
			Station:    testStationID,
			LinkKey:    linkKey,
			LinkId:     util.LinkIDFromKey(linkKey),
			Host:       testHost,
			Port:       testPort,
			Coa:        1,
			Ioa:        int(testIoa),
			DeviceId:   "device-1",
			PointName:  model.NullableString("测试点位"),
			PointType:  1,
			EnablePush: 1,
			Ext1:       sql.NullString{String: "alarm", Valid: true},
		}); err != nil {
			t.Fatalf("create mapping: %v", err)
		}

		data := newTestMsgBody()
		if err := svcCtx.PushASDU(context.Background(), data, testIoa); err != nil {
			t.Fatalf("PushASDU failed: %v", err)
		}
		flushMqttAsdu(svcCtx)

		assertTopics(t, fake.topics(), []string{
			"iec/asdu/device/device-1",
			"iec/asdu/ext1/alarm",
		})
	})
}

// 单条发布失败只记录日志，不能中断后续 topic。
func TestPushASDUContinuesAfterPublishError(t *testing.T) {
	fake := &fakeMqttClient{failTopic: map[string]error{
		"iec/asdu/2": errors.New("broker rejected"),
	}}
	svcCtx := newTestServiceContext(t, []string{
		"iec/asdu/1",
		"iec/asdu/2",
		"iec/asdu/3",
	}, true, fake)

	if err := svcCtx.PushASDU(context.Background(), newTestMsgBody(), testIoa); err != nil {
		t.Fatalf("PushASDU should not propagate publish error: %v", err)
	}
	flushMqttAsdu(svcCtx)

	assertTopics(t, fake.topics(), []string{"iec/asdu/1", "iec/asdu/2", "iec/asdu/3"})
	if err := fake.snapshot()[1].err; err == nil || err.Error() != "broker rejected" {
		t.Fatalf("unexpected error recorded for failed topic: %v", err)
	}
}

// 关闭 MQTT 推送或未配置主题时不得发起发布。
func TestPushASDUSkipsWhenPushDisabledOrTopicEmpty(t *testing.T) {
	t.Run("push disabled", func(t *testing.T) {
		fake := &fakeMqttClient{}
		svcCtx := newTestServiceContext(t, []string{"iec/asdu/{{.Host}}"}, false, fake)

		if err := svcCtx.PushASDU(context.Background(), newTestMsgBody(), testIoa); err != nil {
			t.Fatalf("PushASDU failed: %v", err)
		}
		assertTopics(t, fake.topics(), nil)
	})

	t.Run("topic empty", func(t *testing.T) {
		fake := &fakeMqttClient{}
		svcCtx := newTestServiceContext(t, nil, true, fake)

		if err := svcCtx.PushASDU(context.Background(), newTestMsgBody(), testIoa); err != nil {
			t.Fatalf("PushASDU failed: %v", err)
		}
		assertTopics(t, fake.topics(), nil)
	})
}

// topic 模板在启动期预编译；语法错误的模板在启动期丢弃，不影响其余模板。
func TestCompileMqttTopicTemplates(t *testing.T) {
	svcCtx := newTestServiceContext(t, []string{
		"iec/asdu/{{.Host}}",
		"iec/asdu/{{.Host}",             // 模板未闭合，启动期丢弃
		"iec/asdu/{{.Host | nopeFunc}}", // 未定义函数，启动期丢弃
		"iec/asdu/{{.Station}}",
	}, true, &fakeMqttClient{})

	if got := len(svcCtx.mqttTopicTemplates); got != 2 {
		t.Fatalf("compiled template count: got %d, want 2", got)
	}

	patterns := make([]string, 0, len(svcCtx.mqttTopicTemplates))
	for _, tmpl := range svcCtx.mqttTopicTemplates {
		patterns = append(patterns, tmpl.Pattern())
	}
	want := []string{"iec/asdu/{{.Host}}", "iec/asdu/{{.Station}}"}
	if len(patterns) != len(want) || patterns[0] != want[0] || patterns[1] != want[1] {
		t.Fatalf("unexpected compiled patterns: %v, want %v", patterns, want)
	}
}

// MQTT 发布按 topic 分片并发：不同 topic 可同时发布，单 topic 内保持入队顺序，并发度不超过配置。
func TestMqttPusherPublishesByTopicShard(t *testing.T) {
	fake := &fakeMqttClient{delay: 15 * time.Millisecond}
	svcCtx := newTestServiceContextWithConcurrency(t, []string{
		"iec/asdu/{{.Host}}",
		"iec/asdu/{{.Station}}/{{.AsduTypeId}}",
		"iec/asdu/{{.Station}}/{{.Body.Ioa}}",
		"iec/asdu/raw",
	}, true, fake, 4)

	for i := 0; i < 3; i++ {
		data := newTestMsgBody()
		data.MsgId = fmt.Sprintf("msg-%d", i)
		data.Station = testStationID
		if err := svcCtx.PushASDU(context.Background(), data, testIoa); err != nil {
			t.Fatalf("PushASDU failed: %v", err)
		}
	}
	flushMqttAsdu(svcCtx)

	attempts := fake.snapshot()
	if len(attempts) != 12 {
		t.Fatalf("unexpected publish count: got %d, want 12", len(attempts))
	}
	if got := fake.maxConcurrent(); got < 2 || got > 4 {
		t.Fatalf("unexpected concurrent publishes: got %d, want 2~4", got)
	}

	// 每个 topic 收到 3 条，且 msgId 顺序与推送顺序一致。
	perTopic := make(map[string][]string)
	for _, attempt := range attempts {
		var payload struct {
			MsgId string `json:"msgId"`
		}
		if err := json.Unmarshal(attempt.payload, &payload); err != nil {
			t.Fatalf("unmarshal payload failed: %v", err)
		}
		perTopic[attempt.topic] = append(perTopic[attempt.topic], payload.MsgId)
	}
	wantTopics := []string{
		"iec/asdu/" + testHost,
		"iec/asdu/" + testStationID + "/1",
		fmt.Sprintf("iec/asdu/%s/%d", testStationID, testIoa),
		"iec/asdu/raw",
	}
	for _, topic := range wantTopics {
		got := perTopic[topic]
		want := []string{"msg-0", "msg-1", "msg-2"}
		if len(got) != len(want) {
			t.Fatalf("topic %q publishes: got %v, want %v", topic, got, want)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("topic %q out of order: got %v, want %v", topic, got, want)
			}
		}
	}
}

// 并发度配置为 1 时退回单协程串行发布。
func TestMqttPusherConcurrencyOneIsSerial(t *testing.T) {
	fake := &fakeMqttClient{delay: 5 * time.Millisecond}
	svcCtx := newTestServiceContextWithConcurrency(t, []string{
		"iec/asdu/{{.Host}}",
		"iec/asdu/{{.Station}}",
		"iec/asdu/raw",
	}, true, fake, 1)

	data := newTestMsgBody()
	data.Station = testStationID
	if err := svcCtx.PushASDU(context.Background(), data, testIoa); err != nil {
		t.Fatalf("PushASDU failed: %v", err)
	}
	flushMqttAsdu(svcCtx)

	if got := len(fake.snapshot()); got != 3 {
		t.Fatalf("unexpected publish count: got %d, want 3", got)
	}
	if got := fake.maxConcurrent(); got != 1 {
		t.Fatalf("serial publish should never overlap: got %d", got)
	}
}

// 并发度上限必须被严格遵守。
func TestMqttPusherConcurrencyIsBounded(t *testing.T) {
	fake := &fakeMqttClient{delay: 10 * time.Millisecond}
	svcCtx := newTestServiceContextWithConcurrency(t, []string{
		"iec/asdu/a", "iec/asdu/b", "iec/asdu/c", "iec/asdu/d", "iec/asdu/e", "iec/asdu/f",
	}, true, fake, 2)

	if err := svcCtx.PushASDU(context.Background(), newTestMsgBody(), testIoa); err != nil {
		t.Fatalf("PushASDU failed: %v", err)
	}
	flushMqttAsdu(svcCtx)

	if got := len(fake.snapshot()); got != 6 {
		t.Fatalf("unexpected publish count: got %d, want 6", got)
	}
	if got := fake.maxConcurrent(); got > 2 {
		t.Fatalf("concurrency exceeded limit: got %d, want <= 2", got)
	}
}

// 同一点位在单个 topic 下串行保序，不同点位可并行：只有一个 topic 时也要能并发。
func TestMqttPusherShardsByTopicAndPoint(t *testing.T) {
	fake := &fakeMqttClient{delay: 10 * time.Millisecond}
	svcCtx := newTestServiceContextWithConcurrency(t, []string{"iec/asdu"}, true, fake, 4)

	for i := 0; i < 8; i++ {
		data := newTestMsgBody()
		data.MsgId = fmt.Sprintf("msg-%d", i)
		data.Coa = uint(i + 1)
		data.PointId = util.PointID(data.LinkId, uint32(data.Coa), int64(testIoa))
		if err := svcCtx.PushASDU(context.Background(), data, testIoa); err != nil {
			t.Fatalf("PushASDU failed: %v", err)
		}
	}
	flushMqttAsdu(svcCtx)

	if got := len(fake.snapshot()); got != 8 {
		t.Fatalf("unexpected publish count: got %d, want 8", got)
	}
	if got := fake.maxConcurrent(); got < 2 {
		t.Fatalf("distinct points on the same topic should publish concurrently: got %d", got)
	}
}

// benchmarkMqttPusher 模拟 QoS1 单次发布固定等待，对比串行与分片并发的吞吐。
func benchmarkMqttPusher(b *testing.B, concurrency int) {
	const publishDelay = 200 * time.Microsecond
	client := &fakeMqttClient{delay: publishDelay, discard: true}
	pusher := NewMqttAsduPusher(client, time.Second, 32*1024, time.Millisecond, concurrency)
	msg := asduPushMessage{
		payload: []byte(`{"msgId":"bench","station":"S"}`),
		topics:  []string{"iec/asdu", "iec/asdu/S/1", "iec/asdu/S/2", "iec/asdu/S/3", "iec/asdu/S/4"},
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := pusher.Write(msg); err != nil {
			b.Fatal(err)
		}
		pusher.Wait()
	}
}

func BenchmarkMqttPusherPublishSerial(b *testing.B) {
	benchmarkMqttPusher(b, 1)
}

func BenchmarkMqttPusherPublishConcurrent4(b *testing.B) {
	benchmarkMqttPusher(b, 4)
}

// MQTT 客户端未初始化时只记录错误日志，不能 panic。
func TestPushASDUNilMqttClientDoesNotPanic(t *testing.T) {
	svcCtx := newTestServiceContext(t, []string{"iec/asdu/{{.Host}}"}, true, nil)

	if err := svcCtx.PushASDU(context.Background(), newTestMsgBody(), testIoa); err != nil {
		t.Fatalf("PushASDU failed: %v", err)
	}
}

// 发布上下文超时跟随 MqttConfig.Timeout，未配置时与 mqttx 的 30s 兜底保持一致。
func TestMqttPublishTimeoutFollowsConfig(t *testing.T) {
	var svcCtx ServiceContext
	if got := svcCtx.mqttPublishTimeout(); got != 30*time.Second {
		t.Fatalf("default timeout: got %s, want %s", got, 30*time.Second)
	}

	svcCtx.Config.MqttConfig.Timeout = 2000
	if got := svcCtx.mqttPublishTimeout(); got != 2*time.Second {
		t.Fatalf("configured timeout: got %s, want %s", got, 2*time.Second)
	}
}
