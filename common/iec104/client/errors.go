package client

import (
	"errors"
	"fmt"

	"github.com/wendy512/go-iecp5/asdu"
	"github.com/wendy512/go-iecp5/cs104"
)

var (
	NotConnected = errors.New("the service request can not be executed because the client is not yet connected")
	// NotStarted 表示 TCP 已连接但数据传输尚未激活（未收到 START_DT_CONFIRM），
	// 属于可重试的临时状态，通常出现在链路重连后的握手窗口内。
	NotStarted = errors.New("the service request can not be executed because the client has not activated data transfer")
)

// DescribeSendError 返回 IEC104 命令发送失败的可读原因。
//
// 已知的链路状态与 ASDU 校验错误转成中文说明，便于调用方与现场直接判断；
// 未识别的错误回退原始文本。发送阶段错误只含协议状态，不含凭据或连接串。
func DescribeSendError(err error) string {
	if err == nil {
		return ""
	}
	if reason, ok := commandErrorReason(err); ok {
		return reason
	}
	return err.Error()
}

// WithSendErrorReason 给已知的发送阶段错误附加中文原因，同时保留原始错误链。
//
// 未识别的错误原样返回：广播 ack 依赖原始文案解析从站拒绝信息（如 cot=...），
// 不能在这里改写。
func WithSendErrorReason(err error) error {
	reason, ok := commandErrorReason(err)
	if !ok {
		return err
	}
	return &describedError{cause: err, message: reason}
}

type describedError struct {
	cause   error
	message string
}

func (e *describedError) Error() string { return e.message }

func (e *describedError) Unwrap() error { return e.cause }

// commandErrorReason 把已知的 IEC104 链路状态与 ASDU 校验错误映射为可读失败原因，
// 第二个返回值表示是否命中已知错误。
func commandErrorReason(err error) (string, bool) {
	switch {
	case errors.Is(err, NotConnected):
		return "IEC客户端未连接，目标链路未建立或已断开", true
	case errors.Is(err, NotStarted):
		return "IEC链路已连接但数据传输尚未激活（未收到 START_DT 确认），从站可能未响应启动帧", true
	case errors.Is(err, cs104.ErrNotActive):
		return "IEC链路未激活，命令未发送", true
	case errors.Is(err, cs104.ErrUseClosedConnection):
		return "IEC连接已关闭，命令未发送", true
	case errors.Is(err, cs104.ErrBufferFulled):
		return "IEC发送缓冲区已满，请稍后重试", true
	case errors.Is(err, asdu.ErrCommonAddrZero):
		return "公共地址 COA 不能为 0", true
	case errors.Is(err, asdu.ErrCommonAddrFit):
		return "公共地址 COA 超出链路 ASDU 参数范围", true
	case errors.Is(err, asdu.ErrInfoObjAddrFit):
		return "信息对象地址 IOA 超出链路 ASDU 参数范围", true
	case errors.Is(err, asdu.ErrInroGroupNumFit):
		return "召唤组号超出范围（0~16）", true
	case errors.Is(err, asdu.ErrCmdCause):
		return "传送原因不符合命令要求", true
	case errors.Is(err, asdu.ErrParam):
		return "ASDU 参数越界，请检查链路 ASDU 参数配置", true
	case errors.Is(err, asdu.ErrInvalidTimeTag):
		return "时间标签非法", true
	case errors.Is(err, asdu.ErrTypeIDNotMatch):
		return "类型标识与召唤或时标不匹配", true
	case errors.Is(err, asdu.ErrLengthOutOfRange):
		return "ASDU 报文长度超出上限", true
	default:
		return "", false
	}
}

// CommandRejectedError represents an IEC 104 command rejection from the slave station.
// This error carries structured ACK metadata for proper error classification and logging.
type CommandRejectedError struct {
	TypeID     int
	Coa        uint
	Ioa        uint
	Cot        string
	CotCause   int
	IsNegative bool
	Status     CommandAckStatus
}

func (e *CommandRejectedError) Error() string {
	return fmt.Sprintf("command rejected: cot=%s isNegative=%v typeId=%d coa=%d ioa=%d",
		e.Cot, e.IsNegative, e.TypeID, e.Coa, e.Ioa)
}

// Is implements errors.Is matching for CommandRejectedError type.
func (e *CommandRejectedError) Is(target error) bool {
	_, ok := target.(*CommandRejectedError)
	return ok
}
