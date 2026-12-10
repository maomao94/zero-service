package svc

import (
	"fmt"
	"strings"
	"testing"

	"zero-service/common/iec104/util"
)

// fakeQueue 记录入队内容，用于验证过滤逻辑而不启动真实批处理队列。
type fakeQueue struct {
	written []string
}

func (q *fakeQueue) Write(value string) error {
	q.written = append(q.written, value)
	return nil
}

func (q *fakeQueue) Close() {}

func TestASDUPusherWrite(t *testing.T) {
	overlong := strings.Repeat("d", util.DeviceIDMaxBytes+1)
	cases := []struct {
		name    string
		skip    bool
		raw     string
		written bool
	}{
		{"switch off keeps unmapped", false, `{"msgId":"m1"}`, true},
		{"switch off keeps unassigned", false, `{"pm":{"deviceId":"__unassigned__","businessType":"__unassigned__"}}`, true},
		{"mapped point written", true, `{"pm":{"deviceId":"device-1","businessType":"normal"}}`, true},
		{"missing pm skipped", true, `{"msgId":"m1"}`, false},
		{"empty device skipped", true, `{"pm":{"deviceId":"","businessType":"normal"}}`, false},
		{"blank device skipped", true, `{"pm":{"deviceId":" ","businessType":"normal"}}`, false},
		{"unassigned device skipped", true, `{"pm":{"deviceId":"__unassigned__","businessType":"normal"}}`, false},
		{"empty business type skipped", true, `{"pm":{"deviceId":"device-1","businessType":""}}`, false},
		{"unassigned business type skipped", true, `{"pm":{"deviceId":"device-1","businessType":"__unassigned__"}}`, false},
		{"overlong device skipped", true, fmt.Sprintf(`{"pm":{"deviceId":%q,"businessType":"normal"}}`, overlong), false},
		{"invalid json skipped", true, `{oops`, false},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			queue := &fakeQueue{}
			pusher := newASDUPusher(queue, tt.skip)
			if err := pusher.Write(tt.raw); err != nil {
				t.Fatalf("Write(%q) error: %v", tt.raw, err)
			}
			if got := len(queue.written) == 1; got != tt.written {
				t.Fatalf("Write(%q) written = %v, want %v", tt.raw, got, tt.written)
			}
		})
	}
}

// TestASDUPusherIndependentSwitches 验证 gRPC 与时序库通道各自独立开关：
// 未配置映射的 ASDU 只被开启开关的通道丢弃，另一个通道照常入队。
func TestASDUPusherIndependentSwitches(t *testing.T) {
	const unmapped = `{"pm":{"deviceId":"__unassigned__","businessType":"__unassigned__"}}`
	grpcQueue, tsdbQueue := &fakeQueue{}, &fakeQueue{}
	grpcPusher := newASDUPusher(grpcQueue, false)
	tsdbPusher := newASDUPusher(tsdbQueue, true)

	pushers := []*ASDUPusher{grpcPusher, tsdbPusher}
	for _, pusher := range pushers {
		if err := pusher.Write(unmapped); err != nil {
			t.Fatalf("Write(unmapped) error: %v", err)
		}
	}
	if len(grpcQueue.written) != 1 {
		t.Fatalf("grpc queue should keep unmapped asdu, got %d", len(grpcQueue.written))
	}
	if len(tsdbQueue.written) != 0 {
		t.Fatalf("tsdb queue should drop unmapped asdu, got %d", len(tsdbQueue.written))
	}
}
