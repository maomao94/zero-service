package logic

import (
	"errors"
	"strings"
	"testing"

	"zero-service/common/antsx"
	"zero-service/common/errx"
	"zero-service/common/iec104/client"
	"zero-service/third_party/extproto"
)

func TestWrapIecClientLookupError(t *testing.T) {
	cause := errors.New("manager unavailable")
	code, msg := errx.CodeFromStatus(wrapIecClientLookupError(cause))
	if code != int(extproto.Code__1_00_RPC) {
		t.Fatalf("code = %d, want %d", code, int(extproto.Code__1_00_RPC))
	}
	if !strings.Contains(msg, "获取IEC客户端失败") {
		t.Fatalf("msg = %q, want it to contain 获取IEC客户端失败", msg)
	}
}

func TestNewIecClientNotFoundError(t *testing.T) {
	code, msg := errx.CodeFromStatus(newIecClientNotFoundError("10.0.0.10", 2404))
	if code != int(extproto.Code__1_00_RPC) {
		t.Fatalf("code = %d, want %d", code, int(extproto.Code__1_00_RPC))
	}
	if want := "IEC客户端不存在: 10.0.0.10:2404"; msg != want {
		t.Fatalf("msg = %q, want %q", msg, want)
	}
}

func TestWrapIecSendErrorIncludesReason(t *testing.T) {
	err := wrapIecSendError(client.NotConnected, "10.10.11.25", 12404, "IEC发送总召唤失败")

	code, msg := errx.CodeFromStatus(err)
	if code != int(extproto.Code__1_00_THIRD_PARTY) {
		t.Fatalf("code = %d, want %d", code, int(extproto.Code__1_00_THIRD_PARTY))
	}
	for _, want := range []string{"IEC发送总召唤失败", "10.10.11.25:12404", "IEC客户端未连接"} {
		if !strings.Contains(msg, want) {
			t.Fatalf("msg = %q, want it to contain %q", msg, want)
		}
	}
	if !errors.Is(err, client.NotConnected) {
		t.Fatal("wrapped error must keep the original cause")
	}
}

func TestWrapIecSendErrorKeepsUnknownReason(t *testing.T) {
	cause := errors.New("buffer is full")
	_, msg := errx.CodeFromStatus(wrapIecSendError(cause, "10.0.0.1", 2404, "IEC发送读命令失败"))
	if !strings.Contains(msg, cause.Error()) {
		t.Fatalf("msg = %q, want it to contain %q", msg, cause.Error())
	}
}

func TestWrapIecSendErrorNil(t *testing.T) {
	if err := wrapIecSendError(nil, "10.0.0.1", 2404, "IEC发送测试命令失败"); err != nil {
		t.Fatalf("wrapIecSendError(nil) = %v, want nil", err)
	}
}

func TestWrapIecAckError(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		wantCode extproto.Code
		wantMsg  string
	}{
		{"ack timeout", antsx.ErrReplyExpired, extproto.Code__1_00_TIMEOUT, "IEC控制命令ACK超时"},
		{"duplicate", antsx.ErrDuplicateID, extproto.Code__1_00_BIZ_REPEAT, "IEC控制命令重复下发"},
		{
			name:     "device rejected",
			err:      &client.CommandRejectedError{Cot: "UnknownIOA", IsNegative: true},
			wantCode: extproto.Code__1_00_BIZ_STATE,
			wantMsg:  "IEC命令被设备拒绝",
		},
		{"send failure", client.NotStarted, extproto.Code__1_00_THIRD_PARTY, "IEC发送单点命令失败"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, msg := errx.CodeFromStatus(wrapIecAckError(tt.err, "IEC发送单点命令失败"))
			if code != int(tt.wantCode) {
				t.Fatalf("code = %d, want %d", code, int(tt.wantCode))
			}
			if !strings.Contains(msg, tt.wantMsg) {
				t.Fatalf("msg = %q, want it to contain %q", msg, tt.wantMsg)
			}
		})
	}
}
