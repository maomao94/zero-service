package util

// IEC 104 点位/链路标识相关的长度和字符集常量，统一在此维护，避免散落在各包。
const (
	// StationMaxBytes 业务站点标识最大字节数，与 tag_station 的 DDL 对齐。
	StationMaxBytes = 64
	// HostMaxBytes host 最大字节数，与 host_v 的 VARCHAR(64) 对齐。
	HostMaxBytes = 64
	// LinkIDMaxBytes 链路标识最大字节数，link_id 会拼进子表名。
	LinkIDMaxBytes = 64
	// PointIDMaxBytes 点位标识最大字节数，需与 TDengine tag_point_id 的 DDL 对齐。
	PointIDMaxBytes = 64
	// DeviceIDMaxBytes 业务设备标识最大字节数，与 tag_device_id 的 DDL 对齐。
	DeviceIDMaxBytes = 64
	// BusinessTypeMaxBytes 业务类型编码最大字节数，与 tag_business_type 的 DDL 对齐。
	BusinessTypeMaxBytes = 64
	// Unassigned 表示设备或业务类型未匹配到映射。
	Unassigned = "__unassigned__"
	// PointIDSeparator 点位标识分段分隔符；最后一段是 coa + 0x00 + ioa 的二进制编码。
	PointIDSeparator = "_"
	// HostIDMaxBytes host 参与 linkId 编码的最大字节数，超长直接拒绝。
	HostIDMaxBytes = 30
	// PointSuffixBytes coa(2 字节) + 分隔符(1 字节) + ioa(3 字节)。
	PointSuffixBytes = 6
	// linkKeyPrefix 自动生成 link_id 时的前缀，便于以后扩展编码类型。
	linkKeyPrefix = "h"
)
