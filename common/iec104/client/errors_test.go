package client

import (
	"errors"
	"fmt"
	"testing"

	"github.com/wendy512/go-iecp5/asdu"
	"github.com/wendy512/go-iecp5/cs104"
)

func TestDescribeSendError(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want string
	}{
		{"nil", nil, ""},
		{"not connected", NotConnected, "IEC客户端未连接，目标链路未建立或已断开"},
		{"not started", NotStarted, "IEC链路已连接但数据传输尚未激活（未收到 START_DT 确认），从站可能未响应启动帧"},
		{"wrapped not started", fmt.Errorf("send failed: %w", NotStarted), "IEC链路已连接但数据传输尚未激活（未收到 START_DT 确认），从站可能未响应启动帧"},
		{"link not active", cs104.ErrNotActive, "IEC链路未激活，命令未发送"},
		{"asdu ca zero", asdu.ErrCommonAddrZero, "公共地址 COA 不能为 0"},
		{"asdu ioa fit", asdu.ErrInfoObjAddrFit, "信息对象地址 IOA 超出链路 ASDU 参数范围"},
		{"unknown falls back", errors.New("boom"), "boom"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := DescribeSendError(tt.err); got != tt.want {
				t.Fatalf("DescribeSendError() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestWithSendErrorReason(t *testing.T) {
	wrapped := WithSendErrorReason(fmt.Errorf("send failed: %w", NotConnected))
	if wrapped == nil {
		t.Fatal("WithSendErrorReason() = nil")
	}
	if got, want := wrapped.Error(), "IEC客户端未连接，目标链路未建立或已断开"; got != want {
		t.Fatalf("Error() = %q, want %q", got, want)
	}
	if !errors.Is(wrapped, NotConnected) {
		t.Fatal("WithSendErrorReason() must keep the original error chain")
	}

	raw := errors.New("boom")
	if got := WithSendErrorReason(raw); got != raw {
		t.Fatalf("unknown error must be returned as-is, got %v", got)
	}
	if got := WithSendErrorReason(nil); got != nil {
		t.Fatalf("nil error must stay nil, got %v", got)
	}
}
