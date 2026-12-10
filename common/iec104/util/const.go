package util

// IEC 104 点位/链路标识相关的长度和字符集常量，统一在此维护，避免散落在各包。
const (
	// StationMaxBytes 业务站点标识最大字节数，与 tag_station 的 DDL 对齐。
	StationMaxBytes = 64
	// HostMaxBytes host 最大字节数，与 host_v 的 VARCHAR(64) 对齐。
	HostMaxBytes = 64
	// LinkIDMaxBytes 链路标识最大字节数，link_id 会拼进子表名。
	LinkIDMaxBytes = 64
	// LinkKeyMaxBytes link_key 最大字节数。link_id = h + base36(link_key)，
	// base36 膨胀约 1.55 倍：30 字节 → link_id ≤ 48 字符，
	// 使明文 point_id = <linkId>_<coa>_<ioa> ≤ 48 + 1 + 5 + 1 + 8 = 63，控制在 PointIDMaxBytes(64) 内。
	LinkKeyMaxBytes = 30
	// PointIDMaxBytes 点位标识最大字节数。明文格式 <linkId>_<coa>_<ioa> 最长 63
	// （link_key ≤ 30 → link_id ≤ 48）；tag_point_id 仍放宽到 VARCHAR(80) 避免边界卡死。
	PointIDMaxBytes = 64
	// DeviceIDMaxBytes 业务设备标识最大字节数，与 tag_device_id 的 DDL 对齐。
	DeviceIDMaxBytes = 64
	// BusinessTypeMaxBytes 业务类型编码最大字节数，与 tag_business_type 的 DDL 对齐。
	BusinessTypeMaxBytes = 64
	// Unassigned 表示设备或业务类型未匹配到映射。
	Unassigned = "__unassigned__"
	// PointIDSeparator 点位标识分段分隔符：<linkId>_<coa>_<ioa>，明文十进制。
	PointIDSeparator = "_"
	// HostIDMaxBytes host 参与校验的最大字节数；link_id 已改由 link_key 派生，
	// 此上限保留为 host 校验的保守值，与历史配置兼容。
	HostIDMaxBytes = 30
	// linkKeyPrefix 生成 link_id 时的前缀，便于以后扩展编码类型。
	linkKeyPrefix = "h"
)
