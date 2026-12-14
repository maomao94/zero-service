package logic

import (
	"context"
	"errors"
	"fmt"

	"zero-service/common/antsx"
	"zero-service/common/errx"
	"zero-service/common/iec104/client"
	"zero-service/third_party/extproto"
)

// IEC104 控制类 RPC 的错误构造集中在本文件：码值选择、对外文案与失败原因映射只在这里维护。
// 各 logic 只调用对应的 wrap/new 函数，不再直接拼 extproto 码。

// wrapIecClientLookupError 包装 ClientManager 查询失败。
func wrapIecClientLookupError(err error) error {
	return errx.NewErrorByPbCodeWrap(extproto.Code__1_00_RPC, err, "获取IEC客户端失败")
}

// newIecClientNotFoundError 构造目标链路未在本节点注册的错误。
func newIecClientNotFoundError(host string, port uint32) error {
	return errx.NewErrorByPbCode(extproto.Code__1_00_RPC, "IEC客户端不存在: %s:%d", host, port)
}

// wrapIecSendError 直连下发失败：固定 100183，msg 带目标链路与底层原因。
func wrapIecSendError(err error, host string, port uint32, fallbackMsg string) error {
	if err == nil {
		return nil
	}
	return newIecCommandError(err, fmt.Sprintf("%s(%s:%d)", fallbackMsg, host, port))
}

// wrapIecAckError 带 ACK 的控制命令失败：按 ACK 超时、重复下发、从站拒绝、其他分类码值。
func wrapIecAckError(err error, fallbackMsg string) error {
	switch {
	case errors.Is(err, antsx.ErrReplyExpired), errors.Is(err, context.DeadlineExceeded):
		return newIecErrorWithCause(extproto.Code__1_00_TIMEOUT, err, "IEC控制命令ACK超时")
	case errors.Is(err, antsx.ErrDuplicateID):
		return newIecErrorWithCause(extproto.Code__1_00_BIZ_REPEAT, err, "IEC控制命令重复下发")
	case isCommandRejectedError(err):
		return newIecErrorWithCause(extproto.Code__1_00_BIZ_STATE, err, "IEC命令被设备拒绝")
	default:
		return newIecCommandError(err, fallbackMsg)
	}
}

// newIecErrorWithCause 生成“文案: 原始错误”的平台错误。
func newIecErrorWithCause(code extproto.Code, err error, prefix string) error {
	return errx.NewErrorByPbCodeWrap(code, err, "%s: %v", prefix, err)
}

// newIecCommandError 生成 100183 错误，msg 附带可读失败原因。
//
// 原因只来自 IEC104 链路状态与 ASDU 校验，不含凭据；原始错误仍作为 cause 交给服务端日志。
func newIecCommandError(err error, prefix string) error {
	if err == nil {
		return nil
	}
	return errx.NewErrorByPbCodeWrap(extproto.Code__1_00_THIRD_PARTY, err,
		fmt.Sprintf("%s: %s", prefix, client.DescribeSendError(err)))
}

// isCommandRejectedError 判断是否为从站否定确认。
func isCommandRejectedError(err error) bool {
	var rejected *client.CommandRejectedError
	return errors.As(err, &rejected)
}
