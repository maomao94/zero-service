package util

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math/big"
	"net"
	"strings"
	"text/template"
	"unicode/utf8"
	"zero-service/common/iec104/types"

	"github.com/wendy512/go-iecp5/asdu"
)

func QdsContainsAny(qds asdu.QualityDescriptor, flags ...asdu.QualityDescriptor) bool {
	for _, flag := range flags {
		if (qds & flag) != 0 {
			return true
		}
	}
	return false
}

func QdsContainsAll(qds asdu.QualityDescriptor, flags ...asdu.QualityDescriptor) bool {
	for _, flag := range flags {
		if (qds & flag) != flag {
			return false
		}
	}
	return true
}

func QdsIsGood(qds asdu.QualityDescriptor) bool {
	return qds == asdu.QDSGood
}

func QdsIsOverflow(qds asdu.QualityDescriptor) bool {
	return (qds & asdu.QDSOverflow) != 0
}

func QdsIsBlocked(qds asdu.QualityDescriptor) bool {
	return (qds & asdu.QDSBlocked) != 0
}

func QdsIsSubstituted(qds asdu.QualityDescriptor) bool {
	return (qds & asdu.QDSSubstituted) != 0
}

func QdsIsNotTopical(qds asdu.QualityDescriptor) bool {
	return (qds & asdu.QDSNotTopical) != 0
}

func QdsIsInvalid(qds asdu.QualityDescriptor) bool {
	return (qds & asdu.QDSInvalid) != 0
}

func QdsString(qds asdu.QualityDescriptor) string {
	// 首先获取所有有效标志
	var flags []string

	if qds&asdu.QDSOverflow != 0 {
		flags = append(flags, "Overflow")
	}
	if qds&asdu.QDSBlocked != 0 {
		flags = append(flags, "Blocked")
	}
	if qds&asdu.QDSSubstituted != 0 {
		flags = append(flags, "Substituted")
	}
	if qds&asdu.QDSNotTopical != 0 {
		flags = append(flags, "NotTopical")
	}
	if qds&asdu.QDSInvalid != 0 {
		flags = append(flags, "Invalid")
	}

	// 获取完整的8位二进制表示
	binaryStr := fmt.Sprintf("%08b", uint8(qds))

	// 处理特殊状态
	switch {
	case qds == asdu.QDSGood:
		// 完全为0的情况
		return fmt.Sprintf("QDS(%s)[%s]", binaryStr, "QDSGood")
	case len(flags) == 0:
		// 没有标准标志位，但有保留位
		return fmt.Sprintf("QDS(%s)[ReservedBits]", binaryStr)
	//case len(flags) == 1:
	//	// 单个标志位，保留二进制信息
	//	return fmt.Sprintf("%s(%s)", flags[0], binaryStr)
	default:
		// 多个标志位
		return fmt.Sprintf("QDS(%s)[%s]", binaryStr, strings.Join(flags, "|"))
	}
}

func QdpContainsAny(qdp asdu.QualityDescriptorProtection, flags ...asdu.QualityDescriptorProtection) bool {
	for _, flag := range flags {
		if (qdp & flag) != 0 {
			return true
		}
	}
	return false
}

func QdpContainsAll(qdp asdu.QualityDescriptorProtection, flags ...asdu.QualityDescriptorProtection) bool {
	for _, flag := range flags {
		if (qdp & flag) != flag {
			return false
		}
	}
	return true
}

func QdpIsGood(qdp asdu.QualityDescriptorProtection) bool {
	return qdp == asdu.QDPGood
}

func QdpIsElapsedTimeInvalid(qdp asdu.QualityDescriptorProtection) bool {
	return (qdp & asdu.QDPElapsedTimeInvalid) != 0
}

func QdpIsBlocked(qdp asdu.QualityDescriptorProtection) bool {
	return (qdp & asdu.QDPBlocked) != 0
}

func QdpIsSubstituted(qdp asdu.QualityDescriptorProtection) bool {
	return (qdp & asdu.QDPSubstituted) != 0
}

func QdpIsNotTopical(qdp asdu.QualityDescriptorProtection) bool {
	return (qdp & asdu.QDPNotTopical) != 0
}

func QdpIsInvalid(qdp asdu.QualityDescriptorProtection) bool {
	return (qdp & asdu.QDPInvalid) != 0
}

func QdpString(qdp asdu.QualityDescriptorProtection) string {
	// 首先获取所有有效标志
	var flags []string

	if qdp&asdu.QDPElapsedTimeInvalid != 0 {
		flags = append(flags, "ElapsedTimeInvalid")
	}
	if qdp&asdu.QDPBlocked != 0 {
		flags = append(flags, "Blocked")
	}
	if qdp&asdu.QDPSubstituted != 0 {
		flags = append(flags, "Substituted")
	}
	if qdp&asdu.QDPNotTopical != 0 {
		flags = append(flags, "NotTopical")
	}
	if qdp&asdu.QDPInvalid != 0 {
		flags = append(flags, "Invalid")
	}

	// 获取完整的8位二进制表示
	binaryStr := fmt.Sprintf("%08b", uint8(qdp))

	// 处理特殊状态
	switch {
	case qdp == asdu.QDPGood:
		// 完全为0的情况
		return fmt.Sprintf("QDP(%s)[%s]", binaryStr, "QDPGood")
	case len(flags) == 0:
		// 没有标准标志位，但有保留位
		return fmt.Sprintf("QDP(%s)[ReservedBits]", binaryStr)
	//case len(flags) == 1:
	//	// 单个标志位，保留二进制信息
	//	return fmt.Sprintf("%s(%s)", flags[0], binaryStr)
	default:
		// 多个标志位
		return fmt.Sprintf("QDP(%s)[%s]", binaryStr, strings.Join(flags, "|"))
	}
}

func FloatToNormalize(f float64) asdu.Normalize {
	if f >= 1.0 {
		f = 1.0 - 1.0/32768.0 // 最大不能等于1
	} else if f < -1.0 {
		f = -1.0 // 最小值为-1.0
	}
	return asdu.Normalize(int16(f * 32768.0))
}

func NormalizeToFloat(n asdu.Normalize) float32 {
	return float32(n) / 32768.0
}

// TopicTemplate 是预编译后的 topic 模板。
//
// text/template 的 Template 在 Parse 完成后可安全并发执行，因此编译结果可以在
// 多条 ASDU、多个协程之间共享；模板只依赖启动期配置，运行期不需要重新解析。
type TopicTemplate struct {
	pattern string
	tmpl    *template.Template
}

// Pattern 返回原始模板串，便于日志定位到具体配置项。
func (t TopicTemplate) Pattern() string {
	return t.pattern
}

// CompileTopic 解析单个 topic 模板，供启动期一次性预编译使用。
// 返回的 TopicTemplate 可重复、并发调用 Generate。
func CompileTopic(topicPattern string) (TopicTemplate, error) {
	tmpl, err := template.New("topic").Parse(topicPattern)
	if err != nil {
		return TopicTemplate{}, fmt.Errorf("failed to parse topic template: %w", err)
	}
	return TopicTemplate{pattern: topicPattern, tmpl: tmpl}, nil
}

// Generate 根据报文值渲染 topic，并做 MQTT topic 合法性校验。
func (t TopicTemplate) Generate(data *types.MsgBody) (string, error) {
	if data == nil {
		return "", errors.New("msg body is nil")
	}

	var result strings.Builder
	// 预留模板串长度，实际值一般比占位符略长，减少一次扩容。
	result.Grow(len(t.pattern) + 32)
	if err := t.tmpl.Execute(&result, data); err != nil {
		// 保留底层错误（字段名大小写不符、Pm 未命中映射等），便于对照模板排查。
		return "", fmt.Errorf("failed to execute topic template: %w", err)
	}

	return validateTopic(result.String())
}

// GenerateTopic 根据配置的 topic 规则和报文值生成最终的 topic。
//
// 该入口每次调用都会重新解析模板，只适合低频或测试场景；高频推送路径应使用
// CompileTopic 在启动期预编译，再循环调用 TopicTemplate.Generate。
func GenerateTopic(topicPattern string, data *types.MsgBody) (string, error) {
	if data == nil {
		return "", errors.New("msg body is nil")
	}

	tmpl, err := CompileTopic(topicPattern)
	if err != nil {
		return "", err
	}
	return tmpl.Generate(data)
}

// validateTopic 校验渲染结果是否是可发布的合法 topic。
func validateTopic(topic string) (string, error) {
	if strings.Contains(topic, "{{") && strings.Contains(topic, "}}") {
		return "", errors.New("unresolved placeholders in topic")
	}

	if strings.Contains(topic, "+") || strings.Contains(topic, "#") {
		return "", errors.New("invalid topic pattern")
	}

	// 检查连续的斜杠，例如 "iec//asdu/"，如果发现则返回错误
	if strings.Contains(topic, "//") {
		return "", errors.New("invalid topic: contains consecutive slashes")
	}

	// 检查开头是否有斜杠
	if strings.HasPrefix(topic, "/") {
		return "", errors.New("invalid topic: starts with slash")
	}

	// 检查结尾是否有斜杠
	if strings.HasSuffix(topic, "/") {
		return "", errors.New("invalid topic: ends with slash")
	}

	return topic, nil
}

// ---------------------------------------------------------------------------
// IEC 104 点位/链路标识
// ---------------------------------------------------------------------------

// CanonicalHost 归一化 host：
//   - 去空白、转小写（DNS 不区分大小写）
//   - IPv4/IPv6 用标准形式，IPv6 去掉方括号
//   - FQDN 去掉末尾的点
//
// 归一化后同一台设备无论写成 10.0.0.1、FE80::1 还是 EXAMPLE.COM.，
// 都会得到稳定的链路和点位标识。
func CanonicalHost(host string) string {
	host = strings.ToLower(strings.TrimSpace(host))
	host = strings.Trim(host, "[]")
	if ip := net.ParseIP(host); ip != nil {
		return ip.String()
	}
	return strings.TrimSuffix(host, ".")
}

// LinkID 生成链路标识：h + base36(host + 0x00 + port(2 字节))。
//
// host 直接按 UTF-8 字节编码，配置侧保证 host 不超过 HostIDMaxBytes；
// 0x00 分隔 host 和固定 2 字节 port，保证不同 host/port 不会拼出同一个值。
func LinkID(host string, port int) string {
	canonical := CanonicalHost(host)
	if port <= 0 || port > 65535 {
		return ""
	}
	hostBytes := []byte(canonical)
	if len(hostBytes) == 0 || len(hostBytes) > HostIDMaxBytes {
		return ""
	}
	payload := make([]byte, 0, len(hostBytes)+1+2)
	payload = append(payload, hostBytes...)
	payload = append(payload, 0x00, byte(port>>8), byte(port))
	return linkKeyPrefix + encodeBase36(payload)
}

// encodeBase36 把字节串当作大整数编码为小写 base36。
// host 是非空可打印字符串，首字节不为 0，因此不存在前导零丢失问题。
func encodeBase36(b []byte) string {
	if len(b) == 0 {
		return "0"
	}
	return new(big.Int).SetBytes(b).Text(36)
}

// PointID 生成编码后的点位标识：<linkID>_<base36(coa + 0x00 + ioa)>。
// coa 固定 2 字节、ioa 固定 3 字节（IEC104 协议上限 16777215），中间插入 0x00 分隔符。
// linkID 必须是 LinkID 产出的合法标识；入参非法时返回空串，避免产出自己都校验不过的 ID。
func PointID(linkID string, coa uint32, ioa int64) string {
	if !ValidLinkID(linkID) {
		return ""
	}
	if coa > uint32(^uint16(0)) || ioa < 0 || ioa > 0xFFFFFF {
		return ""
	}
	var payload [PointSuffixBytes]byte
	binary.BigEndian.PutUint16(payload[:2], uint16(coa))
	payload[2] = 0x00
	payload[3] = byte(ioa >> 16)
	payload[4] = byte(ioa >> 8)
	payload[5] = byte(ioa)
	id := linkID + PointIDSeparator + encodeBase36(payload[:])
	// 兜底长度：linkID 允许到 LinkIDMaxBytes(64)，但 pointID 上限更小，
	// 超长时返回空串，保证 PointID 的产出一定能通过 ValidPointID。
	if len(id) > PointIDMaxBytes {
		return ""
	}
	return id
}

// PointIDFromHost 按 host/port/coa/ioa 直接生成 pointID，供没有显式 linkID 的场景使用。
func PointIDFromHost(host string, port int, coa uint32, ioa int64) string {
	return PointID(LinkID(host, port), coa, ioa)
}

// ValidPointID 校验 pointID 是否为 PointID 生成的合法格式。
// 采用"解析后重新编码必须与原串一致"的口径：后缀带前导零等非规范写法一律拒绝，
// 保证同一个 (linkId, coa, ioa) 只有一种合法字符串，不会在唯一索引里落成两行。
func ValidPointID(id string) bool {
	linkID, coa, ioa, ok := ParsePointID(id)
	if !ok {
		return false
	}
	return PointID(linkID, coa, ioa) == id
}

// ParsePointID 拆分 pointID：最后一个 '_' 前是 linkID，后面是 6 字节 coa+分隔符+ioa。
func ParsePointID(id string) (linkID string, coa uint32, ioa int64, ok bool) {
	if id == "" || len(id) > PointIDMaxBytes {
		return "", 0, 0, false
	}
	idx := strings.LastIndexByte(id, '_')
	if idx <= 0 || idx == len(id)-1 {
		return "", 0, 0, false
	}
	linkID = id[:idx]
	if !ValidLinkID(linkID) {
		return "", 0, 0, false
	}
	payload, err := decodeBase36(id[idx+1:])
	if err != nil || len(payload) > PointSuffixBytes {
		return "", 0, 0, false
	}
	// big.Int.Bytes() 会丢掉前导零，这里补回固定 6 字节。
	padded := make([]byte, PointSuffixBytes)
	copy(padded[PointSuffixBytes-len(payload):], payload)
	if padded[2] != 0x00 {
		return "", 0, 0, false
	}
	parsedIoa := int64(padded[3])<<16 | int64(padded[4])<<8 | int64(padded[5])
	return linkID, uint32(binary.BigEndian.Uint16(padded[:2])), parsedIoa, true
}

// decodeBase36 把 base36 字符串还原为字节串。
func decodeBase36(s string) ([]byte, error) {
	if s == "" {
		return nil, errors.New("empty base36")
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= '0' && c <= '9') || (c >= 'a' && c <= 'z') {
			continue
		}
		return nil, errors.New("invalid base36")
	}
	n, ok := new(big.Int).SetString(s, 36)
	if !ok || n.Sign() < 0 {
		return nil, errors.New("invalid base36")
	}
	return n.Bytes(), nil
}

// ValidLinkID 校验链路标识：h 前缀 + 小写字母/数字，且 base36 段不能有前导零。
// big.Int.Text(36) 不会产出前导零，拒绝 h0、h00abc 这类生成器永远产不出的串，
// 避免同一链路出现多个"合法"但不同的 link_id。
// 这里只做格式与规范编码校验，不还原 host/port（生成侧统一走 LinkID）。
func ValidLinkID(id string) bool {
	if len(id) < 2 || len(id) > LinkIDMaxBytes || id[0] != linkKeyPrefix[0] {
		return false
	}
	if id[1] == '0' {
		return false
	}
	for i := 1; i < len(id); i++ {
		c := id[i]
		if (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') {
			continue
		}
		return false
	}
	return true
}

// CheckHost 校验 host 能否用于生成链路标识，并返回不可用的具体原因。
//
// 先校验原始字符串是合法 UTF-8：CanonicalHost 的 ToLower 会把非法字节替换成
// 3 字节的 U+FFFD，30 字节的坏 host 归一化后会膨胀到 90 字节，
// 最终表现为"配置没超长却生成空 linkId"。这里提前拒绝并给出原始 host，便于排查编码问题。
func CheckHost(host string) error {
	if !utf8.ValidString(host) {
		return fmt.Errorf("host is not valid UTF-8, check config encoding: %q", host)
	}
	canonical := CanonicalHost(host)
	if canonical == "" {
		return errors.New("host is empty")
	}
	if len(canonical) > HostIDMaxBytes {
		return fmt.Errorf("host too long after normalization: %d > %d bytes: %q", len(canonical), HostIDMaxBytes, host)
	}
	return nil
}

// ValidHost 校验 host 能否用于生成链路标识。
// host 统一限制 30 字节，配置侧应先做校验；超长或非法编码时 LinkID 会直接返回空。
func ValidHost(host string) bool {
	return CheckHost(host) == nil
}
