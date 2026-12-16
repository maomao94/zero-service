package logic

import (
	"fmt"

	"github.com/wendy512/go-iecp5/asdu"
)

// ACK 回执值类型转换：把 IEC104 命令回执里的 any 值还原为具体类型。
// 错误码构造见 iec_error.go。

func ackBoolValue(ackValue any) (bool, error) {
	value, ok := ackValue.(bool)
	if !ok {
		return false, unexpectedAckValueError("bool", ackValue)
	}
	return value, nil
}

func ackDoubleCommandValue(ackValue any) (asdu.DoubleCommand, error) {
	value, ok := ackValue.(asdu.DoubleCommand)
	if !ok {
		return 0, unexpectedAckValueError("asdu.DoubleCommand", ackValue)
	}
	return value, nil
}

func ackStepCommandValue(ackValue any) (asdu.StepCommand, error) {
	value, ok := ackValue.(asdu.StepCommand)
	if !ok {
		return 0, unexpectedAckValueError("asdu.StepCommand", ackValue)
	}
	return value, nil
}

func ackSetpointNormalizedValue(ackValue any) (asdu.Normalize, error) {
	value, ok := ackValue.(asdu.Normalize)
	if !ok {
		return 0, unexpectedAckValueError("asdu.Normalize", ackValue)
	}
	return value, nil
}

func ackInt16Value(ackValue any) (int16, error) {
	value, ok := ackValue.(int16)
	if !ok {
		return 0, unexpectedAckValueError("int16", ackValue)
	}
	return value, nil
}

func ackFloat32Value(ackValue any) (float32, error) {
	value, ok := ackValue.(float32)
	if !ok {
		return 0, unexpectedAckValueError("float32", ackValue)
	}
	return value, nil
}

func ackUint32Value(ackValue any) (uint32, error) {
	value, ok := ackValue.(uint32)
	if !ok {
		return 0, unexpectedAckValueError("uint32", ackValue)
	}
	return value, nil
}

func unexpectedAckValueError(expected string, actual any) error {
	return fmt.Errorf("unexpected IEC command ACK value type: expected %s, got %T", expected, actual)
}
