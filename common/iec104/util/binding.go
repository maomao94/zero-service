package util

import (
	"crypto/sha256"
	"strings"
)

// 点位绑定指纹编码。
//
// 指纹由语义绑定字段 point_id、device_id、business_type 决定，不包含点位名称、
// 备注等可变元数据。使用完整 SHA-256 摘要（不截断）转小写 base36 并左补零到固定 50 位，
// 输出固定 51 字符（前缀 1 位 + 50 位短码），用于绑定台账、TAG 与子表名后缀。
const (
	// bindingHashPrefix 绑定指纹前缀，区分 link_id 等其他 base36 编码标识。
	bindingHashPrefix = "b"
	// bindingHashSeparator 绑定字段分隔符。
	bindingHashSeparator = "\x1f"
	// BindingHashDigits 完整 SHA-256 转 base36 后的固定位数（256 bit 最多 50 位）。
	BindingHashDigits = 50
	// BindingHashLength 指纹固定长度：前缀 1 位 + 短码 50 位。
	BindingHashLength = 1 + BindingHashDigits
	// BindingHashMaxBytes 绑定指纹列宽上限，与数据库字段 VARCHAR(64) 对齐。
	BindingHashMaxBytes = 64
)

// BindingHash 由点位语义绑定字段生成固定长度指纹：
// b + 左补零到 50 位的 base36(sha256(point_id \x1f device_id \x1f business_type))。
//
// 规范化口径与落库/TDengine TAG 保持一致：
//   - 字段去首尾空白；
//   - 设备、业务类型为空或非法时统一使用 __unassigned__；
//   - point_id 必须为合法点位标识，否则返回空串。
func BindingHash(pointID, deviceID, businessType string) string {
	pointID = strings.TrimSpace(pointID)
	if !ValidPointID(pointID) {
		return ""
	}
	deviceID = normalizeBindingDeviceID(deviceID)
	businessType = normalizeBindingBusinessType(businessType)
	raw := pointID + bindingHashSeparator + deviceID + bindingHashSeparator + businessType
	sum := sha256.Sum256([]byte(raw))
	encoded := encodeBase36(sum[:])
	if len(encoded) < BindingHashDigits {
		encoded = strings.Repeat("0", BindingHashDigits-len(encoded)) + encoded
	}
	return bindingHashPrefix + encoded[:BindingHashDigits]
}

// ValidBindingHash 校验绑定指纹是否为规范编码产出：b 前缀 + 50 位小写 base36。
func ValidBindingHash(hash string) bool {
	if len(hash) != BindingHashLength || hash[0] != bindingHashPrefix[0] {
		return false
	}
	for i := 1; i < len(hash); i++ {
		c := hash[i]
		if (c >= '0' && c <= '9') || (c >= 'a' && c <= 'z') {
			continue
		}
		return false
	}
	return true
}

func normalizeBindingDeviceID(value string) string {
	value = strings.TrimSpace(value)
	if IsUnassigned(value, DeviceIDMaxBytes) ||
		ValidateTopicSegment("deviceId", value, DeviceIDMaxBytes) != nil {
		return Unassigned
	}
	return value
}

func normalizeBindingBusinessType(value string) string {
	value = strings.TrimSpace(value)
	if IsUnassigned(value, BusinessTypeMaxBytes) ||
		strings.Contains(value, bindingHashSeparator) {
		return Unassigned
	}
	return value
}
