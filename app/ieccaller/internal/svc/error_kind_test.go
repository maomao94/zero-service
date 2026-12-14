package svc

import (
	"errors"
	"fmt"
	"testing"

	"zero-service/common/iec104/client"
	"zero-service/common/mqttx/broadcast"
)

// TestRegisterBroadcastErrorKinds 验证跨节点广播的 IEC104 业务错误类别可双向还原。
func TestRegisterBroadcastErrorKinds(t *testing.T) {
	registerBroadcastErrorKinds()

	tests := []struct {
		name    string
		kind    string
		err     error
		restore func(t *testing.T, restored error)
	}{
		{
			name: "not connected",
			kind: errKindIECNotConnected,
			err:  client.NotConnected,
			restore: func(t *testing.T, restored error) {
				if !errors.Is(restored, client.NotConnected) {
					t.Fatalf("restored error %v is not NotConnected", restored)
				}
			},
		},
		{
			name: "not started",
			kind: errKindIECNotStarted,
			err:  client.NotStarted,
			restore: func(t *testing.T, restored error) {
				if !errors.Is(restored, client.NotStarted) {
					t.Fatalf("restored error %v is not NotStarted", restored)
				}
			},
		},
		{
			name: "device rejected",
			kind: errKindIECRejected,
			err:  &client.CommandRejectedError{TypeID: 46, Coa: 1, Ioa: 1001},
			restore: func(t *testing.T, restored error) {
				var rejected *client.CommandRejectedError
				if !errors.As(restored, &rejected) {
					t.Fatalf("restored error %v is not CommandRejectedError", restored)
				}
				if rejected.Cot != "UnknownIOA" {
					t.Fatalf("rejected.Cot = %q, want UnknownIOA", rejected.Cot)
				}
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// 执行节点在 ACK 前会附加可读原因，包装后仍要命中业务类别。
			if got := broadcast.NormalizeErrorKind(client.WithSendErrorReason(fmt.Errorf("send: %w", tt.err))); got != tt.kind {
				t.Fatalf("NormalizeErrorKind() = %q, want %q", got, tt.kind)
			}
			msg := "command rejected: cot=UnknownIOA isNegative=true typeId=46 coa=1 ioa=1001"
			tt.restore(t, broadcast.ErrorFromKind(tt.kind, msg))
		})
	}
}
