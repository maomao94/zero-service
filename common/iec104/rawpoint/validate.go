package rawpoint

// stationIDMaxBytes 站点标识最大字节数，与 tag_station 的 DDL 对齐。
const stationIDMaxBytes = 64

// validStationID 校验站点标识能否安全地拼进子表名，避免生成非法标识符或把 SQL 片段带进 INSERT。
// 它会被直接拼进子表名，只允许字母、数字、下划线且限长。
func validStationID(id string) bool {
	if id == "" || len(id) > stationIDMaxBytes {
		return false
	}
	for i := 0; i < len(id); i++ {
		c := id[i]
		switch {
		case c >= '0' && c <= '9', c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c == '_':
		default:
			return false
		}
	}
	return true
}
