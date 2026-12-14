package dispatch

import (
	"context"
	"errors"
	"testing"

	"zero-service/app/bridgemodbus/bridgemodbus"
	"zero-service/app/podengine/podengine"
	"zero-service/common/errx"
	"zero-service/third_party/extproto"

	"google.golang.org/grpc"
)

type fakePodEngine struct {
	podengine.PodEngineClient
	listRes *podengine.ListPodsRes
	listErr error
}

func (f *fakePodEngine) ListPods(ctx context.Context, in *podengine.ListPodsReq, opts ...grpc.CallOption) (*podengine.ListPodsRes, error) {
	return f.listRes, f.listErr
}

type fakeBridgeModbus struct {
	bridgemodbus.BridgeModbusClient
	readRes  *bridgemodbus.ReadHoldingRegistersRes
	writeRes *bridgemodbus.WriteSingleCoilRes
}

func (f *fakeBridgeModbus) ReadHoldingRegisters(ctx context.Context, in *bridgemodbus.ReadHoldingRegistersReq, opts ...grpc.CallOption) (*bridgemodbus.ReadHoldingRegistersRes, error) {
	return f.readRes, nil
}

func (f *fakeBridgeModbus) WriteSingleCoil(ctx context.Context, in *bridgemodbus.WriteSingleCoilReq, opts ...grpc.CallOption) (*bridgemodbus.WriteSingleCoilRes, error) {
	return f.writeRes, nil
}

func TestRegistryUnknownMethod(t *testing.T) {
	registry := NewRegistry(&fakePodEngine{}, nil, nil, nil, nil)
	_, err := registry.Invoke(context.Background(), "pod.unknown", `{}`)
	if !errx.IsErrorByPbCode(err, extproto.Code__1_30_METHOD_NOT_OPEN) {
		t.Fatalf("error = %v, want 130004", err)
	}
}

func TestRegistryInvalidData(t *testing.T) {
	registry := NewRegistry(&fakePodEngine{}, nil, nil, nil, nil)
	for _, data := range []string{`{"pageSize":"abc"}`, `{`} {
		_, err := registry.Invoke(context.Background(), MethodPodList, data)
		if !errx.IsErrorByPbCode(err, extproto.Code__1_00_PARAM) {
			t.Fatalf("data %s error = %v, want 100020", data, err)
		}
	}
}

// TestRegistryIgnoresUnknownFields 未知字段按 go-zero 网关惯例忽略：
// 既不报错，也不会透传给下游（proto 消息无对应槽位）。
func TestRegistryIgnoresUnknownFields(t *testing.T) {
	registry := NewRegistry(&fakePodEngine{listRes: &podengine.ListPodsRes{}}, nil, nil, nil, nil)
	if _, err := registry.Invoke(context.Background(), MethodPodList, `{"unknownField":1,"legacyLimit":10}`); err != nil {
		t.Fatalf("unknown field should be ignored, got error: %v", err)
	}
}

func TestRegistryEmptyData(t *testing.T) {
	registry := NewRegistry(&fakePodEngine{listRes: &podengine.ListPodsRes{Total: 0}}, nil, nil, nil, nil)
	msg, err := registry.Invoke(context.Background(), MethodPodList, "")
	if err != nil {
		t.Fatalf("invoke error = %v", err)
	}
	if msg.(*podengine.ListPodsRes).Total != 0 {
		t.Fatalf("unexpected response: %v", msg)
	}
}

func TestRegistryRelaysPodList(t *testing.T) {
	registry := NewRegistry(&fakePodEngine{listRes: &podengine.ListPodsRes{Total: 1}}, nil, nil, nil, nil)
	msg, err := registry.Invoke(context.Background(), MethodPodList, `{"pageSize":100}`)
	if err != nil {
		t.Fatalf("invoke error = %v", err)
	}
	if msg.(*podengine.ListPodsRes).Total != 1 {
		t.Fatalf("unexpected response: %v", msg)
	}
}

func TestRegistryPropagatesDownstreamError(t *testing.T) {
	registry := NewRegistry(&fakePodEngine{listErr: errors.New("boom")}, nil, nil, nil, nil)
	if _, err := registry.Invoke(context.Background(), MethodPodList, `{}`); err == nil {
		t.Fatal("expected downstream error")
	}
}

func TestRegistryRelaysPodLifecycle(t *testing.T) {
	conn := &recordingConn{}
	registry := NewRegistry(podengine.NewPodEngineClient(conn), nil, nil, nil, nil)
	for _, tc := range []struct {
		method string
		data   string
		rpc    string
	}{
		{MethodPodCreate, `{"name":"demo","spec":{"containers":[{"name":"app","image":"nginx"}],"restartPolicy":"no","networkMode":"bridge"}}`, "/podengine.PodEngine/CreatePod"},
		{MethodPodListNodes, `{"includeStats":true}`, "/podengine.PodEngine/ListNodes"},
		{MethodPodStart, `{"id":"abc"}`, "/podengine.PodEngine/StartPod"},
		{MethodPodStop, `{"id":"abc"}`, "/podengine.PodEngine/StopPod"},
		{MethodPodRestart, `{"id":"abc"}`, "/podengine.PodEngine/RestartPod"},
		{MethodPodPause, `{"id":"abc"}`, "/podengine.PodEngine/PausePod"},
		{MethodPodUnpause, `{"id":"abc"}`, "/podengine.PodEngine/UnpausePod"},
		{MethodPodLogs, `{"id":"abc","tail":100}`, "/podengine.PodEngine/GetPodLogs"},
		{MethodPodDelete, `{"id":"abc"}`, "/podengine.PodEngine/DeletePod"},
		{MethodImagePull, `{"reference":"nginx:1.27"}`, "/podengine.PodEngine/PullImage"},
		{MethodImageRemove, `{"id":"abc"}`, "/podengine.PodEngine/RemoveImage"},
	} {
		conn.method = ""
		if _, err := registry.Invoke(context.Background(), tc.method, tc.data); err != nil {
			t.Fatalf("%s: invoke error = %v", tc.method, err)
		}
		if conn.method != tc.rpc {
			t.Fatalf("%s: downstream = %s, want %s", tc.method, conn.method, tc.rpc)
		}
	}
}

func TestRegistryRelaysModbusRead(t *testing.T) {
	modbusClient := &fakeBridgeModbus{readRes: &bridgemodbus.ReadHoldingRegistersRes{
		UintValues: []uint32{100},
		IntValues:  []int32{100},
	}}
	registry := NewRegistry(&fakePodEngine{}, modbusClient, nil, nil, nil)

	msg, err := registry.Invoke(context.Background(), MethodModbusReadHoldingRegisters, `{"address":0,"quantity":1}`)
	if err != nil {
		t.Fatalf("invoke error = %v", err)
	}
	res := msg.(*bridgemodbus.ReadHoldingRegistersRes)
	if len(res.UintValues) != 1 || res.UintValues[0] != 100 {
		t.Fatalf("unexpected response: %v", res)
	}
}

func TestRegistryRelaysModbusWrite(t *testing.T) {
	modbusClient := &fakeBridgeModbus{writeRes: &bridgemodbus.WriteSingleCoilRes{Results: []byte{0xFF, 0x00}}}
	registry := NewRegistry(&fakePodEngine{}, modbusClient, nil, nil, nil)

	msg, err := registry.Invoke(context.Background(), MethodModbusWriteSingleCoil, `{"address":0,"value":true}`)
	if err != nil {
		t.Fatalf("invoke error = %v", err)
	}
	res := msg.(*bridgemodbus.WriteSingleCoilRes)
	if string(res.Results) != string([]byte{0xFF, 0x00}) {
		t.Fatalf("unexpected response: %v", res)
	}
}

func TestPodmanRoutesCoverAllRPCs(t *testing.T) {
	conn := &recordingConn{}
	registry := NewRegistry(podengine.NewPodEngineClient(conn), nil, nil, nil, nil)
	service := podengine.File_podengine_proto.Services().ByName("PodEngine")
	if service == nil {
		t.Fatal("PodEngine service descriptor not found")
	}
	for i := 0; i < service.Methods().Len(); i++ {
		rpc := service.Methods().Get(i)
		key := podMethodKey(string(rpc.Name()))
		t.Run(key, func(t *testing.T) {
			conn.method = ""
			if _, err := registry.Invoke(context.Background(), key, `{}`); err != nil {
				t.Fatalf("method %s not routed: %v", key, err)
			}
			want := "/podengine.PodEngine/" + string(rpc.Name())
			if conn.method != want {
				t.Fatalf("method %s routed to %s, want %s", key, conn.method, want)
			}
		})
	}
}

// podMethodKeys 显式维护 RPC 到开放 method 的映射；
// 新增 RPC 时若忘记注册路由，TestPodmanRoutesCoverAllRPCs 会直接失败。
var podMethodKeys = map[string]string{
	"CreatePod":   MethodPodCreate,
	"ListPods":    MethodPodList,
	"GetPod":      MethodPodGet,
	"GetPodStats": MethodPodStats,
	"GetPodLogs":  MethodPodLogs,
	"StartPod":    MethodPodStart,
	"StopPod":     MethodPodStop,
	"RestartPod":  MethodPodRestart,
	"PausePod":    MethodPodPause,
	"UnpausePod":  MethodPodUnpause,
	"DeletePod":   MethodPodDelete,
	"ListNodes":   MethodPodListNodes,
	"ListImages":  MethodImageList,
	"PullImage":   MethodImagePull,
	"RemoveImage": MethodImageRemove,
}

func podMethodKey(name string) string {
	return podMethodKeys[name]
}
