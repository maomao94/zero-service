package util

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// DeviceTypeMaxRunes 设备类型最大字符数，与 iec_device.device_type 列宽对齐。
const DeviceTypeMaxRunes = 64

// NormalizeDeviceType 归一化设备类型自由文本：去首尾空白，空串表示未分类；
// 非空时要求合法 UTF-8、不超过 64 个字符且不含控制字符，不限制具体枚举值。
func NormalizeDeviceType(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", nil
	}
	if !utf8.ValidString(value) {
		return "", fmt.Errorf("设备类型必须为合法 UTF-8")
	}
	if utf8.RuneCountInString(value) > DeviceTypeMaxRunes {
		return "", fmt.Errorf("设备类型长度不能超过 %d 个字符", DeviceTypeMaxRunes)
	}
	for _, r := range value {
		if unicode.IsControl(r) {
			return "", fmt.Errorf("设备类型不能包含控制字符")
		}
	}
	return value, nil
}
